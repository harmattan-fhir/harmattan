package system

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// scene is one bad day at a clinic. docs/clinic-simulator.md says where each expected result comes from.
type scene struct {
	code, title, why string
	rules            []string
	play             func(*clinic, context.Context) verdict
}

type verdict struct{ result, what, fix string }

func passed(what string) verdict      { return verdict{Pass, what, ""} }
func failed(what, fix string) verdict { return verdict{Fail, what, fix} }
func unsure(what string, err error) verdict {
	if err != nil {
		what = "It could not be judged: " + err.Error() + "."
	}
	return verdict{Unable, what, ""}
}

const (
	draftCore = "Nigeria's draft core guide asks for this. "
	guardFix  = "Support If-None-Exist (conditional create), so a record sent twice is kept once."
	bothFix   = "Keep both and ask staff to decide. Never merge or refuse by itself."
)

func scenes() []scene {
	return []scene{
		{"quiet-day", "An ordinary day, when nothing goes wrong", "Everything else is judged by finding records by their number.", nil, (*clinic).quietDay},
		{"power-cut", "The power goes off halfway through saving", draftCore + "After a power cut the app cannot know what was kept, so it sends again.", nil, (*clinic).powerCut},
		{"sent-twice", "The same records are sent twice", draftCore + "When an answer is lost, sending again is the only safe choice.", nil, (*clinic).sentTwice},
		{"wrong-order", "A dose arrives before the child", "A dose that belongs to nobody is lost to the child who had it.", nil, (*clinic).wrongOrder},
		{"two-clinics", "Two clinics record the same dose", "It may be one dose or two. Only a person can tell.", []string{"NG-VAX-007"}, (*clinic).twoClinics},
		{"old-edit", "An old offline edit arrives after a newer one", draftCore + "Without a version check, the older edit silently wipes out the newer one.", nil, (*clinic).oldEdit},
		{"days-offline", "Three clinics upload days of work at once", draftCore + "After days without internet, everything arrives together, some of it twice.", nil, (*clinic).daysOffline},
		{"bad-line", "A slow line, and an app that will not wait", draftCore + "Apps often send again while the first try is still being saved.", nil, (*clinic).badLine},
		{"named-baby", "A baby returns after the naming ceremony", "The two records may be one baby, or twins on one phone. Only a person can tell.", []string{"NG-NAME-001", "NG-PHONE-002"}, (*clinic).namedBaby},
	}
}

// Codes lists every test that a system report can hold.
func Codes() []string {
	var out []string
	for _, s := range patients.Situations() {
		if patients.Basic(s) && s.Expect != string(rules.NotChecked) {
			out = append(out, s.Code)
		}
	}
	for _, x := range scenes() {
		out = append(out, x.code)
	}
	return out
}

// clinic sends one run's records. The seed decides everything about them.
type clinic struct {
	*runner
	*rand.Rand
	seed  uint32
	n     int
	guard bool // the system takes conditional creates
	pause func(context.Context, time.Duration)
}

// Simulate plays clinics with bad power and bad internet against a test system.
func Simulate(ctx context.Context, version string, pack *rules.Pack, address string, o Options, seed uint32, now time.Time) (*Report, error) {
	return simulate(ctx, version, pack, address, o, seed, now, func(ctx context.Context, d time.Duration) {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	})
}

