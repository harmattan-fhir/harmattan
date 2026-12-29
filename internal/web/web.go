// Package web serves the checker to this computer only.
package web

import (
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
	"github.com/harmattan-fhir/harmattan/internal/intake"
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
var files embed.FS

const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Config is what the page needs. Counts may be left empty, and then nothing is counted.
type Config struct {
	Version string
	Engine  *engine.Engine
	Clock   func() time.Time
	Counts  usage.Store
	Desk    *shared.Desk // set for a shared install: people sign in, and what they do is written down
	Docs    http.Handler // the documentation, at /docs/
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
	Invented bool             `json:"invented"`
	Lines    map[string][]int `json:"lines"`
}

// Paths lists every call, for the documentation test.
var Paths = []string{"GET /api/situations", "POST /api/check", "GET /api/rules", "GET /api/rules/{code}", "GET /api/rules/{code}/example", "POST /api/wrong-rule", "GET /api/patients", "GET /api/counts", "DELETE /api/counts", "GET /api/history", "GET /openapi.json", "GET /api.html"}

// Handler answers the page and its calls.
func Handler(c Config) http.Handler {
	c.slots = make(chan struct{}, atOnce)
	mux := http.NewServeMux()
	look.Mount(mux)
	for _, name := range []string{"app.js", "history.js"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", look.Kind(name))
			_, _ = w.Write(own(name))
		})
	}
	mux.HandleFunc("GET /{$}", show(look.Page{Title: "Check a record | Harmattan", Class: "app", Menu: Menu("check", ""), Body: template.HTML(own("index.html")), Scripts: []string{"app.js"}}))
	mux.HandleFunc("GET /history.html", show(look.Page{Title: "Who did what | Harmattan", Menu: Menu("history", ""), Body: template.HTML(own("history.html")), Scripts: []string{"history.js"}}))
	if c.Docs != nil {
		mux.Handle("GET /docs/", c.Docs)
	}
	for i, h := range []http.HandlerFunc{c.situations, c.check, c.rules, c.rule, c.example, c.wrong, c.patients, c.counts, c.clear, c.history, apidoc.JSON("practice"), apidoc.Page("practice", Menu("api", ""))} {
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
			fail(w, http.StatusInternalServerError, "Harmattan broke while answering. Nothing was checked.")
		}()
		next.ServeHTTP(w, r)
	})
}

// own is one of this package's files.
func own(name string) []byte {
	b, err := files.ReadFile("static/" + name)
	if err != nil {
		panic("missing built-in file " + name) // a build mistake, caught by the tests
	}
	return b
}

// Menu is the same on every page of the checker. root leads back to the top.
func Menu(here, root string) []look.Link {
	return []look.Link{
		{Text: "Check", Href: root + "./", Here: here == "check"}, {Text: "Documentation", Href: root + "docs/", Here: strings.HasPrefix(here, "docs")},
		{Text: "API", Href: root + "api.html", Here: here == "api"}, {Text: "History", Href: root + "history.html", Here: here == "history", ID: map[bool]string{true: "history"}[here != "history"]},
	}
}

func show(p look.Page) http.HandlerFunc {
	p.Home = p.Root + "./"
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
	send(w, http.StatusOK, out)
}

// read takes a JSON body. Another website cannot send this type without asking first, and we never say yes.
func read(w http.ResponseWriter, r *http.Request, most int64) ([]byte, bool) {
	if r.Header.Get("Content-Type") != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "Send it as application/json.")
		return nil, false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, most))
	if err == nil {
		return raw, true
	}
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("That is over %d %s. Split it into smaller files.", size(most), unit(most)))
	} else {
		fail(w, http.StatusBadRequest, "The record did not arrive in full. Try again.")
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
		fail(w, http.StatusBadRequest, "Write asOf as year-month-day.")
		return day, false
	}
	return day.Add(12 * time.Hour), true
}

func (c Config) check(w http.ResponseWriter, r *http.Request) {
	now, ok := c.day(w, r)
	if !ok {
		return
	}
	wait := time.NewTimer(patience)
	defer wait.Stop()
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-wait.C:
		_, _ = io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, intake.MaxFile)) // or a sender who is not done sees a dropped line, not this answer
		w.Header().Set("Retry-After", "5")
		fail(w, http.StatusServiceUnavailable, "Too many checks at once. Try again shortly.")
		return
	case <-r.Context().Done():
		return // the reader has gone
	}
	file, records := intake.MaxFile, mostRecords
	if c.Desk != nil {
		file, records = intake.SharedFile, intake.SharedMost
	}
	raw, ok := read(w, r, int64(file))
	if !ok {
		return
	}
	b := intake.Batch{Invented: true, Most: records}
	if err := b.Add("Your record", raw); err != nil {
		fail(w, http.StatusBadRequest, err.Error()+".")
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
			fail(w, http.StatusInternalServerError, "The history cannot be written, so no answer is given.")
			return
		}
	}
	c.Counts.Add("page", c.Version, c.Engine.Pack, results, time.Since(start), c.Clock())
	send(w, http.StatusOK, Checked{rep, b.Invented, lines(rep, b)})
}

