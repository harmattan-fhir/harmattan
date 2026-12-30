// Package practice stands in front of a FHIR server and makes a difficult day on purpose:
// chosen faults, an optional sign-in, and a log of what software sent. It never logs what a record says.
package practice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
)

type m = map[string]any

// MaxBody is the most one request may hold.
const MaxBody = 5 << 20

// Fault is one thing that can go wrong.
type Fault struct {
	Code  string `json:"code"`
	Title string `json:"title"`
	Good  string `json:"good"` // what good software does
}

// Faults lists them in the order the page shows them.
var Faults = []Fault{
	{"down", "The exchange is down", "Keeps the record and tries again later."},
	{"busy", "The exchange is busy", "Waits as long as it is asked to, then sends again."},
	{"slow", "Every answer is 8 seconds late", "Waits, or repeats safely."},
	{"refuses", "The exchange refuses", "Shows staff the reason, and does not repeat for ever."},
	{"silent", "No answer ever comes", "Gives up after a while and keeps the record."},
	{"cut", "The line drops before anything is saved", "Sends again."},
	{"lost-answer", "The record is saved, but the answer is lost", "Sends again with If-None-Exist, so there is one copy."},
}

const (
	late  = 8 * time.Second
	never = 50 * time.Second // the server's own limit is a little longer
	most  = 200              // for each sender, so a busy clinic never pushes out what your own app sent
)

// From is the header the demo clinic uses to say who it is. Everything else is somebody's own app.
const From = "X-Harmattan-From"

func sender(r *http.Request) string {
	from := r.Header.Get(From)
	r.Header.Del(From) // it is ours, and goes no further
	if from == "clinic" {
		return from
	}
	return "app"
}

// Entry is one request, without anything a record or an address says.
type Entry struct {
	N       int      `json:"n"`
	At      string   `json:"at"`
	From    string   `json:"from"` // clinic or app
	Method  string   `json:"method"`
	Path    string   `json:"path"`
	Sent    string   `json:"sent"`
	Guarded bool     `json:"guarded"` // it carried If-None-Exist or If-Match
	Status  int      `json:"status"`  // 0 when no answer was given
	Size    int      `json:"size"`    // in bytes
	Millis  int64    `json:"millis"`
	Fault   string   `json:"fault"`
	Rules   []string `json:"rules"`
}

// Exchange holds the switches. The zero value is not ready; use New.
type Exchange struct {
	mu     sync.Mutex
	fault  string
	left   int // requests the fault still has to run; 0 means until switched off
	strict bool
	signIn bool
	log    []Entry
	n      int
	auth   desk
	now    func() time.Time
	sleep  func(context.Context, time.Duration)
	fresh  bool // strict, as it was at the start
}

// New prepares an exchange with no fault. strict is only remembered here; the server behind it obeys it.
func New(strict bool, now func() time.Time) *Exchange {
	x := &Exchange{strict: strict, fresh: strict, now: now, sleep: func(ctx context.Context, d time.Duration) {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}}
	x.auth.clear()
	return x
}

// Strict reports whether wrong records should be refused.
func (x *Exchange) Strict() bool { x.mu.Lock(); defer x.mu.Unlock(); return x.strict }

// Reset goes back to the start: no fault, no sign-in, no log.
func (x *Exchange) Reset() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.fault, x.left, x.strict, x.signIn, x.log, x.n = "", 0, x.fresh, false, nil, 0
	x.auth.clear()
}

// Change is what a person may switch. A part left out stays as it is.
type Change struct {
	Fault  *string         `json:"fault"`
	Times  int             `json:"times"`
	Strict *bool           `json:"strict"`
	SignIn *bool           `json:"signIn"`
	Key    json.RawMessage `json:"key"`
}

