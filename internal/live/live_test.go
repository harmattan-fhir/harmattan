package live

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/standard"
)

const key = "ZZKEY-0123456789-0123456789-0123456789"

var load = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

type safe struct {
	sync.Mutex
	bytes.Buffer
}

func (s *safe) Write(p []byte) (int, error) { s.Lock(); defer s.Unlock(); return s.Buffer.Write(p) }

func service1(t *testing.T, e *engine.Engine, atOnce int) (http.Handler, *safe) {
	t.Helper()
	log := &safe{}
	h, err := Handler(Config{Version: "test", Engine: e, Key: key, AtOnce: atOnce, Log: slog.New(slog.NewJSONHandler(log, nil)), Clock: func() time.Time { return patients.AsOf }})
	if err != nil {
		t.Fatal(err)
	}
	return h, log
}

func post(h http.Handler, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/check", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	r.Header.Set("Content-Type", "application/fhir+json; charset=utf-8")
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestSituations(t *testing.T) {
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, log := service1(t, e, 4)
	rejects := 0
	for _, s := range patients.Situations() {
		raw, _ := json.Marshal(s.Document())
		w := post(h, string(raw), nil)
		want := 200
		if s.Expect == "reject" {
			rejects++
			want = 422
		}
		if w.Code != want || w.Header().Get(AnswerHeader) != s.Expect {
			t.Errorf("%s: %d %s", s.Code, w.Code, w.Header().Get(AnswerHeader))
		}
		var o struct {
			ResourceType string
			Issue        []any
		}
		if json.Unmarshal(w.Body.Bytes(), &o) != nil || o.ResourceType != "OperationOutcome" || len(o.Issue) == 0 {
			t.Errorf("%s: %s", s.Code, w.Body)
		}
		// An answer must itself be good FHIR, or the sender's own tools may refuse it.
		if w.Code == 422 {
			for _, is := range e.Standard.Check(context.Background(), w.Body.Bytes()) {
				if is.Code == "FHIR-012" {
					continue // our own list of rules is not one the standard knows
				}
				t.Errorf("%s: our own answer breaks FHIR: %s %s %s", s.Code, is.Code, is.Path, is.Detail)
			}
		}
	}
	r := httptest.NewRequest("GET", "/metrics", nil)
	r.SetBasicAuth("prometheus", key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	for _, want := range []string{`harmattan_records_total{answer="reject"} ` + strconv.Itoa(rejects), `harmattan_findings_total{rule="NG-NAME-001"} 1`, `harmattan_check_seconds_count ` + strconv.Itoa(len(patients.Situations()))} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("counts lack %s\n%s", want, w.Body)
		}
	}
	if n := strings.Count(log.String(), "\n"); n != len(patients.Situations()) {
		t.Errorf("%d log lines", n)
	}
}

