// Package web serves the checker to this computer only.
package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/apidoc"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/feedback"
	"github.com/harmattan-fhir/harmattan/internal/files"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/issues"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/privacy"
	"github.com/harmattan-fhir/harmattan/internal/problems"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/shared"
	"github.com/harmattan-fhir/harmattan/internal/usage"
)

//go:embed static
var static embed.FS

const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Config is what the page needs. Counts may be left empty, and then nothing is counted.
type Config struct {
	Version string
	Engine  *engine.Engine
	Clock   func() time.Time
	Counts  usage.Store
	Desk    *shared.Desk // set for a shared install: people sign in, and what they do is written down
	Docs    http.Handler // the documentation, at /docs/
	Demo    http.Handler // the demo clinic and its exchange, at /clinic/ and /exchange/; never on a shared install
	Hosts   []string     // other names a shared install is opened under
	Log     io.Writer    // where a fault in our own code is noted; nil means nowhere
	slots   chan struct{}
}

// Limits on what a page that several people use will do at once.
const (
	mostRecords = 20_000
	atOnce      = 2
	patience    = 5 * time.Second
)

type situation struct {
	Code   string          `json:"code"`
	Title  string          `json:"title"`
	Area   string          `json:"area"`
	Expect string          `json:"expect"`
	AsOf   string          `json:"asOf"`
	Record json.RawMessage `json:"record"`
}

// Checked is a report, whether every record said it was invented, and the lines each rule points at.
type Checked struct {
	report.Report
	Invented bool               `json:"invented"`
	Lines    map[string][]int   `json:"lines"`
	Starts   []int              `json:"starts"` // the line each result's record starts on
	Near     []map[string][]int `json:"near"`   // the lines each rule points at, for each result
}

// Paths lists every call, for the documentation test.
var Paths = []string{"GET /api/situations", "POST /api/check", "POST /api/read", "GET /api/rules", "GET /api/rules/{code}", "GET /api/rules/{code}/example", "POST /api/wrong-rule", "GET /api/patients", "GET /api/counts", "DELETE /api/counts", "GET /api/history", "GET /openapi.json", "GET /api.html"}

// Handler answers the page and its calls.
func Handler(c Config) http.Handler {
	c.slots = make(chan struct{}, atOnce)
	mux := http.NewServeMux()
	look.Mount(mux)
	for _, name := range []string{"app.js", "team.js", "team.css"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", look.Kind(name))
			_, _ = w.Write(own(name))
		})
	}
	menu := Menu
	if c.Demo != nil {
		menu = DemoMenu
		mux.Handle("/clinic/", c.Demo)
		mux.Handle("/exchange/", c.Demo)
	}
	front := look.Page{Title: "Check a record | Harmattan", Class: "app", Menu: menu("check", ""), Body: template.HTML(own("index.html")), Scripts: []string{"app.js"}}
	if c.Docs != nil { // search and Ask AI read the documentation
		front.Version, front.Styles, front.Scripts = look.Short(c.Version), []string{"docs.css"}, append(front.Scripts, "docs.js")
	}
	mux.HandleFunc("GET /{$}", Show(front))
	team := front // the same bar, search and Ask AI
	team.Title, team.Menu, team.Body = "Team | Harmattan", menu("team", ""), template.HTML(own("team.html"))
	team.Styles, team.Scripts = append(slices.Clone(front.Styles), "team.css"), append([]string{"team.js"}, front.Scripts[1:]...)
	mux.HandleFunc("GET /team.html", Show(team))
	if c.Docs != nil {
		mux.Handle("GET /docs/", c.Docs)
	}
	for i, h := range []http.HandlerFunc{c.situations, c.check, c.read, c.rules, c.rule, c.example, c.wrong, c.patients, c.counts, c.clear, c.history, apidoc.JSON("practice"), apidoc.Page("practice", menu("api", ""))} {
		mux.HandleFunc(Paths[i], h)
	}
	page := c.guard(c.signIn(mux))
	return Calm(c.Log, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/health" { // hosting platforms ask by address and cannot sign in
			w.Header().Set("Harmattan-Health", "ok")
			_, _ = io.WriteString(w, "ok\n")
			return
		}
		page.ServeHTTP(w, r)
	}))
}

