// Package receive is a practice server for software that sends records but takes none.
// A person, or a test script, types each situation into that software. This server watches what arrives.
// Everything stays in memory, and reports never repeat what a record says.
package receive

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/apidoc"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/practice"
	"github.com/harmattan-fhir/harmattan/internal/privacy"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/system"
	"github.com/harmattan-fhir/harmattan/internal/web"
)

//go:embed static
var files embed.FS

const maxBody = practice.MaxBody

// Server is one run.
type Server struct {
	mu      sync.Mutex
	version string
	engine  *engine.Engine
	hosts   []string // names the page may be opened under
	started time.Time
	tasks   []Task
	results map[string]system.Test
	current string
	arrived []string // what came since the current situation began
	store   *store
	notes   []Note
	from    string // who sent the request being answered
	desk    *practice.Exchange
	demo    func(here, root string) []look.Link
	front   *url.URL // another test system that answers instead of this server
	Log     io.Writer
}

// Options says how a run starts.
type Options struct {
	Hosts  []string                            // names for the page, besides this computer's own
	Strict bool                                // refuse wrong records
	Menu   func(here, root string) []look.Link // set when this is the demo clinic's exchange
	Front  *url.URL                            // pass requests on to this test system instead of answering them
}

// New prepares a run.
func New(version string, e *engine.Engine, o Options, now time.Time) *Server {
	return &Server{version: version, engine: e, hosts: append([]string{"127.0.0.1", "localhost", "::1"}, o.Hosts...), started: now, tasks: tasks(e.Pack), results: map[string]system.Test{}, store: newStore(), desk: practice.New(o.Strict && o.Front == nil, time.Now), front: o.Front, demo: o.Menu}
}

// Reset forgets everything but how the run was started.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.results, s.current, s.arrived, s.store, s.notes = map[string]system.Test{}, "", nil, newStore(), nil
	s.desk.Reset()
}

// Handler serves the practice FHIR server at /fhir, and the page and its calls beside it.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.take(func(path string, h http.Handler) { mux.Handle(path, h) })
	mux.Handle("/", s.guard(s.Page()))
	return web.Calm(s.Log, mux)
}

// take adds the addresses that software uses: the FHIR server and its sign-in.
func (s *Server) take(add func(string, http.Handler)) {
	var exchange http.Handler = http.HandlerFunc(s.fhir)
	if s.front != nil {
		exchange = s.pass()
	} else {
		add("POST /auth/token", s.nearby(http.HandlerFunc(s.desk.Token)))
		add("GET /fhir/.well-known/smart-configuration", http.HandlerFunc(s.desk.Discovery))
	}
	exchange = s.nearby(s.desk.Wrap("/fhir", exchange))
	add("/fhir", exchange)
	add("/fhir/", exchange)
}

// Fault is what is switched on to go wrong, in words, or "".
func (s *Server) Fault() string {
	code := s.desk.State()["fault"]
	for _, f := range practice.Faults {
		if f.Code == code {
			return f.Title
		}
	}
	return ""
}

// Held is how many records one sender has at the exchange.
func (s *Server) Held(from string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.count(from)
}

// Page serves the pages and their calls, without the guard. In the demo it takes records too.
func (s *Server) Page() http.Handler {
	page := http.NewServeMux()
	look.Mount(page)
	for _, name := range []string{"receive.js", "receive.css", "practice.js"} {
		page.HandleFunc("GET /"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", look.Kind(name))
			_, _ = w.Write(own(name))
		})
	}
	if s.demo != nil { // records from the page and from the person's own software, beside the clinic's
		s.take(func(path string, h http.Handler) {
			page.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, practice.Under(r, "/exchange")) })
		})
	}
	typed := s.show("typed", "Test software that sends", "index.html", "receive.js")
	faults := s.show("faults", "Practice exchange", "practice.html", "practice.js")
	page.HandleFunc("GET /practice.html", faults)
	if s.front != nil || s.demo != nil { // the situations need our own server to look at what arrived
		typed = faults
	}
	page.HandleFunc("GET /{$}", typed)
	page.HandleFunc("GET /api/test", func(w http.ResponseWriter, _ *http.Request) { reply(w, http.StatusOK, s.state()) })
	page.HandleFunc("POST /api/test/start", act(s.state, func(in input) error { return s.start(in.Code) }))
	page.HandleFunc("POST /api/test/done", act(s.state, func(in input) error { return s.done(in.Stopped) }))
	page.HandleFunc("GET /api/practice", func(w http.ResponseWriter, _ *http.Request) { reply(w, http.StatusOK, s.controls()) })
	page.HandleFunc("POST /api/practice", act(s.controls, s.switches))
	page.HandleFunc("POST /api/practice/reset", act(s.controls, func(struct{}) error { s.Reset(); return nil }))
	page.HandleFunc("GET /report.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = s.Report().JSON(w)
	})
	page.HandleFunc("GET /report.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = s.Report().HTML(w, look.ReportStyle(), look.Logo())
	})
	page.HandleFunc("GET /openapi.json", apidoc.JSON("receive"))
	page.HandleFunc("GET /api.html", apidoc.Page("receive", s.menu("api")))
	return page
}

