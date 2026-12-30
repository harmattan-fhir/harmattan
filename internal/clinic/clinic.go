// Package clinic is the demo clinic: a small pretend clinic system that uses Harmattan the way real software would.
// It registers invented patients, asks the live service about every record over HTTP, and sends the usable ones to a
// practice exchange, also over HTTP. Everything stays in memory, on this computer.
package clinic

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/live"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/practice"
	"github.com/harmattan-fhir/harmattan/internal/receive"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/web"
)

//go:embed static
var files embed.FS

const (
	mostJobs = 500                    // older ones are forgotten
	pause    = 500 * time.Millisecond // before trying again what could not be sent
	patience = 5                      // tries for a record that a system fails on, before staff look at it
)

type reason struct {
	Rule string `json:"rule"`
	Text string `json:"text"`
}

// Job is one piece of work and how far it has come.
type Job struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Who        string    `json:"who"` // the invented patient, or ""
	Title      string    `json:"title"`
	Kind       string    `json:"kind"`
	State      string    `json:"state"` // waiting, sent, staff, found or checked
	Answer     string    `json:"answer"`
	Reasons    []reason  `json:"reasons"`
	Tries      int       `json:"tries"`
	Kept       *int      `json:"kept"`
	AsExpected *bool     `json:"asExpected,omitempty"`

	record []byte
	fault  *fault
	day    bool // it came while the day plays, so a pause stops it
	expect *Expect
	kept   int // what the exchange has saved from it
}

// Clinic is a clinic, the live service it asks and the exchange it sends to.
type Clinic struct {
	engine         *engine.Engine
	key            string
	check, address string // where the live service and the exchange answer
	exchange       *receive.Server
	front          *url.URL // the test system behind the exchange, or nil
	token          string   // from the exchange, when it asks for sign-in; only work uses it
	client         *http.Client
	stop           context.CancelFunc
	wake           chan struct{}

	mu      sync.Mutex
	jobs    []*Job
	bugs    []bug
	playing bool      // an ordinary day goes on by itself
	looked  time.Time // when a page last asked about the day
	turn    int       // how many patients the day has had

	cut     context.CancelFunc // stops the job on its way, or nil
	sending sync.Mutex         // held while one job is on its way. Take it before mu, never after
	held    int                // how many of its records the exchange had at the last look, under sending
	last    string             // the job that sent last, under sending
}

// stay follows no redirect: a person named one test system, and patients go to no other.
func stay(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Open starts the clinic. With front, its exchange passes everything on to that test system.
// It starts the live service and the exchange on addresses that only this computer can reach.
func Open(ctx context.Context, version string, e *engine.Engine, menu func(here, root string) []look.Link, front *url.URL, log io.Writer) (*Clinic, error) {
	ctx, cancel := context.WithCancel(ctx)
	c := &Clinic{engine: e, key: uuid() + uuid(), client: &http.Client{Timeout: 35 * time.Second, CheckRedirect: stay}, front: front, stop: cancel, wake: make(chan struct{}, 1), bugs: slices.Clone(mistakes)}
	c.exchange = receive.New(version, e, receive.Options{Strict: true, Menu: menu, Front: front}, time.Now())
	c.exchange.Log = log
	check, err := live.Handler(live.Config{Version: version, Engine: e, Key: c.key, AtOnce: 2, Log: slog.New(slog.DiscardHandler), Clock: time.Now})
	if err != nil {
		cancel()
		return nil, err
	}
	if c.check, err = c.listen(ctx, check); err == nil {
		c.address, err = c.listen(ctx, c.exchange.Handler())
	}
	if err != nil {
		cancel()
		return nil, errors.New("the demo clinic cannot open a port on this computer")
	}
	go c.work(ctx)
	go c.day(ctx)
	return c, nil
}

func (c *Clinic) listen(ctx context.Context, h http.Handler) (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ErrorLog: slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)}
	context.AfterFunc(ctx, func() { _ = srv.Close() })
	go func() { _ = srv.Serve(l) }()
	return "http://" + l.Addr().String(), nil
}