// Set applies a change, or nothing at all.
func (x *Exchange) Set(c Change) error {
	if c.Fault != nil && *c.Fault != "" && !slices.ContainsFunc(Faults, func(f Fault) bool { return f.Code == *c.Fault }) {
		return errors.New("There is no such fault.")
	}
	if c.Times < 0 || c.Times > 1000 {
		return errors.New("Use a number of requests from 0 to 1000. 0 means until switched off.")
	}
	var k *key
	if len(c.Key) > 0 && string(c.Key) != "null" {
		var err error
		if k, err = readKey(c.Key); err != nil {
			return err
		}
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if c.Fault != nil {
		x.fault, x.left = *c.Fault, c.Times
	}
	if c.Strict != nil {
		x.strict = *c.Strict
	}
	if c.SignIn != nil {
		x.signIn = *c.SignIn
	}
	if k != nil {
		x.auth.key = k
	}
	return nil
}

// State is what the control page shows.
func (x *Exchange) State() map[string]any {
	x.mu.Lock()
	defer x.mu.Unlock()
	log := slices.Clone(x.log)
	slices.Reverse(log)
	if log == nil {
		log = []Entry{}
	}
	return m{"faults": Faults, "fault": x.fault, "left": x.left, "strict": x.strict, "signIn": x.signIn, "hasKey": x.auth.key != nil, "log": log}
}

// take gives the fault for one request, and counts it.
func (x *Exchange) take() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	f := x.fault
	if x.left > 0 {
		if x.left--; x.left == 0 {
			x.fault = ""
		}
	}
	return f
}

type spoken struct{}

// Spoke records which rules had something to say about a request.
func Spoke(r *http.Request, codes ...string) {
	if e, _ := r.Context().Value(spoken{}).(*Entry); e != nil {
		for _, c := range codes {
			if !slices.Contains(e.Rules, c) {
				e.Rules = append(e.Rules, c)
			}
		}
	}
}

// Sender says who a request came from, once Wrap has seen it.
func Sender(r *http.Request) string {
	if e, _ := r.Context().Value(spoken{}).(*Entry); e != nil {
		return e.From
	}
	return "app"
}

// watch notes the status an answer carries.
type watch struct {
	http.ResponseWriter
	status int
}

func (w *watch) WriteHeader(s int) {
	if w.status == 0 {
		w.status = s
	}
	w.ResponseWriter.WriteHeader(s)
}