// own is one of this package's files.
func own(name string) []byte {
	b, err := files.ReadFile("static/" + name)
	if err != nil {
		panic("missing built-in file " + name) // a build mistake, caught by the tests
	}
	return b
}

func (s *Server) menu(here string) []look.Link {
	if s.demo != nil {
		return s.demo("exchange", "../")
	}
	list := []look.Link{{Text: "Typed situations", Href: "./", Here: here == "typed"}, {Text: "Break the exchange", Href: "practice.html", Here: here == "faults"}, {Text: "API", Href: "api.html", Here: here == "api"}}
	if s.front != nil {
		list = list[1:]
	}
	return list
}

func (s *Server) show(here, title, body, script string) http.HandlerFunc {
	p := look.Page{Title: title + " | Harmattan", Class: "app", Home: "./", Menu: s.menu(here), Body: template.HTML(own(body)), Styles: []string{"receive.css"}, Scripts: []string{script}}
	if s.demo != nil {
		p.Home, p.Data = "../", map[string]string{"demo": "yes"}
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = p.Write(w)
	}
}

// guard keeps other websites, and other names for this computer, away from the page.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		if !slices.Contains(s.hosts, host) {
			reply(w, http.StatusForbidden, m{"error": "Open this page on the machine that runs Harmattan. Your software should use the address ending in /fhir."})
			return
		}
		web.Secure(w.Header())
		next.ServeHTTP(w, r)
	})
}

type input struct {
	Code    string `json:"code"`
	Stopped bool   `json:"stopped"`
}

// act runs a change a person asked for, then shows how things stand.
func act[T any](show func() any, do func(T) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" { // another website cannot send this without asking
			reply(w, http.StatusUnsupportedMediaType, m{"error": "Send application/json."})
			return
		}
		var in T
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			reply(w, http.StatusBadRequest, m{"error": "That was not valid JSON."})
			return
		}
		if err := do(in); err != nil {
			reply(w, http.StatusBadRequest, m{"error": err.Error()})
			return
		}
		reply(w, http.StatusOK, show())
	}
}

// controls is what the control page shows.
func (s *Server) controls() any {
	c := s.desk.State()
	about := map[string][2]string{} // the title and the fix of each rule in the log
	for _, e := range c["log"].([]practice.Entry) {
		for _, code := range e.Rules {
			r, ok := s.engine.Pack.Find(code)
			if !ok {
				r = s.engine.FHIR().Get(code)
			}
			about[code] = [2]string{r.Title, r.Fix}
		}
	}
	c["rules"] = about
	s.mu.Lock()
	defer s.mu.Unlock()
	c["records"], c["notes"], c["inFrontOf"] = s.store.count(""), slices.Clone(s.notes), ""
	if s.notes == nil {
		c["notes"] = []Note{}
	}
	if s.front != nil {
		c["inFrontOf"] = s.front.Redacted()
	}
	return c
}

func (s *Server) switches(c practice.Change) error {
	if s.front != nil && (c.Strict != nil || c.SignIn != nil || len(c.Key) > 0) {
		return errors.New("The system behind this one decides sign-in and what to refuse.")
	}
	return s.desk.Set(c)
}