// Calm answers when our own code breaks. Go would print the fault with its text, which could hold part of
// a record, so only the kind of fault is noted.
func Calm(log io.Writer, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if p == http.ErrAbortHandler { // dropping the line on purpose
				panic(p)
			}
			if log != nil {
				fmt.Fprintf(log, "Harmattan broke while answering, and gave no answer (%T). Please report it, without the record.\n", p)
			}
			Fail(w, http.StatusInternalServerError, "Harmattan broke while answering, and nothing was checked. Try again. If it happens again, report it at "+issues.Bug(issues.Project))
		}()
		next.ServeHTTP(w, r)
	})
}

// own is one of this package's files.
func own(name string) []byte {
	b, err := static.ReadFile("static/" + name)
	if err != nil {
		panic("missing built-in file " + name) // a build mistake, caught by the tests
	}
	return b
}

// Menu is the same on every page of the checker. root leads back to the top.
func Menu(here, root string) []look.Link {
	return []look.Link{
		{Text: "Check", Href: root + "./", Here: here == "check"}, {Text: "Documentation", Href: root + "docs/", Here: strings.HasPrefix(here, "docs")},
		{Text: "API", Href: root + "api.html", Here: here == "api"}, {Text: "Team", Href: root + "team.html", Here: here == "team", ID: map[bool]string{true: "team"}[here != "team"]},
	}
}

// DemoMenu also leads to the demo clinic and its exchange.
func DemoMenu(here, root string) []look.Link {
	return slices.Insert(Menu(here, root), 1, look.Link{Text: "Demo clinic", Href: root + "clinic/", Here: here == "clinic"}, look.Link{Text: "Exchange", Href: root + "exchange/", Here: here == "exchange"})
}

// Show answers with a page.
func Show(p look.Page) http.HandlerFunc {
	if p.Home == "" {
		p.Home = p.Root + "./"
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = p.Write(w)
	}
}

func (c Config) situations(w http.ResponseWriter, _ *http.Request) {
	var out []situation
	for _, s := range patients.Situations() {
		out = append(out, situation{s.Code, s.Title, s.Area(), s.Expect, patients.AsOf.Format(time.DateOnly), s.Text()})
	}
	Send(w, http.StatusOK, out)
}

// Read takes a JSON body. Another website cannot send this type without asking first, and we never say yes.
func Read(w http.ResponseWriter, r *http.Request, most int64) ([]byte, bool) {
	return body(w, r, "application/json", most)
}

func body(w http.ResponseWriter, r *http.Request, kind string, most int64) ([]byte, bool) {
	if r.Header.Get("Content-Type") != kind {
		Fail(w, http.StatusUnsupportedMediaType, "Send it as "+kind+".")
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, most))
	if err == nil {
		return raw, true
	}
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		Fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("That is over %d %s. Split it into smaller files.", size(most), unit(most)))
	} else {
		Fail(w, http.StatusBadRequest, "The record did not arrive in full. Try again.")
	}
	return nil, false
}

func size(n int64) int64 {
	if n >= 1<<20 {
		return n >> 20
	}
	return n >> 10
}

func unit(n int64) string {
	if n >= 1<<20 {
		return "MB"
	}
	return "KB"
}

// day reads asOf, or gives today.
func (c Config) day(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	s := r.URL.Query().Get("asOf")
	if s == "" {
		return c.Clock(), true
	}
	day, err := time.Parse(time.DateOnly, s)
	if err != nil {
		Fail(w, http.StatusBadRequest, "Write asOf as year-month-day.")
		return day, false
	}
	return day.Add(12 * time.Hour), true
}

