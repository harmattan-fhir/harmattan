// Package system tests a running FHIR server with invented patients: what it keeps, refuses, loses and changes.
// It is for test systems only. It writes records, then removes them.
package system

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Outcomes. Unable is never a pass.
const (
	Pass   = "pass"
	Fail   = "fail"
	Unable = "not_tested"
)

// Test is one situation and what the system did with it.
type Test struct {
	Code   string   `json:"code"`
	Title  string   `json:"title"`
	Expect string   `json:"expect"` // keep or refuse
	Result string   `json:"result"`
	What   string   `json:"what"`
	Why    string   `json:"why,omitempty"`
	Fix    string   `json:"fix,omitempty"`
	Said   string   `json:"serverSaid,omitempty"` // FHIR's code for its reason, such as duplicate; never its own words
	Rules  []string `json:"rules"`
	Calls  []Call   `json:"calls"`
	// Attested means a person said so; Harmattan did not see it.
	Attested bool `json:"attested,omitempty"`
}

// Call is one request, so a developer can find it in their own logs.
type Call struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Status int    `json:"status"`
}

// Report is the whole run.
type Report struct {
	SchemaVersion int      `json:"schemaVersion"`
	Tool          string   `json:"tool"`
	Pack          string   `json:"pack"`
	RulesID       string   `json:"rulesId"`
	Address       string   `json:"address"`
	Software      string   `json:"software,omitempty"`
	How           string   `json:"how"`
	Seed          uint32   `json:"seed,omitempty"` // repeats a simulation; see simulate.go
	Started       string   `json:"started"`
	Notes         []string `json:"notes"`
	Totals        Totals   `json:"totals"`
	Tests         []Test   `json:"tests"`
	Left          []string `json:"leftBehind"`
	Notice        string   `json:"notice"`
}

// Totals counts tests by outcome.
type Totals struct {
	Pass   int `json:"pass"`
	Fail   int `json:"fail"`
	Unable int `json:"notTested"`
}

var pathForm = regexp.MustCompile(`^[A-Za-z0-9$/_-]{0,100}$`)

var idForm = regexp.MustCompile(`^[A-Za-z0-9.\-]{1,64}$`)

// Options says how to talk to the system.
type Options struct {
	Auth string // a whole Authorization header, or ""
	// Bundles sends each record in a transaction bundle, the way Nigeria's draft guide asks.
	Bundles bool
	// BundlePath is where bundles go, from the address: "" is FHIR's own place.
	BundlePath string
	// Blind is for systems that take records but never let anyone read them. Less can be proved.
	Blind bool
	// Wait is how long a system that is still starting may take to answer.
	Wait time.Duration
}

type runner struct {
	*client
	Options
	mu    sync.Mutex // several clinics may send at once
	calls []Call
	made  []string // Patient/12, in the order they were made
	lost  bool     // the server kept a record but never said where
}

// Run tests the system at address.
func Run(ctx context.Context, version string, pack *rules.Pack, address string, o Options, now time.Time) (*Report, error) {
	if (o.Blind || o.BundlePath != "") && !o.Bundles {
		return nil, errors.New("--no-read-back and --bundle-path work only with --bundles")
	}
	if !pathForm.MatchString(o.BundlePath) {
		return nil, errors.New("write --bundle-path as a plain path, such as Bundle")
	}
	c, err := newClient(ctx, address, o.Auth)
	if err != nil {
		return nil, err
	}
	r := &runner{client: c, Options: o}
	rep := &Report{SchemaVersion: 1, Tool: "harmattan " + version, Pack: pack.Title(), RulesID: pack.ID(), Address: c.base, Started: now.UTC().Format(time.RFC3339), Notes: []string{}, Tests: []Test{}, Left: []string{}, Notice: report.NotACertificate}
	if err := r.meet(ctx, rep); err != nil {
		return nil, err
	}
	broken := ""
	for _, s := range patients.Situations() {
		if s.Expect == string(rules.NotChecked) || !patients.Basic(s) {
			continue // Harmattan has no opinion, or this test does not cover the kind yet
		}
		t := Test{Code: s.Code, Title: s.Title, Expect: "keep", Rules: s.Rules}
		if t.Rules == nil {
			t.Rules = []string{}
		}
		if s.Expect == string(rules.Reject) {
			t.Expect = "refuse"
		}
		if broken != "" {
			t.Result, t.What = Unable, broken
		} else {
			r.calls = nil
			r.try(ctx, s, &t)
			t.Calls = r.calls
			// Refusals only mean something from a system that can keep an ordinary child.
			if s.Code == "ordinary" && t.Result != Pass {
				broken = "Not tested, because the system could not keep an ordinary child correctly."
			}
		}
		if t.Result == Fail && len(s.Rules) > 0 {
			if rule, ok := pack.Find(s.Rules[0]); ok {
				t.Why = rule.Why
			}
		}
		if t.Calls == nil {
			t.Calls = []Call{}
		}
		rep.Add(t)
	}
	r.clean(rep)
	return rep, nil
}