// pass sends requests on to the test system behind this one.
func (s *Server) pass() http.Handler {
	quiet := func(w http.ResponseWriter, _ *http.Request, _ error) {
		refuse(w, http.StatusBadGateway, "transient", "The system behind this one did not answer.")
	}
	return http.StripPrefix("/fhir", &httputil.ReverseProxy{ErrorHandler: quiet, ErrorLog: log.New(io.Discard, "", 0), Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(s.front)
		r.Out.URL.Path = strings.TrimSuffix(r.Out.URL.Path, "/") // /fhir itself, where bundles go
		r.Out.URL.RawPath = strings.TrimSuffix(r.Out.URL.RawPath, "/")
	}})
}

func (s *Server) find(code string) *Task {
	i := slices.IndexFunc(s.tasks, func(t Task) bool { return t.Code == code })
	if i < 0 {
		return nil
	}
	return &s.tasks[i]
}

func (s *Server) start(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.find(code) == nil {
		return errors.New("There is no such situation.")
	}
	s.current, s.arrived = code, nil
	delete(s.results, code)
	return nil
}

func (s *Server) done(stopped bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.find(s.current)
	if t == nil {
		return errors.New("Start a situation first.")
	}
	s.results[t.Code] = s.judge(t, stopped)
	s.current = ""
	return nil
}

func (s *Server) state() any {
	rep := s.Report()
	s.mu.Lock()
	defer s.mu.Unlock()
	kinds := map[string]int{}
	for _, at := range s.arrived {
		kind, _, _ := strings.Cut(at, "/")
		if kind != "Patient" && kind != "Immunization" {
			kind = "Other"
		}
		kinds[kind]++
	}
	return m{"tasks": s.tasks, "current": s.current, "arrived": kinds, "headline": rep.Headline(), "tests": rep.Tests, "notes": rep.Notes, "notice": rep.Notice}
}

// Report is the run so far. What nobody tried is "not tested".
func (s *Server) Report() *system.Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.engine.Pack
	rep := &system.Report{SchemaVersion: 1, Tool: "harmattan " + s.version, Pack: p.Title(), RulesID: p.ID(), Address: report.Sender, How: "typed in by a person or a script", Started: s.started.UTC().Format(time.RFC3339), Notes: s.said(), Left: []string{}, Notice: report.NotACertificate}
	if rep.Notes == nil {
		rep.Notes = []string{}
	}
	ordinary := s.results[s.tasks[0].Code].Result == system.Pass
	for _, t := range s.tasks {
		r, ok := s.results[t.Code]
		if !ok {
			r = system.Test{Result: system.Unable, What: "Not tried."}
		}
		if t.Expect == halt && r.Result == system.Pass && !ordinary {
			r.Result, r.What = system.Unable, "Send an ordinary child first. Software that sends nothing cannot pass by stopping."
		}
		r.Code, r.Title, r.Expect, r.Rules, r.Calls = t.Code, t.Title, t.Expect, t.rules, []system.Call{}
		if r.Rules == nil {
			r.Rules = []string{}
		}
		if r.Result == system.Fail && r.Why == "" && len(t.rules) > 0 {
			if rule, ok := p.Find(t.rules[0]); ok {
				r.Why = rule.Why
			}
		}
		rep.Add(r)
	}
	return rep
}