// Close stops everything and forgets it.
func (c *Clinic) Close() { c.stop() }

// errBad is something the person asked for that cannot be done. Its text is ours, so it may be shown.
type errBad string

func (e errBad) Error() string { return string(e) }

func (c *Clinic) nudge() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// add keeps a job. The clinic saves first: care never waits for a check or a network.
func (c *Clinic) add(j *Job, record any) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	j.ID, j.At, j.State, j.Reasons, j.record = uuid(), time.Now(), "waiting", []reason{}, raw
	c.mu.Lock()
	if j.day && !c.playing { // paused while this patient was being made up
		c.mu.Unlock()
		return nil
	}
	if len(c.jobs) >= mostJobs { // forget the oldest that is finished, and never one still to be sent
		i := slices.IndexFunc(c.jobs, func(j *Job) bool { return j.State != "waiting" })
		if i < 0 {
			c.mu.Unlock()
			return errBad(fmt.Sprintf("%d are already waiting to be sent. Let those go first, or press Clear", mostJobs))
		}
		c.jobs = slices.Delete(c.jobs, i, i+1)
	}
	c.jobs = append(c.jobs, j)
	c.mu.Unlock()
	c.nudge()
	return nil
}

// save writes the records of one visit, with the mistakes switched on for everyone and those of this visit.
func (c *Clinic) save(title, kind string, f Form, s scenario) error {
	if kinds[kind] == nil {
		return errBad("There is no such kind of visit. Pick one from the list")
	}
	b := maker{}
	c.mu.Lock()
	for _, x := range c.bugs {
		b[x.Code] = x.On
	}
	c.mu.Unlock()
	for _, code := range s.bugs {
		b[code] = true
	}
	if rest, ok := strings.CutPrefix(title, "It "); ok { // in the list of scenarios its heading says who
		if title = "The clinic software " + rest; len(s.bugs) == 0 {
			title = "The exchange " + rest
		}
	}
	who := strings.TrimSpace(f.Given + " " + f.Family)
	if len(f.team) > 0 {
		who = strconv.Itoa(len(f.team)) + " children"
	} else if who == "" {
		who = "No name yet"
	}
	j := &Job{Who: who, Title: title, Kind: kind, fault: s.fault, day: s.day}
	if s.Code != "" {
		if c.front == nil { // what another system will do cannot be known beforehand
			j.expect = &s.expect
		}
	}
	return c.add(j, b.visit(kind, f))
}