// Add puts one test in the report and counts it.
func (r *Report) Add(t Test) {
	r.Tests = append(r.Tests, t)
	switch t.Result {
	case Pass:
		r.Totals.Pass++
	case Fail:
		r.Totals.Fail++
	default:
		r.Totals.Unable++
	}
}

// first asks for the server's description, again and again while it seems to be starting, for as long as Wait allows.
func (r *runner) first(ctx context.Context) (answer, error) {
	if r.Wait <= 0 {
		return r.describe(ctx)
	}
	limit, cancel := context.WithTimeout(ctx, r.Wait)
	defer cancel()
	for gap := 250 * time.Millisecond; ; gap = min(2*gap, 2*time.Second) {
		a, err := r.describe(limit)
		if err != nil && limit.Err() != nil && ctx.Err() == nil {
			return a, errLate
		}
		if !r.starting(a, err) {
			return a, err
		}
		select {
		case <-limit.Done():
			if ctx.Err() != nil {
				return a, errStopped
			}
			return a, err
		case <-time.After(gap):
		}
	}
}

// describe asks once. A refusal counts even when the rest of the answer broke off.
func (r *runner) describe(ctx context.Context) (answer, error) {
	a, err := r.call(ctx, http.MethodGet, "metadata", nil)
	if errors.Is(err, errBroke) && (a.status == http.StatusUnauthorized || a.status == http.StatusForbidden) {
		err = nil
	}
	return a, err
}

// starting reports whether an answer is one that a system gives before it is ready: none, not found or not available.
func (r *runner) starting(a answer, err error) bool {
	if err != nil {
		return !errors.Is(err, errTrust) && !errors.Is(err, errPlain) && !errors.Is(err, errPublic) && !errors.Is(err, errStopped)
	}
	// With bundles, "not found" is an answer: some of those systems never describe themselves.
	return a.status == http.StatusNotFound && !r.Bundles || a.status >= 500
}

// meet asks the server what it is, before anything is written.
func (r *runner) meet(ctx context.Context, rep *Report) error {
	a, err := r.first(ctx)
	hint := "" // what to do about a system that may only be starting
	switch {
	case !r.starting(a, err) || ctx.Err() != nil:
	case r.Wait > 0:
		hint = fmt.Sprintf(". Harmattan waited %s for it", r.Wait)
	default:
		hint = ". If it is still starting, add --wait 2m"
	}
	if err != nil {
		return fmt.Errorf("cannot reach the system: %w%s", err, hint)
	}
	if a.status == http.StatusNotFound && r.Bundles {
		rep.Notes = append(rep.Notes, "It does not describe itself at /metadata, so its FHIR version is not known.")
		r.say(rep)
		return nil
	}
	if !a.status2xx() {
		return fmt.Errorf("cannot start. %s%s", strings.TrimSuffix(signIn(a.status), "."), hint)
	}
	if a.body["resourceType"] != "CapabilityStatement" {
		return fmt.Errorf("that address is not a FHIR server; give the address that ends before /metadata")
	}
	if v, _ := a.body["fhirVersion"].(string); !strings.HasPrefix(v, "4.0") {
		return fmt.Errorf("that system uses another FHIR version; Harmattan tests R4 (4.0.1)")
	}
	sw, _ := a.body["software"].(map[string]any)
	name, _ := sw["name"].(string)
	v, _ := sw["version"].(string)
	about := []rune(strings.TrimSpace(intake.Clean(name + " " + v)))
	rep.Software = string(about[:min(len(about), 100)])
	if !r.Bundles && !declares(a.body, "Patient", "create") && transacts(a.body) {
		r.Bundles = true // it says so itself
		rep.Notes = append(rep.Notes, "It says it takes bundles, not single records, so bundles were used.")
	}
	r.say(rep)
	acts := []string{"create", "read"}
	if r.Bundles {
		acts = []string{"read"}
		if r.BundlePath == "" && !transacts(a.body) {
			rep.Notes = append(rep.Notes, "Its own description does not say it takes transaction bundles.")
		}
	}
	if r.Blind {
		acts = nil
	}
	for _, kind := range []string{"Patient", "Immunization"} {
		for _, do := range acts {
			if !declares(a.body, kind, do) {
				rep.Notes = append(rep.Notes, fmt.Sprintf("Its own description does not say it can %s %s records.", do, kind))
			}
		}
	}
	return nil
}