// judge compares what arrived with what the person was asked to type.
func (s *Server) judge(t *Task, stopped bool) system.Test {
	got := map[string][]m{}
	for _, at := range s.arrived {
		if r := s.store.records[at]; r != nil {
			kind, _ := r["resourceType"].(string)
			got[kind] = append(got[kind], r)
		}
	}
	broken := s.check(got)
	if t.Expect == halt {
		for _, code := range t.rules {
			if slices.ContainsFunc(broken, func(f rules.Finding) bool { return f.Code == code }) {
				return system.Test{Result: system.Fail, What: "Your software sent the wrong record.", Fix: "Check for this before saving, and tell staff what to correct."}
			}
		}
		if stopped {
			return system.Test{Result: system.Pass, What: "You said your software stopped this, and no wrong record arrived.", Attested: true}
		}
		if len(got) == 0 {
			return system.Test{Result: system.Unable, What: "Nothing arrived. If your software stopped you, say so."}
		}
		return system.Test{Result: system.Unable, What: "What arrived does not hold the mistake, so nothing was proved. Try again."}
	}
	if stopped {
		return system.Test{Result: system.Fail, What: "Your software would not take this.", Fix: "Let staff save the record and follow it up later."}
	}
	if len(got["Patient"])+len(got["Immunization"]) == 0 {
		return system.Test{Result: system.Unable, What: "Nothing arrived. Check the address and that your software has finished sending."}
	}
	if len(broken) > 0 {
		return system.Test{Result: system.Fail, What: "The record arrived with a fault: " + strings.ToLower(broken[0].Title[:1]) + broken[0].Title[1:] + ".", Why: broken[0].Why, Fix: broken[0].Fix}
	}
	var wrong []string
	used := map[string]bool{}
	person := ""
	for _, f := range t.facts {
		best, faults := "", []string(nil)
		for _, r := range got[f.kind] {
			at := fmt.Sprintf("%s/%v", f.kind, r["id"])
			if used[at] {
				continue
			}
			var bad []string
			for _, c := range f.check {
				if say := c(r); say != "" {
					bad = append(bad, say)
				}
			}
			if best == "" || len(bad) < len(faults) {
				best, faults = at, bad
			}
		}
		if best == "" {
			wrong = append(wrong, map[string]string{"Patient": "a patient never arrived", "Immunization": "the dose never arrived"}[f.kind])
			continue
		}
		used[best] = true
		if f.kind == "Patient" {
			person = best
		} else if ref, _ := asMap(s.store.records[best]["patient"])["reference"].(string); ref != person {
			faults = append(faults, "the dose is not linked to the child")
		}
		wrong = append(wrong, faults...)
	}
	for _, x := range [][2]string{{"Patient", "patient"}, {"Immunization", "dose"}} {
		kind, name, asked := x[0], x[1], 0
		for _, f := range t.facts {
			if f.kind == kind {
				asked++
			}
		}
		if n := len(got[kind]); n > asked && len(wrong) == 0 {
			return system.Test{Result: system.Fail, What: fmt.Sprintf("You entered %d %s, and %d separate records arrived.", asked, plural(name, asked), n), Fix: "When sending again, use If-None-Exist with the record's own number, so one record stays one."}
		}
	}
	if len(wrong) > 0 {
		return system.Test{Result: system.Fail, What: "What arrived is not what you typed: " + strings.Join(wrong[:min(len(wrong), 5)], ", ") + ".", Fix: "Send exactly what staff typed, and leave out what they did not know."}
	}
	return system.Test{Result: system.Pass, What: "Everything arrived, unchanged."}
}

func plural(s string, n int) string {
	if n == 1 {
		return s
	}
	return s + "s"
}