func simulate(ctx context.Context, version string, pack *rules.Pack, address string, o Options, seed uint32, now time.Time, pause func(context.Context, time.Duration)) (*Report, error) {
	if o.Blind {
		return nil, errors.New("simulate must read records back, so it cannot use --no-read-back")
	}
	if o.BundlePath != "" && !o.Bundles {
		return nil, errors.New("--bundle-path works only with --bundles")
	}
	if !pathForm.MatchString(o.BundlePath) {
		return nil, errors.New("write --bundle-path as a plain path, such as Bundle")
	}
	c, err := newClient(ctx, address, o.Auth)
	if err != nil {
		return nil, err
	}
	s := &clinic{runner: &runner{client: c, Options: o}, Rand: rand.New(rand.NewPCG(uint64(seed), 0x636c696e6963)), seed: seed, pause: pause}
	rep := &Report{SchemaVersion: 1, Tool: "harmattan " + version, Pack: pack.Title(), RulesID: pack.ID(), Address: c.base, Seed: seed, Started: now.UTC().Format(time.RFC3339), Notes: []string{}, Tests: []Test{}, Left: []string{}, Notice: report.NotACertificate}
	if err := s.meet(ctx, rep); err != nil {
		return nil, err
	}
	broken := ""
	for _, x := range scenes() {
		t := Test{Code: x.code, Title: x.title, Expect: "keep", Rules: x.rules}
		if t.Rules == nil {
			t.Rules = []string{}
		}
		if broken != "" {
			t.Result, t.What = Unable, broken
		} else {
			s.calls = nil
			v := x.play(s, ctx)
			t.Result, t.What, t.Fix, t.Calls = v.result, v.what, v.fix, s.calls
			if t.Result == Fail {
				t.Why = x.why
			}
			if x.code == "quiet-day" && t.Result != Pass {
				broken = "Not tested, because the system could not keep and find an ordinary child."
			}
			if x.code == "quiet-day" && !s.guard {
				rep.Notes = append(rep.Notes, "It refuses the health standard's condition for safe repeats (If-None-Exist), so repeats were sent without it.")
			}
		}
		if t.Calls == nil {
			t.Calls = []Call{}
		}
		rep.Add(t)
	}
	// clean goes backwards, and a system may refuse to remove a child who still has a dose.
	slices.SortStableFunc(s.made, func(a, b string) int { return strings.Compare(kindOf(b), kindOf(a)) })
	s.clean(rep)
	return rep, nil
}

func kindOf(at string) string { k, _, _ := strings.Cut(at, "/"); return k }

// child invents a patient with a number of its own. That number, not the phone, makes a repeat safe.
func (s *clinic) child() map[string]any {
	s.n++
	return patients.Child(s.Rand, fmt.Sprintf("H-%08X-%03d", s.seed, s.n))
}

func (s *clinic) dose(child, at string) map[string]any {
	s.n++
	return patients.Dose(child, at, fmt.Sprintf("D-%08X-%03d", s.seed, s.n))
}

// save sends a record with its safety condition, waiting when the system says it is busy.
func (s *clinic) save(ctx context.Context, rec map[string]any, x extra) (answer, error) {
	kind, _ := rec["resourceType"].(string)
	if s.guard {
		x.unless = "identifier=" + ownNumber(rec)
	}
	for try := 0; ; try++ {
		var a answer
		var err error
		if s.Bundles {
			b := transaction([]map[string]any{rec})
			if x.unless != "" {
				b["entry"].([]any)[0].(map[string]any)["request"].(map[string]any)["ifNoneExist"] = x.unless
				x.unless = ""
			}
			if a, err = s.doWith(ctx, http.MethodPost, s.BundlePath, b, x); err == nil {
				a = a.entry()
			}
		} else {
			a, err = s.doWith(ctx, http.MethodPost, kind, rec, x)
		}
		if err == nil && (a.status == http.StatusTooManyRequests || a.status == http.StatusServiceUnavailable) && try < 3 {
			s.pause(ctx, time.Second)
			continue
		}
		if err == nil && a.status2xx() {
			s.keep(kind, a.id(kind))
		}
		return a, err
	}
}

func (s *clinic) keep(kind, id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if at := kind + "/" + id; !slices.Contains(s.made, at) {
		s.made = append(s.made, at)
	}
}

func ownNumber(rec map[string]any) string {
	for _, x := range asList(rec["identifier"]) {
		i, _ := x.(map[string]any)
		if v, _ := i["value"].(string); strings.HasPrefix(v, "H-") || strings.HasPrefix(v, "D-") {
			return fmt.Sprintf("%v|%s", i["system"], v)
		}
	}
	return ""
}

// find looks for a record by its own number. want is how many should be there: a system may need
// a moment before a new record can be found, so too few is asked again.
func (s *clinic) find(ctx context.Context, rec map[string]any, want int) ([]map[string]any, error) {
	kind, _ := rec["resourceType"].(string)
	for try := 0; ; try++ {
		a, err := s.do(ctx, http.MethodGet, kind+"?"+url.Values{"identifier": {ownNumber(rec)}}.Encode(), nil)
		if err != nil {
			return nil, err
		}
		if !a.status2xx() || a.body["resourceType"] != "Bundle" {
			return nil, errors.New("it could not be asked for a record by its number, status " + fmt.Sprint(a.status))
		}
		var out []map[string]any
		for _, x := range asList(a.body["entry"]) {
			e, _ := x.(map[string]any)
			got, _ := e["resource"].(map[string]any)
			if got["resourceType"] != kind {
				continue
			}
			if ownNumber(got) != ownNumber(rec) {
				return nil, errors.New("its search gave records that were not asked for")
			}
			id, _ := got["id"].(string)
			if idForm.MatchString(id) {
				s.keep(kind, id)
			}
			out = append(out, got)
		}
		if len(out) >= want || try == 4 {
			return out, nil
		}
		s.pause(ctx, time.Second)
	}
}