func (r *runner) say(rep *Report) {
	rep.How = "one record at a time"
	if r.Bundles {
		rep.How = "transaction bundles"
	}
	if r.Blind {
		rep.Notes = append(rep.Notes, "Records were not read back, so a pass means taken or refused, not kept unchanged.")
	}
}

func transacts(statement map[string]any) bool {
	rest, _ := statement["rest"].([]any)
	for _, x := range rest {
		m, _ := x.(map[string]any)
		acts, _ := m["interaction"].([]any)
		if slices.ContainsFunc(acts, func(z any) bool { i, _ := z.(map[string]any); return i["code"] == "transaction" }) {
			return true
		}
	}
	return false
}

func declares(statement map[string]any, kind, do string) bool {
	rest, _ := statement["rest"].([]any)
	for _, x := range rest {
		m, _ := x.(map[string]any)
		list, _ := m["resource"].([]any)
		for _, y := range list {
			res, _ := y.(map[string]any)
			if res["type"] != kind {
				continue
			}
			acts, _ := res["interaction"].([]any)
			if slices.ContainsFunc(acts, func(z any) bool { i, _ := z.(map[string]any); return i["code"] == do }) {
				return true
			}
		}
	}
	return false
}

func (r *runner) do(ctx context.Context, method, path string, send any) (answer, error) {
	return r.doWith(ctx, method, path, send, extra{})
}

func (r *runner) doWith(ctx context.Context, method, path string, send any, x extra) (answer, error) {
	a, err := r.callWith(ctx, method, path, send, x)
	path, _, _ = strings.Cut(path, "?")
	r.mu.Lock()
	r.calls = append(r.calls, Call{method, path, a.status})
	r.mu.Unlock()
	return a, err
}

// try sends a situation's records in order, then reads them back.
func (r *runner) try(ctx context.Context, s patients.Situation, t *Test) {
	if r.Blind {
		r.tryBlind(ctx, s, t)
		return
	}
	type kept struct {
		sent map[string]any
		at   string
	}
	names := map[string]string{} // our link to the server's
	var all []kept
	for i, rec := range s.Records {
		kind, _ := rec["resourceType"].(string)
		old, _ := rec["id"].(string)
		delete(rec, "id")
		if link, _ := rec["patient"].(map[string]any); link != nil {
			ref, _ := link["reference"].(string)
			link["reference"] = names[ref]
		}
		a, err := r.send(ctx, kind, rec)
		if err != nil {
			r.lost = true // it may have been kept before the answer was lost
			t.Result, t.What = Unable, "It could not be judged: "+err.Error()+"."
			return
		}
		if a.status == http.StatusAccepted {
			r.lost = true
			t.Result, t.What = Unable, "It put the record in a queue and has not said what became of it."
			return
		}
		if a.complains() {
			r.lost = true
			t.Said = a.said()
			t.Result, t.What = Unable, "It answered with success and an error together, so its answer is not clear."
			return
		}
		if !a.status2xx() {
			t.Said = a.said()
			switch {
			case !refusal(a.status):
				t.Result, t.What = Unable, signIn(a.status)
			case t.Expect == "refuse" && i == len(s.Records)-1:
				t.Result, t.What = Pass, "It refused this, as it should."
			case t.Expect == "refuse":
				t.Result, t.What = Unable, "It refused an earlier, ordinary record, so this was never reached."
			default:
				t.Result, t.What = Fail, "It refused this record."
				t.Fix = "Keep the record and ask staff to follow it up."
			}
			return
		}
		id := a.id(kind)
		if id == "" {
			r.lost = true
			t.Result, t.What = Unable, "It took the record but did not say where it is, so it cannot be read back."
			return
		}
		names["Patient/"+old] = kind + "/" + id
		r.made = append(r.made, kind+"/"+id)
		all = append(all, kept{rec, kind + "/" + id})
	}
	if t.Expect == "refuse" {
		t.Result, t.What = Fail, "It kept this record without refusing it."
		t.Fix = "Check for this before saving, and tell the sender what to correct."
		return
	}
	for _, k := range all {
		a, err := r.do(ctx, http.MethodGet, k.at, nil)
		if err != nil {
			t.Result, t.What = Unable, "It could not be read back: "+err.Error()+"."
			return
		}
		if a.status == http.StatusNotFound || a.status == http.StatusGone {
			t.Result, t.What, t.Fix = Fail, "It said it kept the record, but the record is not there.", "Say a record is saved only once it can be read."
			return
		}
		if !a.status2xx() || a.body == nil {
			t.Result, t.What = Unable, "It could not be read back. "+signIn(a.status)
			return
		}
		if d := differences(k.sent, a.body); len(d) > 0 {
			t.Result, t.What = Fail, "It kept the record but altered it: "+strings.Join(d[:min(len(d), 5)], ", ")+"."
			t.Fix = "Keep these parts exactly as they were sent."
			return
		}
	}
	t.Result, t.What = Pass, "It kept everything, unchanged."
}