// turn waits for a place among the few checks that run at once. done gives it back.
func (c Config) turn(w http.ResponseWriter, r *http.Request) bool {
	wait := time.NewTimer(patience)
	defer wait.Stop()
	select {
	case c.slots <- struct{}{}:
		return true
	case <-wait.C:
		_, _ = io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, intake.MaxFile)) // or a sender who is not done sees a dropped line, not this answer
		w.Header().Set("Retry-After", "5")
		Fail(w, http.StatusServiceUnavailable, "Too many checks at once. Wait a few seconds, then try again.")
	case <-r.Context().Done(): // the reader has gone
	}
	return false
}

func (c Config) done() { <-c.slots }

// read turns a FHIR XML file, or a register in CSV or Excel, into FHIR JSON for the page to show and check.
func (c Config) read(w http.ResponseWriter, r *http.Request) {
	if !c.turn(w, r) {
		return
	}
	defer c.done()
	file := intake.MaxFile
	if c.Desk != nil {
		file = intake.SharedFile
	}
	raw, ok := body(w, r, "application/octet-stream", int64(file))
	if !ok {
		return
	}
	f, err := files.Read("", raw)
	if err != nil {
		Fail(w, http.StatusBadRequest, "This file is "+err.Error()+".")
		return
	}
	out := struct {
		Record string   `json:"record"`
		Note   string   `json:"note"`
		Rows   []string `json:"rows"` // where each record came from, such as "row 3"
	}{string(raw), f.Note, []string{}}
	if !f.JSON {
		all := make([][]byte, len(f.Docs))
		for i, d := range f.Docs {
			all[i] = d.Raw
			if d.Label != "" {
				out.Rows = append(out.Rows, d.Label)
			}
		}
		out.Record = string(bytes.Join(all, []byte("\n")))
		if len(out.Record) > file { // FHIR takes more room than a register, and the check that comes next has the same limit
			Fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("This file makes over %d MB of FHIR records, more than this page can check. Split it into smaller files, or run harmattan check on it.", size(int64(file))))
			return
		}
	}
	Send(w, http.StatusOK, out)
}

func (c Config) check(w http.ResponseWriter, r *http.Request) {
	now, ok := c.day(w, r)
	if !ok {
		return
	}
	if !c.turn(w, r) {
		return
	}
	defer c.done()
	file, records := intake.MaxFile, mostRecords
	if c.Desk != nil {
		file, records = intake.SharedFile, intake.SharedMost
	}
	raw, ok := Read(w, r, int64(file))
	if !ok {
		return
	}
	b := intake.Batch{Invented: true, Most: records}
	if err := b.Add("Your record", raw); err != nil {
		Fail(w, http.StatusBadRequest, err.Error()+".")
		return
	}
	start := time.Now()
	results := c.Engine.Check(r.Context(), b, now)
	if r.Context().Err() != nil {
		return // the reader has gone, and a part-finished check is not an answer
	}
	rep := report.New(c.Version, c.Engine.Pack, now.Format(time.DateOnly), results)
	rep.Warning = privacy.Check(b.Records).Warning()
	if c.Desk != nil { // an answer nobody can trace is not given
		if err := c.Desk.Checked(who(r), c.Engine.Pack.ID(), results, c.Clock()); err != nil {
			Fail(w, http.StatusInternalServerError, "The history cannot be written, so no answer is given. Ask the person who runs Harmattan to check its data folder.")
			return
		}
	}
	c.Counts.Add("page", c.Version, c.Engine.Pack, results, time.Since(start), c.Clock())
	all, near := lines(rep, b)
	Send(w, http.StatusOK, Checked{rep, b.Invented, all, starts(results, b), near})
}