// invent has Harmattan make up the children. The same seed gives the same ones.
func invent(n int, seed uint64) ([]Form, error) {
	raw, err := patients.Bundle(n, seed)
	if err != nil {
		return nil, err
	}
	var b struct {
		Entry []struct {
			Resource struct {
				ResourceType, BirthDate, Gender string
				Name                            []struct {
					Family string
					Given  []string
				}
				Address    []struct{ State, District string }
				Identifier []struct{ Value string }
			}
		}
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	var all []Form
	for _, e := range b.Entry {
		if r := e.Resource; r.ResourceType == "Patient" {
			all = append(all, Form{Given: r.Name[0].Given[0], Family: r.Name[0].Family, BirthDate: r.BirthDate, Gender: r.Gender, State: r.Address[0].State, LGA: r.Address[0].District, NIN: r.Identifier[0].Value})
		}
	}
	return all, nil
}

// play does one scenario, to the ordinary patient or to one invented from a seed.
func (c *Clinic) play(code string, seed *uint64) error {
	for _, g := range scenarios {
		i := slices.IndexFunc(g.All, func(s scenario) bool { return s.Code == code })
		if i < 0 {
			continue
		}
		s, f, title, team := g.All[i], usual(), g.All[i].Title, uint64(7)
		if seed != nil {
			one, err := invent(1, *seed)
			if err != nil {
				return err
			}
			f, title, team = one[0], fmt.Sprintf("%s (seed %d)", s.Title, *seed), *seed
		}
		if s.change != nil {
			s.change(&f)
		}
		if s.kind == "outreach" {
			var err error
			if f.team, err = invent(20, team); err != nil {
				return err
			}
		}
		return c.save(title, s.kind, f, s)
	}
	return errBad("There is no such scenario. Pick one from the list")
}

func (c *Clinic) situation(code string) error {
	for _, s := range patients.Situations() {
		if s.Code == code {
			return c.add(&Job{Title: s.Title, Kind: "situation", expect: &Expect{State: "checked", Answer: s.Expect}}, json.RawMessage(s.Text()))
		}
	}
	return errBad("There is no such situation. Pick one from the list")
}

// often is the work an invented patient can have, in the order a mix takes it.
var often = [][2]string{{"registration", "Registration"}, {"vaccine", "Vaccine dose"}, {"medicine", "Medicine"}, {"claim", "Insurance claim"}, {"lab", "Blood test"}, {"referral", "Referral"}}

func (c *Clinic) crowd(n int, seed uint64, kind string) error {
	if n < 1 || n > 50 {
		return errBad("Ask for 1 to 50 patients")
	}
	some := often
	if kind != "mixed" {
		i := slices.IndexFunc(often, func(k [2]string) bool { return k[0] == kind })
		if i < 0 {
			return errBad("There is no such kind of visit. Pick one from the list")
		}
		some = often[i : i+1]
	}
	all, err := invent(n, seed)
	if err != nil {
		return err
	}
	for i, f := range all {
		stock(&f)
		k := some[i%len(some)]
		if err := c.save(fmt.Sprintf("%s for invented patient %d (seed %d)", k[1], i+1, seed), k[0], f, scenario{}); err != nil {
			return err
		}
	}
	return nil
}

func (c *Clinic) clear() {
	c.mu.Lock()
	c.playing = false
	c.mu.Unlock()
	c.settle() // or a record on its way would arrive after the exchange was emptied
	defer c.sending.Unlock()
	c.mu.Lock()
	c.jobs, c.bugs = nil, slices.Clone(mistakes)
	c.mu.Unlock()
	c.exchange.Reset()
}

// settle takes sending once the job on its way has ended. One that takes long is stopped, and stays waiting.
func (c *Clinic) settle() {
	late := time.AfterFunc(2*time.Second, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.cut != nil {
			c.cut()
		}
	})
	c.sending.Lock()
	late.Stop()
}

// beat is the time between two patients on a day that plays by itself, and alone is how long it goes on with nobody watching.
var beat, alone = 2500 * time.Millisecond, time.Minute

// ordinary is a day at the clinic: mostly good work, with the flags and mistakes any clinic has. The person at the page decides about bugs and a failing exchange.
var ordinary = []string{"register", "vaccine", "newborn", "medicine", "claim", "short-id", "referral", "old-card", "vaccine", "bug-state", "one-name", "medicine", "blood-test", "register", "bug-birth"}

// day plays an ordinary day until someone pauses it or nobody is looking.
func (c *Clinic) day(ctx context.Context) {
	tick := time.NewTicker(beat)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		c.mu.Lock()
		if time.Since(c.looked) > alone {
			c.playing = false
		}
		// While the exchange is down, the queue does not grow without end. One record that a real system never takes does not end the day.
		waiting, stuck := 0, 0
		for _, j := range c.jobs {
			if j.State == "waiting" {
				if waiting++; c.front != nil && j.Tries >= patience {
					stuck++
				}
			}
		}
		next := c.playing && waiting == stuck && stuck < 10
		code := ordinary[c.turn%len(ordinary)]
		if next {
			c.turn++
		}
		c.mu.Unlock()
		if next {
			_ = c.visit(code, rand.Uint64N(1_000_000))
		}
	}
}

// visit is one patient of the day. Nothing is expected of it, because the person may be breaking things meanwhile.
func (c *Clinic) visit(code string, seed uint64) error {
	one, err := invent(1, seed)
	if err != nil {
		return err
	}
	for _, g := range scenarios {
		if i := slices.IndexFunc(g.All, func(s scenario) bool { return s.Code == code }); i >= 0 {
			s, f := g.All[i], one[0]
			if s.change != nil {
				s.change(&f)
			}
			return c.save(s.Title, s.kind, f, scenario{bugs: s.bugs, day: true})
		}
	}
	return errBad("There is no such scenario. Pick one from the list")
}

