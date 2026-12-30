package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/standard"
	"github.com/harmattan-fhir/harmattan/internal/usage"
)

var loaded = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

func ask(t *testing.T, method, path, host, kind, body string) *httptest.ResponseRecorder {
	t.Helper()
	p, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = host
	if kind != "" {
		r.Header.Set("Content-Type", kind)
	}
	w := httptest.NewRecorder()
	Handler(Config{Version: "test", Engine: p, Clock: time.Now, Counts: usage.At(filepath.Join(t.TempDir(), "x", "c.json"))}).ServeHTTP(w, r)
	return w
}

func TestOnlyThisComputer(t *testing.T) {
	for host, want := range map[string]int{"127.0.0.1:4880": 200, "localhost:4880": 200, "[::1]:4880": 200, "evil.example": 403, "localhost.evil.example:4880": 403} {
		if got := ask(t, "GET", "/", host, "", "").Code; got != want {
			t.Errorf("%s: %d, want %d", host, got, want)
		}
	}
}

func TestCheck(t *testing.T) {
	const j, bad = "application/json", `{"resourceType":"Patient","birthDate":"2031-01-01"}`
	for _, c := range []struct {
		name, method, path, kind, body string
		code                           int
		has                            string
	}{
		{"a bad record", "POST", "/api/check", j, bad, 200, "NG-DATE-001"},
		{"sent by another site's form", "POST", "/api/check", "text/plain", bad, 415, "application/json"},
		{"not JSON", "POST", "/api/check", j, "{", 400, "not valid JSON"},
		{"bad day", "POST", "/api/check?asOf=x", j, bad, 400, "year-month-day"},
		{"too big", "POST", "/api/check", j, strings.Repeat(" ", 21<<20), 413, "20 MB"},
		{"wrong method", "GET", "/api/check", "", "", 405, ""},
	} {
		w := ask(t, c.method, c.path, "localhost", c.kind, c.body)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.has) {
			t.Errorf("%s: %d %.200s", c.name, w.Code, w.Body)
		}
	}
	if h := ask(t, "GET", "/", "localhost", "", "").Header(); h.Get("Content-Security-Policy") != policy || h.Get("Access-Control-Allow-Origin") != "" || h.Get("Cache-Control") != "no-store" {
		t.Errorf("headers: %v", h)
	}
	if ask(t, "GET", "/api/situations", "localhost", "", "").Code != http.StatusOK {
		t.Error("no situations")
	}
}