// starts says where each record begins in the text that was sent. Each document is read once.
func starts(results []rules.Result, b intake.Batch) []int {
	at, byDoc := make([]int, len(results)), map[int][]int{}
	for i, r := range results {
		byDoc[r.Doc] = append(byDoc[r.Doc], i)
	}
	for doc, list := range byDoc {
		paths := make([]string, len(list))
		for j, i := range list {
			paths[j] = results[i].Base
		}
		for j, spot := range b.Docs[doc].Locate(paths) {
			at[list[j]] = spot.Line
		}
	}
	return at
}

// lines says where each rule's findings are in the text that was sent, for all results and for each. It holds positions only.
func lines(r report.Report, b intake.Batch) (all map[string][]int, near []map[string][]int) {
	all, near = map[string][]int{}, make([]map[string][]int, len(r.Results))
	for i := range near {
		near[i] = map[string][]int{}
	}
	for _, p := range problems.Find(r, b, 1000).All {
		for _, at := range []map[string][]int{all, near[p.Of]} {
			if p.Spot.Line > 0 && !slices.Contains(at[p.Code], p.Spot.Line) {
				at[p.Code] = append(at[p.Code], p.Spot.Line)
				slices.Sort(at[p.Code])
			}
		}
	}
	return all, near
}

func (c Config) rules(w http.ResponseWriter, _ *http.Request) {
	Send(w, http.StatusOK, rules.Save(c.Engine.Pack, c.Engine.FHIR()))
}

func (c Config) rule(w http.ResponseWriter, r *http.Request) {
	one, ok := c.Engine.Pack.Find(r.PathValue("code"))
	if !ok {
		one, ok = c.Engine.FHIR().Find(r.PathValue("code"))
	}
	if !ok {
		Fail(w, http.StatusNotFound, "There is no rule with that code. See every code under Documentation, Every rule.")
		return
	}
	Send(w, http.StatusOK, one)
}

func (c Config) example(w http.ResponseWriter, r *http.Request) {
	doc, err := feedback.Start(c.Engine, r.PathValue("code"))
	if err != nil {
		Fail(w, http.StatusNotFound, "There is no rule with that code. See every code under Documentation, Every rule.")
		return
	}
	Send(w, http.StatusOK, doc)
}

func (c Config) wrong(w http.ResponseWriter, r *http.Request) {
	now, ok := c.day(w, r)
	if !ok {
		return
	}
	raw, ok := Read(w, r, 128<<10)
	if !ok {
		return
	}
	var in feedback.Input
	if json.Unmarshal(raw, &in) != nil {
		Fail(w, http.StatusBadRequest, "That is not valid JSON. Look for a missing comma, quote mark or bracket.")
		return
	}
	out, err := feedback.Write(r.Context(), c.Version, c.Engine, in, now)
	if err != nil {
		say := err.Error()
		Fail(w, http.StatusBadRequest, strings.ToUpper(say[:1])+say[1:]+".")
		return
	}
	Send(w, http.StatusOK, out)
}

func (c Config) patients(w http.ResponseWriter, r *http.Request) {
	n, seed := 10, uint64(1)
	var err, bad error
	if s := r.URL.Query().Get("n"); s != "" {
		n, err = strconv.Atoi(s)
	}
	if s := r.URL.Query().Get("seed"); s != "" {
		seed, bad = strconv.ParseUint(s, 10, 64)
	}
	if err != nil || bad != nil || n < 1 || n > 1000 {
		Fail(w, http.StatusBadRequest, "Ask for n from 1 to 1000, and a whole number as the seed.")
		return
	}
	raw, err := patients.Bundle(n, seed)
	if err != nil {
		Fail(w, http.StatusInternalServerError, "The patients could not be made. Try another seed.")
		return
	}
	Send(w, http.StatusOK, json.RawMessage(raw))
}

func (c Config) counts(w http.ResponseWriter, _ *http.Request) {
	got, err := c.Counts.Read()
	if err != nil {
		Fail(w, http.StatusInternalServerError, "The usage counts cannot be read. Run harmattan doctor to see why.")
		return
	}
	Send(w, http.StatusOK, got)
}