// work takes jobs one at a time and in order. One that keeps failing lets those behind it go first.
func (c *Clinic) work(ctx context.Context) {
	for {
		c.sending.Lock()
		c.mu.Lock()
		i := -1
		for n, j := range c.jobs {
			if j.State == "waiting" && (i < 0 || j.Tries/patience < c.jobs[i].Tries/patience) {
				i = n
			}
		}
		var j Job
		if i >= 0 && c.jobs[i].day && !c.playing { // paused while this patient waited
			c.jobs = slices.Delete(c.jobs, i, i+1)
			c.mu.Unlock()
			c.sending.Unlock()
			continue
		}
		var one context.Context
		if i >= 0 {
			j = *c.jobs[i]
			one, c.cut = context.WithCancel(ctx)
		}
		c.mu.Unlock()
		if i < 0 {
			c.sending.Unlock()
			select {
			case <-c.wake:
				continue
			case <-ctx.Done():
				return
			}
		}
		c.step(one, &j)
		c.mu.Lock()
		c.cut()
		c.cut = nil
		if i := slices.IndexFunc(c.jobs, func(k *Job) bool { return k.ID == j.ID }); i >= 0 { // it may have been cleared meanwhile
			c.jobs[i] = &j
		}
		c.mu.Unlock()
		c.sending.Unlock()
		if j.State == "waiting" {
			select {
			case <-time.After(c.rest(j.Tries)):
			case <-ctx.Done():
				return
			}
		}
	}
}

// rest is the wait before another try. A real test system gets longer and longer waits.
func (c *Clinic) rest(tries int) time.Duration {
	if c.front == nil {
		return pause
	}
	return pause * time.Duration(min(tries, 20))
}

// step takes a job as far as it will go now. One that could not be sent stays waiting.
func (c *Clinic) step(ctx context.Context, j *Job) {
	j.Tries++
	defer func() {
		if j.State != "waiting" {
			j.judge()
		}
	}()
	if j.Kind == "situation" {
		// Ready-made situations are set on a fixed day, and only the checker itself can be told the day.
		b := intake.Batch{Invented: true, Most: intake.SharedMost}
		if err := b.Add("record", j.record); err != nil {
			j.State, j.Answer = "staff", "not_checked"
			return
		}
		rep := report.New("", c.engine.Pack, patients.AsOf.Format(time.DateOnly), c.engine.Check(ctx, b, patients.AsOf))
		j.State, j.Answer = "checked", string(live.Worst(rep))
		for _, r := range rep.Results {
			for _, f := range r.Findings {
				j.Reasons = append(j.Reasons, reason{f.Code, f.Title + ". Fix: " + f.Fix})
			}
		}
		return
	}
	if j.Answer == "" && !c.ask(ctx, j) {
		return
	}
	c.tally(j)
	res, err := c.send(ctx, http.MethodPost, "/fhir", j.record)
	c.tally(j)
	staff := func(why string) { j.State, j.Reasons = "staff", append(j.Reasons, reason{"", why}) }
	switch {
	case err != nil || slices.Contains([]int{http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout}, res.status):
		return // no answer: the guard makes a repeat safe
	case res.status == http.StatusInsufficientStorage: // it stays full, so the day stops too
		staff("The exchange is full. Press Clear to empty it, then play again.")
		c.mu.Lock()
		c.playing = false
		c.mu.Unlock()
	case res.status >= 500 && j.Tries < patience:
		return
	case res.status >= 500:
		staff(fmt.Sprintf("The exchange failed on it %d times (%d), so the others could go on.", j.Tries, res.status))
	case res.status >= 300:
		staff(fmt.Sprintf("The exchange refused it (%d).", res.status))
	case j.Kind == "lookup":
		c.find(ctx, j)
	default:
		if j.State = "sent"; j.expect != nil && j.expect.Kept > 0 {
			n := j.kept
			j.Kept = &n
		}
	}
}