// lines says where each rule's findings are in the text that was sent. It holds positions only.
func lines(r report.Report, b intake.Batch) map[string][]int {
	at := map[string][]int{}
	for _, p := range problems.Find(r, b, 1000).All {
		if p.Spot.Line > 0 && !slices.Contains(at[p.Code], p.Spot.Line) {
			at[p.Code] = append(at[p.Code], p.Spot.Line)
		}
	}
	for _, n := range at {
		slices.Sort(n)
	}
	return at
}

func (c Config) rules(w http.ResponseWriter, _ *http.Request) {
	send(w, http.StatusOK, rules.Save(c.Engine.Pack, c.Engine.FHIR()))
}

func (c Config) rule(w http.ResponseWriter, r *http.Request) {
	one, ok := c.Engine.Pack.Find(r.PathValue("code"))
	if !ok {
		one, ok = c.Engine.FHIR().Find(r.PathValue("code"))
	}
	if !ok {
		fail(w, http.StatusNotFound, "There is no rule with that code.")
		return
	}
	send(w, http.StatusOK, one)
}

func (c Config) example(w http.ResponseWriter, r *http.Request) {
	doc, err := feedback.Start(c.Engine, r.PathValue("code"))
	if err != nil {
		fail(w, http.StatusNotFound, "There is no rule with that code.")
		return
	}
	send(w, http.StatusOK, doc)
}

func (c Config) wrong(w http.ResponseWriter, r *http.Request) {
	now, ok := c.day(w, r)
	if !ok {
		return
	}
	raw, ok := read(w, r, 128<<10)
	if !ok {
		return
	}
	var in feedback.Input
	if json.Unmarshal(raw, &in) != nil {
		fail(w, http.StatusBadRequest, "That is not valid JSON.")
		return
	}
	out, err := feedback.Write(r.Context(), c.Version, c.Engine, in, now)
	if err != nil {
		say := err.Error()
		fail(w, http.StatusBadRequest, strings.ToUpper(say[:1])+say[1:]+".")
		return
	}
	send(w, http.StatusOK, out)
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
		fail(w, http.StatusBadRequest, "Ask for n from 1 to 1000, and a whole number as the seed.")
		return
	}
	raw, err := patients.Bundle(n, seed)
	if err != nil {
		fail(w, http.StatusInternalServerError, "The patients could not be made.")
		return
	}
	send(w, http.StatusOK, json.RawMessage(raw))
}

func (c Config) counts(w http.ResponseWriter, _ *http.Request) {
	got, err := c.Counts.Read()
	if err != nil {
		fail(w, http.StatusInternalServerError, "The usage counts cannot be read.")
		return
	}
	send(w, http.StatusOK, got)
}

func (c Config) clear(w http.ResponseWriter, r *http.Request) {
	if c.Desk != nil {
		if err := c.Desk.Did(who(r), "cleared the counts", c.Clock()); err != nil {
			fail(w, http.StatusInternalServerError, "The history cannot be written, so nothing was cleared.")
			return
		}
	}
	if c.Counts.Path() != "" {
		if err := c.Counts.Clear(); err != nil {
			fail(w, http.StatusInternalServerError, "The usage counts cannot be cleared.")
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
			fail(w, http.StatusForbidden, "Harmattan only answers on localhost.")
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
			fail(w, http.StatusUnauthorized, "Sign in with the name and password you were given.")
			return
		}
		if role != shared.Manager && (r.URL.Path == "/api/history" || r.URL.Path == "/api/counts") {
			fail(w, http.StatusForbidden, "Only a manager can see this.")
			return
		}
		w.Header().Set("X-Harmattan-Role", role) // the page shows managers a link to the history
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), person{}, name)))
	})
}

func (c Config) history(w http.ResponseWriter, _ *http.Request) {
	if c.Desk == nil {
		fail(w, http.StatusNotFound, "Only a shared install keeps history.")
		return
	}
	list, broken, err := c.Desk.History(500)
	if err != nil {
		fail(w, http.StatusInternalServerError, "The history cannot be read.")
		return
	}
	send(w, http.StatusOK, map[string]any{"events": list, "unreadable": broken})
}

// Secure sets the headers every page of ours carries.
func Secure(h http.Header) {
	h.Set("Content-Security-Policy", policy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the reader has gone; nobody is left to tell
}

func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"error": msg})
}