func (c Config) clear(w http.ResponseWriter, r *http.Request) {
	if c.Desk != nil {
		if err := c.Desk.Did(who(r), "cleared the counts", c.Clock()); err != nil {
			Fail(w, http.StatusInternalServerError, "The history cannot be written, so nothing was cleared. Ask the person who runs Harmattan to check its data folder.")
			return
		}
	}
	if c.Counts.Path() != "" {
		if err := c.Counts.Clear(); err != nil {
			Fail(w, http.StatusInternalServerError, "The usage counts cannot be cleared. Run harmattan doctor to see why.")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// guard refuses requests that came under a name nobody gave us.
func (c Config) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		if host != "127.0.0.1" && host != "localhost" && host != "::1" && !slices.Contains(c.Hosts, host) {
			const why = "Harmattan only answers on localhost."
			if strings.HasPrefix(r.URL.Path, "/exchange/fhir") { // software there expects a FHIR answer
				w.Header().Set("Content-Type", "application/fhir+json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"resourceType": "OperationOutcome", "issue": []any{map[string]any{"severity": "error", "code": "forbidden", "details": map[string]any{"text": why}}}})
				return
			}
			Fail(w, http.StatusForbidden, why)
			return
		}
		Secure(w.Header())
		next.ServeHTTP(w, r)
	})
}

type person struct{}

// who names the person behind a request, or "" when nobody signs in.
func who(r *http.Request) string { s, _ := r.Context().Value(person{}).(string); return s }

// signIn asks for a name and password on a shared install, and keeps history and counts for managers.
func (c Config) signIn(next http.Handler) http.Handler {
	if c.Desk == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, pass, _ := r.BasicAuth()
		role := c.Desk.Who(name, pass)
		if role == "" {
			w.Header().Set("WWW-Authenticate", `Basic realm="Harmattan", charset="UTF-8"`)
			Fail(w, http.StatusUnauthorized, "Sign in with the name and password you were given.")
			return
		}
		if role != shared.Manager && (r.URL.Path == "/api/history" || r.URL.Path == "/api/counts") {
			Fail(w, http.StatusForbidden, "Only a manager can see this. Ask the person who runs Harmattan to change your role.")
			return
		}
		w.Header().Set("X-Harmattan-Name", name) // the page says who is signed in, and shows managers the way to their team
		w.Header().Set("X-Harmattan-Role", role)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), person{}, name)))
	})
}

// member is a person as the page shows them. Their password hash stays in the folder.
type member struct {
	Name  string `json:"name"`
	Role  string `json:"role"`
	Added string `json:"added,omitempty"`
}

func (c Config) history(w http.ResponseWriter, r *http.Request) {
	if c.Desk == nil {
		Fail(w, http.StatusNotFound, "Only a shared install keeps history. Start one with harmattan serve --shared and a folder.")
		return
	}
	list, broken, err := c.Desk.History(500)
	if err != nil {
		Fail(w, http.StatusInternalServerError, "The history cannot be read. Ask the person who runs Harmattan to check its data folder.")
		return
	}
	users, err := c.Desk.Users()
	if err != nil {
		Fail(w, http.StatusInternalServerError, "The list of users cannot be read. Ask the person who runs Harmattan to check its data folder.")
		return
	}
	people := []member{}
	for _, u := range users {
		people = append(people, member{u.Name, u.Role, u.Added})
	}
	Send(w, http.StatusOK, map[string]any{"you": member{Name: who(r), Role: shared.Manager}, "people": people, "events": list, "unreadable": broken}) // only a manager gets this far
}

// Secure sets the headers every page of ours carries.
func Secure(h http.Header) {
	h.Set("Content-Security-Policy", policy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
}

// Send answers with JSON.
func Send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the reader has gone; nobody is left to tell
}

// Fail answers with what went wrong, in words of ours.
func Fail(w http.ResponseWriter, status int, msg string) {
	Send(w, status, map[string]string{"error": msg})
}