// ask puts the record to Harmattan's live service, and says whether it may leave. Only accept and flag may.
func (c *Clinic) ask(ctx context.Context, j *Job) bool {
	res, err := c.call(ctx, http.MethodPost, c.check+"/check", j.record, 35*time.Second, http.Header{"Authorization": {"Bearer " + c.key}, "X-Request-ID": {j.ID}})
	if err != nil || res.status == http.StatusServiceUnavailable {
		return false // not reachable: keep it and ask later
	}
	var out struct {
		Issue []struct {
			Severity string
			Details  struct {
				Text   string
				Coding []struct{ Code string }
			}
		}
	}
	_ = json.Unmarshal(res.body, &out)
	for _, i := range out.Issue {
		if i.Severity == "information" {
			continue
		}
		r := reason{Text: i.Details.Text}
		if len(i.Details.Coding) > 0 {
			r.Rule = i.Details.Coding[0].Code
		}
		j.Reasons = append(j.Reasons, r)
	}
	j.Answer = "not_checked"
	if a := res.header.Get(live.AnswerHeader); a != "" && (res.status == http.StatusOK || res.status == http.StatusUnprocessableEntity) {
		j.Answer = a
	}
	if j.Answer != "accept" && j.Answer != "flag" {
		j.State = "staff"
		return false
	}
	if j.fault != nil {
		raw, _ := json.Marshal(j.fault)
		_, _ = c.call(ctx, http.MethodPost, c.address+"/api/practice", raw, 5*time.Second, http.Header{"Content-Type": {"application/json"}})
	}
	return true
}

// tally counts what the exchange saved since the last look, for the job that sent last. A record can be saved after the
// clinic stopped waiting for the answer, and other patients may be sent between two tries of one job.
func (c *Clinic) tally(j *Job) {
	held := c.exchange.Held("clinic")
	more := max(0, held-c.held)
	c.held = held
	if c.last == j.ID {
		j.kept += more
		return
	}
	c.mu.Lock()
	for _, k := range c.jobs {
		if k.ID == c.last {
			k.kept += more
		}
	}
	c.mu.Unlock()
	c.last = j.ID
}

// find asks the exchange which patients already have this national ID.
func (c *Clinic) find(ctx context.Context, j *Job) {
	var b struct {
		Entry []struct {
			Resource struct {
				Identifier []struct{ System, Value string }
			}
		}
	}
	_ = json.Unmarshal(j.record, &b)
	j.State = "sent"
	for _, id := range b.Entry[0].Resource.Identifier {
		if id.System == clinicNumbers {
			continue
		}
		res, err := c.send(ctx, http.MethodGet, "/fhir/Patient?"+url.Values{"identifier": {id.System + "|" + id.Value}}.Encode(), nil)
		if err != nil || res.status != http.StatusOK {
			j.State = "waiting"
			return
		}
		var got struct{ Entry []json.RawMessage }
		_ = json.Unmarshal(res.body, &got)
		if len(got.Entry) > 0 {
			j.State = "found"
		}
		j.Reasons = append(j.Reasons, reason{"", "Patients the exchange already has with this national ID: " + strconv.Itoa(len(got.Entry))})
	}
}

// send asks the exchange, and signs in first when it wants that, as real software must.
func (c *Clinic) send(ctx context.Context, method, path string, body []byte) (answer, error) {
	ask := func() (answer, error) {
		head := http.Header{}
		if c.token != "" {
			head.Set("Authorization", "Bearer "+c.token)
		}
		return c.call(ctx, method, c.address+path, body, 5*time.Second, head)
	}
	res, err := ask()
	if err != nil || res.status != http.StatusUnauthorized || c.front != nil {
		return res, err
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {practice.Client}, "client_secret": {practice.Secret}}.Encode()
	got, err := c.call(ctx, http.MethodPost, c.address+"/auth/token", []byte(form), 5*time.Second, http.Header{"Content-Type": {"application/x-www-form-urlencoded"}})
	var t struct {
		Token string `json:"access_token"`
	}
	if err != nil {
		return got, err // the line broke, so the visit waits and is sent again
	}
	if got.status == http.StatusTooManyRequests || got.status >= 500 {
		return got, nil
	}
	if json.Unmarshal(got.body, &t) != nil || t.Token == "" {
		return res, nil
	}
	c.token = t.Token
	return ask()
}