// once checks that exactly one unchanged copy is there. It gives that copy's address.
func (s *clinic) once(ctx context.Context, rec map[string]any, name string) (string, *verdict) {
	list, err := s.find(ctx, rec, 1)
	if err != nil {
		v := unsure("", err)
		return "", &v
	}
	switch {
	case len(list) == 0:
		v := failed("It lost "+name+".", "Say a record is saved only once it can be found again.")
		return "", &v
	case len(list) > 1:
		v := failed(fmt.Sprintf("It kept %d copies of %s.", len(list), name), guardFix)
		return "", &v
	}
	if d := differences(rec, list[0]); len(d) > 0 {
		v := failed("It altered "+name+": "+strings.Join(d[:min(len(d), 5)], ", ")+".", "Keep these parts exactly as they were sent.")
		return "", &v
	}
	return fmt.Sprintf("%s/%v", rec["resourceType"], list[0]["id"]), nil
}

// first saves a record that nothing has gone wrong with yet.
func (s *clinic) first(ctx context.Context, rec map[string]any, name string) (string, *verdict) {
	a, err := s.save(ctx, rec, extra{})
	if err != nil {
		v := unsure("", err)
		return "", &v
	}
	if !a.status2xx() || a.complains() {
		v := unsure("It did not take "+name+", so this could not be tried. "+signIn(a.status), nil)
		if refusal(a.status) {
			v.what = "It refused " + name + ", so this could not be tried."
		}
		return "", &v
	}
	return s.once(ctx, rec, name)
}

func (s *clinic) quietDay(ctx context.Context) verdict {
	if _, v := s.first(ctx, s.child(), "an ordinary child"); v != nil {
		return *v
	}
	s.guard = true
	guarded := s.child()
	a, err := s.save(ctx, guarded, extra{})
	if err != nil {
		return unsure("", err)
	}
	if !a.status2xx() {
		s.guard = false
		return passed("It kept a child and found the child by number.")
	}
	if _, v := s.once(ctx, guarded, "a child sent with a safe-repeat condition"); v != nil {
		return *v
	}
	return passed("It kept each child and found each one by number.")
}

func (s *clinic) powerCut(ctx context.Context) verdict {
	c := s.child()
	// Cut late enough that the child's number has gone, or a kept half could not be found.
	if _, err := s.save(ctx, c, extra{cut: 0.6 + 0.3*s.Float64()}); err == nil {
		return unsure("It answered before the whole record was sent, so the power cut could not be tried.", nil)
	} else if ctx.Err() != nil {
		return unsure("", err)
	}
	s.pause(ctx, 500*time.Millisecond)
	if list, err := s.find(ctx, c, 0); err != nil {
		return unsure("", err)
	} else if len(list) > 0 {
		return failed("It kept a record that was cut off halfway.", "Save a record only after all of it has arrived.")
	}
	// The child is saved, then the power goes before the dose is sent. The app starts again from the top.
	if _, err := s.save(ctx, c, extra{}); err != nil {
		return unsure("", err)
	}
	if v := s.childAndDose(ctx, c); v != nil {
		return *v
	}
	return passed("It kept nothing from the half-sent record, then one child and one dose.")
}

// childAndDose saves a child and a dose, and checks that there is one of each, linked.
func (s *clinic) childAndDose(ctx context.Context, c map[string]any) *verdict {
	at, v := s.first(ctx, c, "the child")
	if v != nil {
		return v
	}
	_, v = s.first(ctx, s.dose(at, "2026-08-10"), "the dose")
	return v
}

func (s *clinic) sentTwice(ctx context.Context) verdict {
	c := s.child()
	if _, err := s.save(ctx, c, extra{}); err != nil {
		return unsure("", err)
	}
	at, v := s.first(ctx, c, "one child")
	if v != nil {
		return *v
	}
	d := s.dose(at, "2026-08-10")
	if _, err := s.save(ctx, d, extra{}); err != nil {
		return unsure("", err)
	}
	if _, v := s.first(ctx, d, "one dose"); v != nil {
		return *v
	}
	return passed("It kept one child and one dose.")
}