func TestEverySituationOnThePage(t *testing.T) {
	var list []struct {
		Code, Expect, AsOf string
		Record             json.RawMessage
	}
	if err := json.Unmarshal(ask(t, "GET", "/api/situations", "localhost", "", "").Body.Bytes(), &list); err != nil || len(list) < 24 {
		t.Fatalf("%d situations, %v", len(list), err)
	}
	for _, s := range list {
		var r struct{ Causes []struct{ Answer string } }
		if err := json.Unmarshal(ask(t, "POST", "/api/check?asOf="+s.AsOf, "localhost", "application/json", string(s.Record)).Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		got := "accept"
		if len(r.Causes) > 0 {
			got = r.Causes[0].Answer
		}
		if got != s.Expect {
			t.Errorf("%s: %s, want %s", s.Code, got, s.Expect)
		}
	}
}

// A fault in our own code must not print a record on the terminal, or drop the line without an answer.
func TestAFaultSaysNothing(t *testing.T) {
	p, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	h := Handler(Config{Version: "test", Engine: p, Clock: func() time.Time { panic("ZZSECRET") }, Log: &log})
	r := httptest.NewRequest("POST", "http://localhost/api/check", strings.NewReader(`{"resourceType":"Patient"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || strings.Contains(w.Body.String()+log.String(), "ZZSECRET") || !strings.Contains(log.String(), "string") {
		t.Errorf("%d %s %s", w.Code, w.Body, log.String())
	}
}

// slow is a check that waits until it is told to go on.
type slow struct {
	engine.Standard
	in, hold chan struct{}
}

func (s *slow) Check(ctx context.Context, raw []byte) []standard.Issue {
	s.in <- struct{}{}
	<-s.hold
	return nil
}

// One person's large file must not use up a server that a team shares.
func TestThePageHasLimits(t *testing.T) {
	if w := ask(t, "POST", "/api/check", "localhost", "application/json", strings.Repeat("{}", mostRecords+1)); w.Code != 400 || !strings.Contains(w.Body.String(), "20,000") {
		t.Errorf("%d %.200s", w.Code, w.Body)
	}
	p, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	hold, in := make(chan struct{}), make(chan struct{}, atOnce)
	old := &slow{p.Standard, in, hold}
	h := Handler(Config{Version: "test", Engine: &engine.Engine{Pack: p.Pack, Standard: old}, Clock: time.Now})
	send := func(ctx context.Context) int {
		r := httptest.NewRequestWithContext(ctx, "POST", "http://localhost/api/check", strings.NewReader(`{"resourceType":"Patient"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	var wg sync.WaitGroup
	for range atOnce {
		wg.Go(func() {
			if c := send(t.Context()); c != 200 {
				t.Error(c)
			}
		})
		<-in
	}
	// Over a real connection, a big file must still be told why, not be cut off while it is being sent.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Host = "localhost"; h.ServeHTTP(w, r) }))
	defer srv.Close()
	line, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer line.Close()
	const big = 15 << 20
	fmt.Fprintf(line, "POST /api/check HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n", big)
	time.Sleep(patience + time.Second) // still sending when the answer comes
	if _, err := line.Write(bytes.Repeat([]byte(" "), big)); err != nil {
		t.Error("one too many was cut off:", err)
	}
	if res, err := http.ReadResponse(bufio.NewReader(line), nil); err != nil {
		t.Error("one too many got no answer:", err)
	} else if res.StatusCode != 503 || res.Header.Get("Retry-After") == "" {
		t.Errorf("one too many: %d", res.StatusCode)
	}
	close(hold)
	wg.Wait()
	if c := send(t.Context()); c != 200 {
		t.Errorf("afterwards: %d", c)
	}
}

func TestStartsAndRows(t *testing.T) {
	ask := func(path, kind, body string, out any) {
		t.Helper()
		e, err := loaded()
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "http://localhost:4880"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", kind)
		w := httptest.NewRecorder()
		Handler(Config{Version: "test", Engine: e, Clock: time.Now}).ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatal(w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	var f struct {
		Record string
		Rows   []string
	}
	ask("/api/read", "application/octet-stream", "Register\nSurname,Sex,Vaccine\nObi,F,BCG\nEze,M,\n", &f)
	if !slices.Equal(f.Rows, []string{"row 3", "row 4"}) {
		t.Error(f.Rows)
	}
	var c Checked
	ask("/api/check", "application/json", f.Record, &c)
	if len(c.Starts) != len(c.Results) || len(c.Starts) != 3 {
		t.Fatal(c.Starts)
	}
	text := strings.Split(f.Record, "\n")
	for i, n := range c.Starts {
		if !strings.HasSuffix(text[n-1], "{") || i > 0 && n <= c.Starts[i-1] {
			t.Errorf("result %d starts on line %d: %s", i, n, text[n-1])
		}
	}
}

// Software that sends to the demo's exchange is told no in FHIR, as its documentation says.
func TestTheExchangeRefusesOtherNamesInFHIR(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/exchange/fhir/metadata", nil)
	r.Host = "evil.example"
	Config{}.guard(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || w.Header().Get("Content-Type") != "application/fhir+json" || !strings.Contains(w.Body.String(), "OperationOutcome") {
		t.Error(w.Code, w.Header(), w.Body)
	}
}

// A finding on a line after a record held inside still belongs to the record around it.
func TestEachResultHasItsOwnLines(t *testing.T) {
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	body := "{\"resourceType\":\"Patient\",\n\"contained\":[\n{\"resourceType\":\"Patient\",\"id\":\"a\"}],\n\"birthDate\":\"soon\"}"
	r := httptest.NewRequest("POST", "http://localhost:4880/api/check", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	Handler(Config{Version: "test", Engine: e, Clock: time.Now}).ServeHTTP(w, r)
	var c Checked
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || len(c.Near) != 2 || len(c.Results) != 2 {
		t.Fatal(err, w.Body)
	}
	has := func(i int) bool {
		for _, at := range c.Near[i] {
			if slices.Contains(at, 4) {
				return true
			}
		}
		return false
	}
	if !has(0) || has(1) {
		t.Error(c.Near)
	}
}