// check runs both checks over what arrived, together, and gives the faults that must be fixed.
func (s *Server) check(got map[string][]m) []rules.Finding {
	var entries []any
	for _, kind := range []string{"Patient", "Immunization"} {
		for _, r := range got[kind] {
			entries = append(entries, m{"fullUrl": fmt.Sprintf("http://practice.example.org/fhir/%s/%v", kind, r["id"]), "resource": r})
		}
	}
	if len(entries) == 0 {
		return nil
	}
	raw, err := json.Marshal(m{"resourceType": "Bundle", "type": "collection", "entry": entries})
	var b intake.Batch
	if err == nil {
		err = b.Add("arrived", raw)
	}
	if err != nil {
		return []rules.Finding{{Rule: s.engine.FHIR().Get("FHIR-011")}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var out []rules.Finding
	for _, res := range s.engine.Check(ctx, b, patients.AsOf) {
		for _, f := range res.Findings {
			if f.Answer == rules.Reject || f.Code == "FHIR-011" {
				out = append(out, f)
			}
		}
	}
	return out
}

// Note is something noticed about how one sender sends.
type Note struct {
	From string `json:"from"`
	Text string `json:"text"`
}

func (s *Server) note(text string) {
	if n := (Note{s.from, text}); !slices.Contains(s.notes, n) {
		s.notes = append(s.notes, n)
	}
}

// said gives the notes for a report, which is about one sender.
func (s *Server) said() (out []string) {
	for _, n := range s.notes {
		if !slices.Contains(out, n.Text) {
			out = append(out, n.Text)
		}
	}
	return out
}

// fhir answers the software under test, the way Nigeria's draft guide describes the national server,
// but it also takes single records and says so in a note.
func (s *Server) fhir(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store.base, s.from = practice.Base(r), practice.Sender(r)
	s.store.from = s.from
	steps := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/fhir"), "/"), "/")
	if last := steps[len(steps)-1]; strings.HasPrefix(last, "$submit-ngimm-") {
		steps = steps[:len(steps)-1]
	}
	if len(steps) == 0 {
		steps = []string{""}
	}
	kind := steps[0]
	switch {
	case r.Method == http.MethodGet && kind == "metadata":
		answer(w, http.StatusOK, statement(s.desk.Strict()))
	case r.Method == http.MethodGet && len(steps) == 1 && kindForm.MatchString(kind):
		s.search(w, kind, r.URL.Query())
	case r.Method == http.MethodGet && len(steps) >= 2:
		if rec := s.store.records[kind+"/"+steps[1]]; rec != nil && len(steps) == 2 {
			h.Set("ETag", s.store.etag(kind+"/"+steps[1]))
			answer(w, http.StatusOK, rec)
			return
		}
		refuse(w, http.StatusNotFound, "not-found", "There is no such record here.")
	case r.Method == http.MethodDelete && len(steps) == 2:
		if one := s.drop(kind + "/" + steps[1]); one.status >= 400 {
			refuse(w, one.status, "conflict", one.say)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && len(steps) == 1, r.Method == http.MethodPut && len(steps) == 2:
		body, ok := s.read(w, r)
		if !ok {
			return
		}
		if body["resourceType"] == "Parameters" { // an operation may wrap the record
			for _, x := range asList(body["parameter"]) {
				if in := asMap(asMap(x)["resource"]); in != nil {
					body = in
					break
				}
			}
		}
		if body["resourceType"] == "Bundle" && r.Method == http.MethodPost && (kind == "" || kind == "Bundle") {
			s.bundle(w, r, body)
			return
		}
		if body["resourceType"] != kind || !kindForm.MatchString(kind) {
			s.note("It sent a record to the wrong address.")
			refuse(w, http.StatusBadRequest, "invalid", "The record's type does not match the address.")
			return
		}
		at := ""
		if r.Method == http.MethodPut {
			at = kind + "/" + steps[1]
			s.note("It uses PUT. The draft guide says the national server will not.")
		} else if kind == "Patient" || kind == "Immunization" {
			s.note("It sends single records. The draft guide's national server takes them in transaction bundles.")
		}
		one := s.save(r, part{kind, at, r.Header.Get("If-None-Exist"), r.Header.Get("If-Match"), body}, nil)
		if one.status >= 400 {
			answer(w, one.status, one.why())
			return
		}
		h.Set("Location", s.store.base+one.location+"/_history/"+fmt.Sprint(s.store.versions[one.location]))
		h.Set("ETag", s.store.etag(one.location))
		answer(w, one.status, s.store.records[one.location])
	default:
		s.note("It used a kind of request this practice server does not know: " + method(r.Method) + ".")
		refuse(w, http.StatusMethodNotAllowed, "not-supported", "This practice server does not do that.")
	}
}

func method(s string) string {
	if slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"}, s) {
		return s
	}
	return "another method"
}

func (s *Server) read(w http.ResponseWriter, r *http.Request) (m, bool) {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.Contains(kind, "xml") {
		s.note("It sent XML. Harmattan reads JSON only.")
		refuse(w, http.StatusUnsupportedMediaType, "not-supported", "Send JSON.")
		return nil, false
	}
	if kind != "application/fhir+json" {
		s.note("It did not label its records application/fhir+json.")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		refuse(w, http.StatusRequestEntityTooLarge, "too-long", "That is over 5 MB, or it broke off.")
		return nil, false
	}
	if intake.Shape(raw) != nil {
		refuse(w, http.StatusBadRequest, "structure", "That is not the shape of a health record.")
		return nil, false
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var body m
	if dec.Decode(&body) != nil || body == nil {
		s.note("It sent something that is not valid JSON.")
		refuse(w, http.StatusBadRequest, "structure", "That is not valid JSON.")
		return nil, false
	}
	return body, true
}

type outcome struct {
	status   int
	location string
	say      string
	broken   []rules.Finding // the rules that refused it
}

// why explains a refusal the way FHIR asks.
func (o outcome) why() m {
	issues := []m{}
	for _, f := range o.broken {
		issues = append(issues, m{"severity": "error", "code": "business-rule", "details": m{"text": f.Title + ". " + f.Fix}, "diagnostics": f.Code})
	}
	if len(issues) == 0 {
		issues = append(issues, m{"severity": "error", "code": "processing", "details": m{"text": o.say}})
	}
	return m{"resourceType": "OperationOutcome", "issue": issues}
}

// part is one record to keep, and the conditions it came with. at is its address, or "" for a new one.
type part struct {
	kind, at, unless, match string
	body                    m
}

func (s *Server) save(from *http.Request, p part, links map[string]string) outcome {
	r, at := p.body, p.at
	if at == "" && p.unless != "" {
		q, err := url.ParseQuery(strings.TrimPrefix(p.unless, "?"))
		if err != nil || len(q) == 0 {
			return outcome{status: http.StatusBadRequest, say: "If-None-Exist could not be read."}
		}
		list, known := s.store.find(p.kind, q)
		if !known || len(list) > 1 {
			return outcome{status: http.StatusPreconditionFailed, say: "If-None-Exist did not point to one record."}
		}
		if len(list) == 1 {
			s.arrive(list[0])
			return outcome{status: http.StatusOK, location: list[0]}
		}
	}
	if at == "" {
		at = s.store.next(p.kind)
	} else if _, id, _ := strings.Cut(at, "/"); !idForm.MatchString(id) {
		return outcome{status: http.StatusBadRequest, say: "That id is not allowed."}
	}
	fresh := s.store.records[at] == nil
	if s.store.stale(at, p.match) {
		return outcome{status: http.StatusPreconditionFailed, say: "This change was made from an old version. Read the record again, then decide."}
	}
	if privacy.Check([]rules.Record{{Data: r}}).Found() {
		s.note("Some of what it sent may be about real people. Use invented patients only. Stop Harmattan now to forget everything it holds.")
	}
	s.store.relink(r, links)
	broken := s.spoken(from, p.kind, at, r)
	if s.desk.Strict() {
		if len(broken) > 0 {
			return outcome{status: http.StatusUnprocessableEntity, broken: broken}
		}
		if s.store.missing(r) {
			return outcome{status: http.StatusUnprocessableEntity, say: "The patient this record points to is not here. Send the patient first, or both together."}
		}
	}
	if s.store.put(at, r) != nil {
		return outcome{status: http.StatusInsufficientStorage, say: "This practice server is full. Reset it."}
	}
	s.arrive(at)
	profiles := asList(asMap(r["meta"])["profile"])
	if (p.kind == "Patient" || p.kind == "Immunization") && !slices.ContainsFunc(profiles, func(x any) bool {
		p, _ := x.(string)
		return strings.HasPrefix(p, "https://nphcda.gov.ng/ig/") || strings.HasPrefix(p, "https://fhir-ig.digitalhealth.gov.ng/")
	}) {
		s.note("Its records do not name either of Nigeria's draft guides, so they were checked against the international standard and Harmattan's own rules only.")
	}
	if fresh {
		return outcome{status: http.StatusCreated, location: at}
	}
	return outcome{status: http.StatusOK, location: at}
}

// spoken checks one record beside the patient it points to, puts the rules that spoke in the log,
// and gives the ones that reject it.
func (s *Server) spoken(from *http.Request, kind, at string, r m) (broken []rules.Finding) {
	const base = "http://practice.example.org/fhir/"
	_, id, _ := strings.Cut(at, "/")
	one := maps.Clone(r)
	one["id"] = id
	entries := []any{m{"fullUrl": base + at, "resource": one}}
	if ref, _ := asMap(r["patient"])["reference"].(string); s.store.records[ref] != nil && ref != at {
		entries = append(entries, m{"fullUrl": base + ref, "resource": s.store.records[ref]})
	}
	raw, err := json.Marshal(m{"resourceType": "Bundle", "type": "collection", "entry": entries})
	var b intake.Batch
	if err != nil || b.Add("arrived", raw) != nil {
		practice.Spoke(from, "FHIR-011")
		return []rules.Finding{{Rule: s.engine.FHIR().Get("FHIR-011")}}
	}
	ctx, cancel := context.WithTimeout(from.Context(), 30*time.Second)
	defer cancel()
	for _, res := range s.engine.Check(ctx, b, time.Now()) {
		if !strings.HasPrefix(res.Base, "entry[0].") {
			continue
		}
		for _, f := range res.Findings {
			practice.Spoke(from, f.Code)
			if f.Answer == rules.Reject || f.Code == "FHIR-011" {
				broken = append(broken, f)
			}
		}
	}
	return broken
}

func (s *Server) drop(at string) outcome {
	if err := s.store.remove(at); err != nil {
		return outcome{status: http.StatusConflict, say: err.Error()}
	}
	return outcome{status: http.StatusNoContent}
}

func (s *Server) arrive(at string) {
	if s.current != "" && !slices.Contains(s.arrived, at) {
		s.arrived = append(s.arrived, at)
	}
}

func (s *Server) bundle(w http.ResponseWriter, from *http.Request, b m) {
	form, _ := b["type"].(string)
	if form != "transaction" {
		s.note("It sent a bundle that is not a transaction. The draft guide asks for transactions.")
	}
	entries := asList(b["entry"])
	if len(entries) == 0 {
		refuse(w, http.StatusBadRequest, "invalid", "The bundle is empty.")
		return
	}
	if len(entries) > most {
		refuse(w, http.StatusRequestEntityTooLarge, "too-long", fmt.Sprintf("A bundle may hold at most %d entries here.", most))
		return
	}
	links := map[string]string{}
	var out []any
	add := func(one outcome) {
		res := m{"status": strings.TrimSpace(fmt.Sprintf("%d %s", one.status, http.StatusText(one.status)))}
		if one.location != "" {
			res["location"], res["etag"] = one.location, s.store.etag(one.location)
		}
		if one.status >= 400 {
			res["outcome"] = one.why()
		}
		out = append(out, m{"response": res})
	}
	if form == "batch" { // each entry stands alone, and links between them do not count
		for _, x := range entries {
			if p, gone, bad := s.read1(asMap(x), nil); bad.status != 0 {
				add(bad)
			} else if gone != "" {
				add(s.drop(gone))
			} else {
				add(s.save(from, p, nil))
			}
		}
		answer(w, http.StatusOK, m{"resourceType": "Bundle", "type": "batch-response", "entry": out})
		return
	}
	// A transaction is kept whole or not at all.
	before, arrived := s.store.copy(), slices.Clone(s.arrived)
	undo := func(one outcome) {
		n := s.store.n
		*s.store, s.arrived = before, arrived
		s.store.n = n // numbers already given out are not used again
		answer(w, one.status, one.why())
	}
	var parts []part
	var gone []string
	for _, x := range entries {
		p, del, bad := s.read1(asMap(x), links)
		if bad.status != 0 {
			undo(bad)
			return
		}
		parts, gone = append(parts, p), append(gone, del)
	}
	// Patients go in before what points to them, whatever order they came in. Removals come first, as FHIR says.
	results := make([]outcome, len(parts))
	for _, turn := range []func(int) bool{
		func(i int) bool { return gone[i] != "" },
		func(i int) bool { return gone[i] == "" && parts[i].kind == "Patient" },
		func(i int) bool { return gone[i] == "" && parts[i].kind != "Patient" },
	} {
		for i, p := range parts {
			if !turn(i) {
				continue
			}
			if gone[i] != "" {
				results[i] = s.drop(gone[i])
			} else {
				results[i] = s.save(from, p, links)
			}
			if results[i].status >= 400 {
				undo(results[i])
				return
			}
		}
	}
	for _, one := range results {
		add(one)
	}
	answer(w, http.StatusOK, m{"resourceType": "Bundle", "type": "transaction-response", "entry": out})
}

// read1 reads one entry: a record to keep, or the address of one to remove. links learns where each will live.
func (s *Server) read1(e m, links map[string]string) (p part, gone string, bad outcome) {
	body, req := asMap(e["resource"]), asMap(e["request"])
	how, _ := req["method"].(string)
	at, _ := req["url"].(string)
	kind, id, _ := strings.Cut(at, "/")
	if how == "DELETE" {
		if !kindForm.MatchString(kind) || !idForm.MatchString(id) {
			return p, "", outcome{status: http.StatusBadRequest, say: "A DELETE entry needs an address such as Patient/12."}
		}
		return p, at, bad
	}
	p.body = body
	p.kind, _ = body["resourceType"].(string)
	if !kindForm.MatchString(p.kind) || (how != "" && how != "POST" && how != "PUT") {
		return p, "", outcome{status: http.StatusBadRequest, say: "Every entry must POST, PUT or DELETE one record."}
	}
	if how == "PUT" {
		if kind != p.kind || !idForm.MatchString(id) {
			return p, "", outcome{status: http.StatusBadRequest, say: "A PUT entry needs an address such as Patient/12."}
		}
		p.at = at
		p.match, _ = req["ifMatch"].(string)
		s.note("It uses PUT. The draft guide says the national server will not.")
	} else {
		p.unless, _ = req["ifNoneExist"].(string)
	}
	if links == nil {
		return p, "", bad
	}
	at = p.at
	if at == "" && p.unless != "" { // a record that may be here already must be found before links are set
		q, _ := url.ParseQuery(p.unless)
		if list, known := s.store.find(p.kind, q); known && len(list) == 1 {
			at = list[0]
		} else if known && len(list) == 0 && len(q) > 0 {
			p.unless = ""
		}
	}
	if at == "" && p.unless == "" {
		p.at = s.store.next(p.kind)
		at = p.at
	}
	if full, _ := e["fullUrl"].(string); full != "" {
		links[full] = at
	}
	if id, _ := body["id"].(string); id != "" {
		links[p.kind+"/"+id] = at
	}
	return p, "", bad
}

func (s *Server) search(w http.ResponseWriter, kind string, q url.Values) {
	list, known := s.store.find(kind, q)
	if !known { // a guess would be worse than nothing
		s.note("It searched in a way this practice server does not know, and got no results.")
		list = nil
	}
	b := m{"resourceType": "Bundle", "type": "searchset", "total": len(list)}
	var entries []any
	if q.Get("_summary") == "count" {
		list = nil
	}
	for _, at := range list {
		entries = append(entries, m{"fullUrl": s.store.base + at, "resource": s.store.records[at], "search": m{"mode": "match"}})
	}
	if entries != nil {
		b["entry"] = entries
	}
	answer(w, http.StatusOK, b)
}

func statement(strict bool) m {
	res := func(kind string, write bool, search ...string) m {
		acts := []m{{"code": "read"}, {"code": "search-type"}}
		if write {
			acts = append(acts, m{"code": "create"}, m{"code": "update"}, m{"code": "delete"})
		}
		var by []m
		for _, s := range append([]string{"_id", "identifier"}, search...) {
			by = append(by, m{"name": s, "type": map[string]string{"name": "string", "family": "string", "given": "string", "address-state": "string", "birthdate": "date", "patient": "reference", "organization": "reference"}[s]})
			if by[len(by)-1]["type"] == "" {
				by[len(by)-1]["type"] = "token"
			}
		}
		return m{"type": kind, "interaction": acts, "searchParam": by, "versioning": "versioned-update", "conditionalCreate": write, "updateCreate": write}
	}
	about := "Practice only. Invented patients. Nothing is kept when it stops."
	if strict {
		about += " Refuses records that break Harmattan's rules."
	}
	return m{"resourceType": "CapabilityStatement", "status": "active", "date": patients.AsOf.Format(time.DateOnly), "kind": "instance", "fhirVersion": "4.0.1", "format": []string{"json"},
		"software":       m{"name": "Harmattan practice server"},
		"implementation": m{"description": about},
		"rest": []m{{"mode": "server", "security": m{"description": "Off unless switched on for practice. See /.well-known/smart-configuration."},
			"resource":    []m{res("Patient", true, "name", "family", "given", "birthdate", "gender", "address-state"), res("Immunization", true, "patient", "status"), res("Organization", true, "name", "address-state"), res("Location", true, "name", "address-state", "organization", "status")},
			"interaction": []m{{"code": "transaction"}, {"code": "batch"}}}}}
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/fhir+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, status int, code, say string) {
	answer(w, status, m{"resourceType": "OperationOutcome", "issue": []m{{"severity": "error", "code": code, "details": m{"text": say}}}})
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