func (s *clinic) wrongOrder(ctx context.Context) verdict {
	early := s.dose(fmt.Sprintf("Patient/not-here-%08x", s.seed), "2026-08-10")
	a, err := s.save(ctx, early, extra{})
	if err != nil {
		return unsure("", err)
	}
	if a.status2xx() && !a.complains() {
		if _, err := s.find(ctx, early, 1); err != nil { // so that it can be removed
			return unsure("", err)
		}
		return failed("It kept a dose for a child it does not have.", "Refuse it and say which child is missing, so the app can send the child first.")
	}
	if !a.complains() && !refusal(a.status) && a.status != http.StatusNotFound {
		return unsure(signIn(a.status), nil)
	}
	at, v := s.first(ctx, s.child(), "the child")
	if v != nil {
		return *v
	}
	early["patient"] = map[string]any{"reference": at}
	if _, v := s.first(ctx, early, "the dose"); v != nil {
		return *v
	}
	return passed("It refused the dose until the child was there, then kept both, linked.")
}

// both checks that two records which may be one are both there.
func (s *clinic) both(ctx context.Context, one, two map[string]any, name, ask string) verdict {
	at, v := s.first(ctx, one, "the first "+name)
	if v != nil {
		return *v
	}
	a, err := s.save(ctx, two, extra{})
	if err != nil {
		return unsure("", err)
	}
	if !a.status2xx() {
		if refusal(a.status) {
			return failed("It refused the second "+name+".", bothFix)
		}
		return unsure(signIn(a.status), nil)
	}
	list, err := s.find(ctx, two, 1)
	if err != nil {
		return unsure("", err)
	}
	if len(list) == 0 || at == fmt.Sprintf("%s/%v", two["resourceType"], list[0]["id"]) {
		return failed("It merged the two by itself, or lost the second "+name+".", bothFix)
	}
	for _, r := range []map[string]any{one, two} {
		if _, v := s.once(ctx, r, "one "+name); v != nil {
			return *v
		}
	}
	return passed("It kept both and merged nothing. " + ask)
}

func (s *clinic) twoClinics(ctx context.Context) verdict {
	at, v := s.first(ctx, s.child(), "the child")
	if v != nil {
		return *v
	}
	return s.both(ctx, s.dose(at, "2026-08-10"), s.dose(at, "2026-08-10"), "dose", "Harmattan cannot see your screens: check that staff are told these may be one dose.")
}

func (s *clinic) namedBaby(ctx context.Context) verdict {
	named := s.child()
	unnamed := s.child()
	for _, k := range []string{"birthDate", "gender", "address"} {
		unnamed[k] = named[k]
	}
	family := asList(named["name"])[0].(map[string]any)["family"]
	unnamed["name"] = []any{map[string]any{"family": family}}
	phone := patients.Phone(s.Rand)
	for _, r := range []map[string]any{unnamed, named} {
		r["identifier"] = append(slices.Clone(asList(r["identifier"])), phone)
	}
	return s.both(ctx, unnamed, named, "record", "Harmattan cannot see your screens: check that staff are told these may be one baby.")
}