// Nothing a record says may reach an answer, a log or a count.
func TestSaysNothing(t *testing.T) {
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, log := service1(t, e, 1)
	var seen strings.Builder
	for _, body := range []string{
		`{"resourceType":"Patient","id":"ZZ1","name":[{"family":"ZZ2"}],"birthDate":"ZZ3","gender":"ZZ4","ZZ5":1,"identifier":[{"system":"ZZ6","value":"ZZ7"}],"address":[{"state":"ZZ8","district":"ZZ9"}]}`,
		`{"resourceType":"Immunization","id":"ZZ1","status":"ZZ2","vaccineCode":{"text":"ZZ3"},"patient":{"reference":"Patient/ZZ4"},"occurrenceDateTime":"ZZ5"}`,
		`{"resourceType":"Bundle","type":"ZZ1","entry":[{"fullUrl":"ZZ2","resource":{"resourceType":"Patient","birthDate":"ZZ3"}}]}`,
		`{"resourceType":"Patient","name":[{"ZZ1":{"ZZ2":[{"ZZ3":1}]}}],"contact":[{"name":{"ZZ4":true}}],"extension":[{"url":"http://ZZ5","valueString":"ZZ6"}]}`,
		`{"resourceType":"Patient","ZZa":{"ZZb":{"id":"x"}},"contained":[{"resourceType":"Patient","ZZc":[1]}],"_ZZd":{"ZZe":1}}`,
		`{"resourceType":"ZZThing"}`, `{"resourceType":"Patient","name":"ZZ`, `[ "ZZ" ]`, `ZZ`,
	} {
		w := post(h, body, func(r *http.Request) { r.Header.Set("X-Request-ID", "ZZ-patient-name") })
		seen.WriteString(w.Body.String())
		for _, v := range w.Header() {
			seen.WriteString(strings.Join(v, " "))
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/metrics", nil)
	r.Header.Set("Authorization", "Bearer "+key)
	h.ServeHTTP(w, r)
	for where, s := range map[string]string{"an answer": seen.String(), "the log": log.String(), "the counts": w.Body.String()} {
		if i := strings.Index(s, "ZZ"); i >= 0 {
			t.Errorf("%s repeats the record: %s", where, s[max(0, i-80):min(len(s), i+40)])
		}
	}
}

func TestRefusals(t *testing.T) {
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, log := service1(t, e, 1)
	head := func(k, v string) func(*http.Request) { return func(r *http.Request) { r.Header.Set(k, v) } }
	for name, c := range map[string]struct {
		body string
		edit func(*http.Request)
		want int
	}{
		"no key":      {`{}`, func(r *http.Request) { r.Header.Del("Authorization") }, 401},
		"wrong key":   {`{}`, head("Authorization", "Bearer x"), 401},
		"empty key":   {`{}`, head("Authorization", "Bearer "), 401},
		"wrong type":  {`{}`, head("Content-Type", "text/plain"), 415},
		"not JSON":    {`{`, nil, 400},
		"too big":     {strings.Repeat(" ", 20<<20+1), nil, 413},
		"no resource": {`{}`, nil, 422},
	} {
		w := post(h, c.body, c.edit)
		if w.Code != c.want && !(name == "no resource" && w.Header().Get(AnswerHeader) == "not_checked") {
			t.Errorf("%s: %d, want %d %s", name, w.Code, c.want, w.Body)
		}
	}
	if strings.Contains(log.String(), "ZZKEY") {
		t.Error("the key is in the log")
	}
	if w := post(h, `{"resourceType":"Patient"}`, func(r *http.Request) { r.SetBasicAuth("openhim", key) }); w.Code == 401 {
		t.Error("refused OpenHIM's sign-in")
	}
	for given, kept := range map[string]bool{"5f2b6c0e8a1d4b3f9c7e6a51": true, "0b8f7c52-3d8e-4c39-9f57-1f1f2f8d6a10": true, "0803-592-7461-73920586143": false, "7392058614308035927461": false} {
		w := post(h, `{}`, head("X-Request-ID", given))
		if (w.Header().Get("X-Request-ID") == given) != kept {
			t.Errorf("a message number of the form %q: kept is %v, want %v", given, !kept, kept)
		}
	}
	for body, want := range map[string]int{strings.Repeat(" ", 6<<20): 413, strings.Repeat(`{"resourceType":"Patient"}`, 5001): 400} {
		if w := post(h, body, nil); w.Code != want {
			t.Errorf("one message can use up the server: %d, want %d", w.Code, want)
		}
	}
	for _, bad := range []string{"", "short", strings.Repeat("a b", 20)} {
		if _, err := Handler(Config{Engine: e, Key: bad}); err == nil {
			t.Errorf("took the key %q", bad)
		}
	}
}

type held struct{ in, out chan struct{} }

func (h held) Check(context.Context, []byte) []standard.Issue {
	h.in <- struct{}{}
	<-h.out
	return nil
}
func (held) Guided(string, string) bool { return false }
func (held) Kind(string) bool           { return true }

func TestBusy(t *testing.T) {
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	slow := *e
	gate := held{make(chan struct{}), make(chan struct{})}
	slow.Standard = gate
	h, _ := service1(t, &slow, 1)
	first := make(chan int)
	go func() { first <- post(h, `{"resourceType":"Patient","birthDate":"1990-01-01"}`, nil).Code }()
	<-gate.in
	if w := post(h, `{"resourceType":"Patient"}`, nil); w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Errorf("busy: %d", w.Code)
	}
	// A sender that is still sending must get the answer too, not a dropped line.
	srv := httptest.NewServer(h)
	defer srv.Close()
	line, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer line.Close()
	const big = intake.SharedFile - 1
	fmt.Fprintf(line, "POST /check HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n", key, big)
	time.Sleep(waitTime + time.Second)
	if _, err := line.Write(bytes.Repeat([]byte(" "), big)); err != nil {
		t.Error("cut off:", err)
	}
	if res, err := http.ReadResponse(bufio.NewReader(line), nil); err != nil || res.StatusCode != 503 {
		t.Error("busy, while still sending:", res, err)
	}
	close(gate.out)
	if c := <-first; c != 200 {
		t.Errorf("the first one got %d", c)
	}
}

func TestLogsNoPanicText(t *testing.T) {
	log := &safe{}
	s := &service{Config: Config{Log: slog.New(slog.NewJSONHandler(log, nil)), Clock: func() time.Time { panic("ZZPATIENT") }}, slots: make(chan struct{}, 1), count: newCounts("", "")}
	r := httptest.NewRequest("POST", "/check", strings.NewReader(`{"resourceType":"Patient"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.check(w, r)
	if body, _ := io.ReadAll(w.Body); w.Code != 500 || strings.Contains(string(body)+log.String(), "ZZPATIENT") || len(s.slots) != 0 {
		t.Errorf("%d %s %s", w.Code, body, log)
	}
}