func (w *watch) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *watch) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Wrap puts the exchange in front of a FHIR server that lives at base, such as /fhir.
func (x *Exchange) Wrap(base string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions { // a browser asking permission, not the software itself
			r.Header.Del(From)
			next.ServeHTTP(w, r)
			return
		}
		start := x.now()
		e := &Entry{From: sender(r), At: start.UTC().Format(time.RFC3339), Method: verb(r.Method), Path: place(strings.TrimPrefix(r.URL.Path, base)), Guarded: r.Header.Get("If-None-Exist") != "" || r.Header.Get("If-Match") != "", Rules: []string{}}
		see := &watch{ResponseWriter: w}
		defer func() {
			e.Status, e.Millis = see.status, x.now().Sub(start).Milliseconds()
			x.add(*e)
		}()
		if r.Body != nil && r.Method != http.MethodGet {
			raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
			if err != nil {
				e.Sent = "something over 5 MB, or cut off"
				say(see, http.StatusRequestEntityTooLarge, "too-long", "That is over 5 MB, or it broke off.")
				return
			}
			e.Size = len(raw)
			if intake.Shape(raw) != nil {
				e.Sent = "something that is not a JSON record"
				say(see, http.StatusBadRequest, "structure", "That is not the shape of a health record.")
				return
			}
			e.describe(raw)
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		r = r.WithContext(context.WithValue(r.Context(), spoken{}, e))
		if e.Path == "sign-in details" {
			next.ServeHTTP(see, r)
			return
		}
		e.Fault = x.take()
		switch e.Fault {
		case "down":
			w.Header().Set("Retry-After", "30")
			say(see, http.StatusServiceUnavailable, "transient", "Practice fault: the exchange is down.")
			return
		case "busy":
			w.Header().Set("Retry-After", "2")
			say(see, http.StatusTooManyRequests, "throttled", "Practice fault: the exchange is busy. Wait 2 seconds.")
			return
		case "refuses":
			say(see, http.StatusUnprocessableEntity, "business-rule", "Practice fault: the exchange refuses this record.")
			return
		case "slow":
			x.sleep(r.Context(), late)
		case "silent":
			x.sleep(r.Context(), never)
			panic(http.ErrAbortHandler) // drop the line without an answer
		case "cut":
			panic(http.ErrAbortHandler)
		}
		if why := x.refuse(r); why != "" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="Harmattan practice"`)
			say(see, http.StatusUnauthorized, "login", why)
			return
		}
		if e.Fault == "lost-answer" {
			next.ServeHTTP(httptest.NewRecorder(), r) // the work is done; nobody hears about it
			panic(http.ErrAbortHandler)
		}
		next.ServeHTTP(see, r)
	})
}

func (x *Exchange) add(e Entry) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.n++
	e.N = x.n
	x.log = append(x.log, e)
	same := func(o Entry) bool { return o.From == e.From }
	n := 0
	for _, o := range x.log {
		if same(o) {
			n++
		}
	}
	if n > most {
		i := slices.IndexFunc(x.log, same)
		x.log = slices.Delete(x.log, i, i+1)
	}
}

func verb(s string) string {
	if slices.Contains([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD"}, s) {
		return s
	}
	return "OTHER"
}

var kinds = []string{"Patient", "Immunization", "Bundle", "Organization", "Location", "Practitioner", "PractitionerRole", "Encounter", "Observation", "RelatedPerson", "Provenance", "MeasureReport", "AllergyIntolerance", "Condition",
	"Medication", "MedicationRequest", "MedicationDispense", "MedicationStatement", "MedicationAdministration", "Claim", "ClaimResponse", "Coverage", "DiagnosticReport", "ServiceRequest", "Specimen", "Procedure", "Consent", "Appointment", "Device", "DocumentReference", "Composition", "Task", "CarePlan", "EpisodeOfCare", "QuestionnaireResponse"}

func kind(s string) string {
	if slices.Contains(kinds, s) {
		return s
	}
	return "another kind"
}

// place names a request's address without repeating any part a person could have written.
func place(path string) string {
	steps := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case steps[0] == "" || strings.HasPrefix(steps[0], "$"):
		return "/"
	case steps[0] == "metadata":
		return "metadata"
	case steps[0] == ".well-known":
		return "sign-in details"
	case len(steps) > 1 && !strings.HasPrefix(steps[1], "$"):
		return kind(steps[0]) + "/…"
	}
	return kind(steps[0])
}

// describe says what shape was sent, by kind and number only.
func (e *Entry) describe(raw []byte) {
	if len(raw) == 0 {
		return
	}
	var b m
	if json.Unmarshal(raw, &b) != nil || b == nil {
		e.Sent = "something that is not a JSON record"
		return
	}
	what, _ := b["resourceType"].(string)
	if what != "Bundle" {
		e.Sent = "1 " + kind(what)
		return
	}
	list, _ := b["entry"].([]any)
	count, order := map[string]int{}, []string{}
	guards, bare := 0, false
	for _, x := range list {
		one, _ := x.(m)
		rec, _ := one["resource"].(m)
		req, _ := one["request"].(m)
		if req["ifNoneExist"] != nil || req["ifMatch"] != nil {
			guards++
		} else if req["method"] == "POST" {
			bare = true // one unguarded record is enough to make a second copy
		}
		s, _ := rec["resourceType"].(string)
		if rec == nil && req["method"] == "DELETE" {
			s = "removal"
		} else {
			s = kind(s)
		}
		if count[s]++; count[s] == 1 {
			order = append(order, s)
		}
	}
	e.Guarded = e.Guarded || guards > 0 && !bare
	form := "bundle"
	if b["type"] == "transaction" || b["type"] == "batch" {
		form = b["type"].(string)
	}
	e.Sent = form + ": empty"
	for i, s := range order {
		if order[i] = fmt.Sprintf("%d %s", count[s], s); i == len(order)-1 {
			e.Sent = form + ": " + strings.Join(order, ", ")
		}
	}
}

func say(w http.ResponseWriter, status int, code, text string) {
	w.Header().Set("Content-Type", "application/fhir+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(m{"resourceType": "OperationOutcome", "issue": []m{{"severity": "error", "code": code, "details": m{"text": text}}}})
}