type answer struct {
	status int
	header http.Header
	body   []byte
}

func (c *Clinic) call(ctx context.Context, method, to string, body []byte, wait time.Duration, head http.Header) (answer, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, method, to, bytes.NewReader(body))
	if err != nil {
		return answer{}, err
	}
	r.Header.Set("Content-Type", "application/fhir+json")
	r.Header.Set("Accept", "application/fhir+json, application/json")
	r.Header.Set(practice.From, "clinic")
	for k, v := range head {
		r.Header[http.CanonicalHeaderKey(k)] = v
	}
	res, err := c.client.Do(r)
	if err != nil {
		return answer{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	return answer{res.StatusCode, res.Header, raw}, err
}

// judge compares how it ended with what the scenario says must happen.
func (j *Job) judge() {
	e := j.expect
	if e == nil {
		return
	}
	ok := j.State == e.State && j.Answer == e.Answer && j.Tries >= e.Tries && (e.Kept == 0 || j.Kept != nil && *j.Kept == e.Kept) &&
		(e.Rule == "" || slices.ContainsFunc(j.Reasons, func(r reason) bool { return strings.HasPrefix(r.Rule, e.Rule) }))
	j.AsExpected = &ok
}

func (c *Clinic) list() []Job {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Job, 0, len(c.jobs))
	for _, j := range c.jobs {
		out = append(out, *j)
	}
	slices.Reverse(out)
	return out
}

// Result is how one part of a full run went.
type Result struct {
	What   string   `json:"what"`
	Pass   bool     `json:"pass"`
	Answer string   `json:"answer"`
	State  string   `json:"state"`
	Rules  []string `json:"rules"`
}