// send posts one record, by itself or in a transaction bundle. Nigeria's draft guide allows one
// patient or one dose in each bundle, so both ways tell us which record was refused.
func (r *runner) send(ctx context.Context, kind string, rec map[string]any) (answer, error) {
	if !r.Bundles {
		return r.do(ctx, http.MethodPost, kind, rec)
	}
	a, err := r.do(ctx, http.MethodPost, r.BundlePath, transaction([]map[string]any{rec}))
	if err != nil {
		return a, err
	}
	return a.entry(), nil
}

// transaction wraps new records. Links between them must already use each one's "link" address.
func transaction(records []map[string]any) map[string]any {
	entries := make([]any, len(records))
	for i, rec := range records {
		entries[i] = map[string]any{"fullUrl": link(i), "resource": rec, "request": map[string]any{"method": "POST", "url": rec["resourceType"]}}
	}
	return map[string]any{"resourceType": "Bundle", "type": "transaction", "entry": entries}
}

func link(i int) string { return fmt.Sprintf("urn:uuid:00000000-0000-4000-8000-%012d", i+1) }

// tryBlind sends a whole situation at once, because the system will not say where it put the patient.
func (r *runner) tryBlind(ctx context.Context, s patients.Situation, t *Test) {
	links := map[string]string{}
	for i, rec := range s.Records {
		links[fmt.Sprintf("Patient/%v", rec["id"])] = link(i)
		delete(rec, "id")
		if p, _ := rec["patient"].(map[string]any); p != nil {
			ref, _ := p["reference"].(string)
			p["reference"] = links[ref]
		}
	}
	a, err := r.do(ctx, http.MethodPost, r.BundlePath, transaction(s.Records))
	if err != nil {
		r.lost = true
		t.Result, t.What = Unable, "It could not be judged: "+err.Error()+"."
		return
	}
	places, bad := a.entries()
	r.made = append(r.made, places...)
	if bad.status != 0 {
		a = bad
	}
	if a.status2xx() && len(places) < len(s.Records) {
		r.lost = true
	}
	t.Said = a.said()
	switch {
	case a.status == http.StatusAccepted:
		t.Result, t.What = Unable, "It put the record in a queue and has not said what became of it."
	case a.complains():
		t.Result, t.What = Unable, "It answered with success and an error together, so its answer is not clear."
	case !a.status2xx() && !refusal(a.status):
		t.Result, t.What = Unable, signIn(a.status)
	case t.Expect == "refuse" && !a.status2xx():
		t.Result, t.What = Pass, "It refused this, as it should."
	case t.Expect == "refuse":
		t.Result, t.What, t.Fix = Fail, "It took this record without refusing it.", "Check for this before saving, and tell the sender what to correct."
	case !a.status2xx():
		t.Result, t.What, t.Fix = Fail, "It refused this record.", "Keep the record and ask staff to follow it up."
	default:
		t.Result, t.What, t.Said = Pass, "It took this. It was not read back.", ""
	}
}

// refusal reports whether a status means "this record is wrong", not "you may not" or "I am broken".
func refusal(status int) bool {
	return status == http.StatusBadRequest || status == http.StatusConflict || status == http.StatusPreconditionFailed || status == http.StatusUnprocessableEntity
}

// clean removes what was made, newest first, even after the run was stopped.
func (r *runner) clean(rep *Report) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	left := slices.Clone(r.made)
	slices.Reverse(left)
	if r.Bundles && len(left) > 0 {
		entries := make([]any, len(left))
		for i, at := range left {
			entries[i] = map[string]any{"request": map[string]any{"method": "DELETE", "url": at}}
		}
		a, err := r.call(ctx, http.MethodPost, r.BundlePath, map[string]any{"resourceType": "Bundle", "type": "transaction", "entry": entries})
		if err == nil && a.status2xx() && a.isResponse(len(left)) {
			if _, bad := a.entries(); bad.status == 0 {
				left = nil
			}
		}
	}
	for _, at := range left {
		a, err := r.call(ctx, http.MethodDelete, at, nil)
		gone := err == nil && (a.status2xx() || a.status == http.StatusGone || (a.status == http.StatusNotFound && !r.Bundles)) // a bundle-only system may answer 404 to any delete
		if !gone {
			rep.Left = append(rep.Left, at)
		}
	}
	if r.lost {
		rep.Notes = append(rep.Notes, "At least one invented record may still be there: the system never said where it put it.")
	}
}