func (s *clinic) oldEdit(ctx context.Context) verdict {
	baby := s.child()
	full := asList(baby["name"])
	baby["name"] = []any{map[string]any{"family": full[0].(map[string]any)["family"]}}
	at, v := s.first(ctx, baby, "the baby")
	if v != nil {
		return *v
	}
	a, err := s.do(ctx, http.MethodGet, at, nil)
	if err != nil || !a.status2xx() {
		return unsure("It could not be read back. "+signIn(a.status), err)
	}
	version := a.version
	if m, _ := a.body["meta"].(map[string]any); version == "" && m != nil {
		if v, _ := m["versionId"].(string); idForm.MatchString(v) {
			version = `W/"` + v + `"`
		}
	}
	newer, older := maps.Clone(a.body), maps.Clone(a.body)
	newer["name"] = full
	older["address"] = []any{map[string]any{"district": "kd-zaria", "state": "KD"}} // made offline, before the naming
	if a, err = s.change(ctx, at, newer, version); err != nil {
		return unsure("", err)
	}
	if !a.status2xx() {
		return unsure(fmt.Sprintf("It does not take changes with PUT (status %d), so this could not be tried.", a.status), nil)
	}
	late, err := s.change(ctx, at, older, version)
	if err != nil {
		return unsure("", err)
	}
	if a, err = s.do(ctx, http.MethodGet, at, nil); err != nil || !a.status2xx() {
		return unsure("It could not be read back. "+signIn(a.status), err)
	}
	var d []string
	compare("name", newer["name"], a.body["name"], &d)
	switch {
	case len(d) > 0 && version == "":
		return failed("The old edit wiped out the baby's new name. It gives records no version, so an app cannot protect them.", "Give every record a version (ETag), and refuse a change made from an old one (If-Match).")
	case len(d) > 0:
		return failed("The old edit wiped out the baby's new name.", "Refuse a change made from an old version (If-Match), and send the newer record back to staff.")
	case late.status2xx():
		return unsure("It took the old edit, and the name is still there. Look at what became of the edit.", nil)
	case !refusal(late.status):
		return unsure(signIn(late.status), nil)
	}
	return passed("It refused the old edit and kept the baby's name.")
}

func (s *clinic) change(ctx context.Context, at string, rec map[string]any, version string) (answer, error) {
	if !s.Bundles {
		return s.doWith(ctx, http.MethodPut, at, rec, extra{match: version})
	}
	req := map[string]any{"method": "PUT", "url": at}
	if version != "" {
		req["ifMatch"] = version
	}
	a, err := s.do(ctx, http.MethodPost, s.BundlePath, map[string]any{"resourceType": "Bundle", "type": "transaction", "entry": []any{
		map[string]any{"fullUrl": s.base + "/" + at, "resource": rec, "request": req}}})
	if err != nil {
		return a, err
	}
	return a.entry(), nil
}

func (s *clinic) daysOffline(ctx context.Context) verdict {
	const clinics, days = 3, 5
	type visit struct {
		child, dose map[string]any
		twice       bool
	}
	work := make([][]visit, clinics)
	for i := range work {
		for day := range days {
			work[i] = append(work[i], visit{s.child(), s.dose("", fmt.Sprintf("2026-08-%02d", 10+day)), s.IntN(3) == 0})
		}
		work[i][s.IntN(days)].twice = true
	}
	var wg sync.WaitGroup
	for _, list := range work {
		wg.Go(func() {
			for _, v := range list {
				tries := 1
				if v.twice {
					tries = 2
				}
				id := ""
				for range tries {
					if a, err := s.save(ctx, v.child, extra{}); err == nil && a.status2xx() {
						id = a.id("Patient")
					}
				}
				if id == "" { // a queue, or no address given: ask for it
					if got, err := s.find(ctx, v.child, 1); err == nil && len(got) > 0 {
						id, _ = got[0]["id"].(string)
					}
				}
				v.dose["patient"] = map[string]any{"reference": "Patient/" + id}
				for range tries {
					_, _ = s.save(ctx, v.dose, extra{}) // what was kept is judged below
				}
			}
		})
	}
	wg.Wait()
	for _, list := range work {
		for _, v := range list {
			if _, bad := s.once(ctx, v.child, "one of 15 children"); bad != nil {
				return *bad
			}
			if _, bad := s.once(ctx, v.dose, "one of 15 doses"); bad != nil {
				return *bad
			}
		}
	}
	return passed("It kept all 15 children and 15 doses once each, with their real dates.")
}

func (s *clinic) badLine(ctx context.Context) verdict {
	slow := s.child()
	a, err := s.save(ctx, slow, extra{pause: 300 * time.Millisecond})
	if err != nil || !a.status2xx() {
		return failed("It did not take a record that arrived slowly, over about 3 seconds.", "Wait longer for slow senders.")
	}
	if _, v := s.once(ctx, slow, "a child sent over a slow line"); v != nil {
		return *v
	}
	c := s.child()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _ = s.save(ctx, c, extra{}) }) // refusing some of these is fine; keeping two is not
	}
	wg.Wait()
	if _, err := s.save(ctx, c, extra{}); err != nil {
		return unsure("", err)
	}
	if _, v := s.once(ctx, c, "a child sent 4 times at the same moment"); v != nil {
		return *v
	}
	return passed("It took the slow record, and kept one child when the app sent 4 at once.")
}