// Play goes through every scenario, every ready-made situation and 30 invented patients, and says how each went.
func (c *Clinic) Play(ctx context.Context) ([]Result, error) {
	c.clear()
	for _, g := range scenarios {
		for _, s := range g.All {
			if err := c.play(s.Code, nil); err != nil {
				return nil, err
			}
		}
	}
	for _, s := range patients.Situations() {
		if err := c.situation(s.Code); err != nil {
			return nil, err
		}
	}
	if err := c.crowd(30, 7, "mixed"); err != nil {
		return nil, err
	}
	for {
		all := c.list()
		if !slices.ContainsFunc(all, func(j Job) bool { return j.State == "waiting" }) {
			slices.Reverse(all)
			var out []Result
			for _, j := range all {
				r := Result{What: j.Title, Pass: j.State == "sent", Answer: j.Answer, State: j.State, Rules: []string{}}
				if j.AsExpected != nil {
					r.Pass = *j.AsExpected
				}
				for _, x := range j.Reasons {
					if x.Rule != "" && !slices.Contains(r.Rules, x.Rule) {
						r.Rules = append(r.Rules, x.Rule)
					}
				}
				out = append(out, r)
			}
			return out, nil
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("the run was stopped before the end")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// Page serves the clinic and its calls. It belongs behind the checker's own guard, which refuses other site names.
func (c *Clinic) Page(menu []look.Link) http.Handler {
	mux := http.NewServeMux()
	look.Mount(mux)
	own := func(name string) []byte {
		b, err := files.ReadFile("static/" + name)
		if err != nil {
			panic("missing built-in file " + name) // a build mistake, caught by the tests
		}
		return b
	}
	for _, name := range []string{"clinic.js", "clinic.css"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", look.Kind(name))
			_, _ = w.Write(own(name))
		})
	}
	body := string(own("index.html"))
	if c.front != nil {
		body = strings.Replace(body, "and nothing leaves this computer.", "and the records go on to your test system, "+html.EscapeString(c.front.Redacted())+".", 1)
	}
	mux.HandleFunc("GET /{$}", web.Show(look.Page{Title: "Demo clinic simulator | Harmattan", Class: "app", Home: "../", Menu: menu, Body: look.Own([]byte(body)), Styles: []string{"clinic.css"}, Scripts: []string{"clinic.js"}}))
	get := func(path string, v func() any) {
		mux.HandleFunc("GET /api/"+path, func(w http.ResponseWriter, _ *http.Request) { web.Send(w, http.StatusOK, v()) })
	}
	get("scenarios", func() any { return scenarios[:offered] })
	get("jobs", func() any { return c.list() })
	today := func() any {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.looked = time.Now()
		held, waiting := 0, 0
		for _, j := range c.jobs {
			switch j.State {
			case "staff":
				held++
			case "waiting":
				if j.Tries > 0 { // it was tried, and could not be sent
					waiting++
				}
			}
		}
		return m{"playing": c.playing, "held": held, "waiting": waiting, "fault": c.exchange.Fault()}
	}
	get("day", today)
	act(mux, "day", func(in struct{ On bool }) error {
		c.mu.Lock()
		c.playing, c.looked = in.On, time.Now()
		c.mu.Unlock()
		if !in.On { // nothing arrives once this has answered
			c.settle()
			c.sending.Unlock()
		}
		return nil
	})
	get("bugs", func() any { c.mu.Lock(); defer c.mu.Unlock(); return slices.Clone(c.bugs) })
	mux.HandleFunc("GET /api/record", func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		i := slices.IndexFunc(c.jobs, func(j *Job) bool { return j.ID == r.URL.Query().Get("id") })
		var raw json.RawMessage
		if i >= 0 {
			raw = c.jobs[i].record
		}
		c.mu.Unlock()
		if raw == nil {
			web.Fail(w, http.StatusNotFound, "That record was cleared. Run the scenario again to see it.")
			return
		}
		var v any
		_ = json.Unmarshal(raw, &v) // we wrote it
		web.Send(w, http.StatusOK, json.RawMessage(patients.Text(v)))
	})
	act(mux, "scenarios", func(in struct {
		Code string
		Seed *uint64
	}) error {
		return c.play(in.Code, in.Seed)
	})
	act(mux, "invent", func(in struct {
		N    int
		Seed uint64
		Kind string
	}) error {
		return c.crowd(in.N, in.Seed, in.Kind)
	})
	act(mux, "jobs", func(in struct {
		Form
		Kind string
	}) error {
		if in.Kind == "outreach" {
			return errBad("Play this one from the scenarios")
		}
		if !in.usable() {
			return errBad("Keep each part under 80 characters")
		}
		return c.save("A patient you typed in", in.Kind, in.Form, scenario{})
	})
	act(mux, "bugs", func(in struct {
		Code string
		On   bool
	}) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		i := slices.IndexFunc(c.bugs, func(b bug) bool { return b.Code == in.Code })
		if i < 0 {
			return errBad("There is no such bug. Pick one from the list")
		}
		c.bugs[i].On = in.On
		return nil
	})
	act(mux, "clear", func(struct{}) error { c.clear(); return nil })
	return mux
}

// Exchange serves the exchange's page and its FHIR address. The clinic uses a private address of its own.
func (c *Clinic) Exchange() http.Handler { return c.exchange.Page() }

// act runs a change someone asked for. Another website cannot send this type without asking first, and is never let.
func act[T any](mux *http.ServeMux, path string, do func(T) error) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		raw, ok := web.Read(w, r, 16<<10)
		if !ok {
			return
		}
		var in T
		if err := json.Unmarshal(raw, &in); err != nil {
			web.Fail(w, http.StatusBadRequest, "Something in the form can't be used. Check each part, then try again.")
			return
		}
		err := do(in)
		if bad := errBad(""); errors.As(err, &bad) {
			web.Fail(w, http.StatusBadRequest, bad.Error()+".")
		} else if err != nil {
			web.Fail(w, http.StatusInternalServerError, "The demo clinic could not do that. Press Clear, then try again.")
		} else {
			web.Send(w, http.StatusOK, m{"ok": true})
		}
	})
}
