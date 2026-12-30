package web

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/shared"
	"github.com/harmattan-fhir/harmattan/internal/usage"
)

func TestShared(t *testing.T) {
	d, err := shared.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	boss, _ := d.Add("amina", shared.Manager, time.Now())
	staff, _ := d.Add("musa", shared.Checker, time.Now())
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	c := Config{Version: "test", Engine: e, Clock: time.Now, Desk: d, Hosts: []string{"harmattan.example.org"}, Counts: usage.At(d.Path(shared.CountsFile))}
	h := Handler(c)
	call := func(method, path, name, pass, host, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if name != "" {
			r.SetBasicAuth(name, pass)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const at, rec = "harmattan.example.org", `{"resourceType":"Patient","name":[{"family":"ZZname"}],"birthDate":"1990-01-01"}`
	for _, x := range []struct {
		method, path, name, pass, host string
		want                           int
	}{
		{"GET", "/", "", "", at, 401}, {"GET", "/api/rules", "", "", at, 401}, {"POST", "/api/check", "", "", at, 401}, {"GET", "/", "musa", boss, at, 401}, {"GET", "/api/history", "", "", at, 401},
		{"GET", "/", "musa", staff, at, 200}, {"POST", "/api/check", "musa", staff, at, 200}, {"GET", "/", "musa", staff, "evil.example", 403},
		{"GET", "/api/history", "musa", staff, at, 403}, {"GET", "/api/counts", "musa", staff, at, 403}, {"DELETE", "/api/counts", "musa", staff, at, 403},
		{"GET", "/api/history", "amina", boss, at, 200}, {"GET", "/api/counts", "amina", boss, at, 200}, {"DELETE", "/api/counts", "amina", boss, at, 204},
	} {
		w := call(x.method, x.path, x.name, x.pass, x.host, rec)
		if w.Code != x.want || (x.want == 401) != (w.Header().Get("WWW-Authenticate") != "") {
			t.Errorf("%s %s as %q: %d, want %d", x.method, x.path, x.name, w.Code, x.want)
		}
	}
	for _, x := range []struct {
		body string
		want int
		says string
	}{{strings.Repeat(" ", 6<<20), 413, "over 5 MB"}, {strings.Repeat(`{"resourceType":"Patient"}`, 5001), 400, "over 5,000 records"}} {
		if w := call("POST", "/api/check", "musa", staff, at, x.body); w.Code != x.want || !strings.Contains(w.Body.String(), x.says) {
			t.Errorf("one person can use up the team's server: %d %.100s", w.Code, w.Body)
		}
	}
	w := call("GET", "/api/history", "amina", boss, at, "")
	// A manager sees who may sign in, and never a password hash.
	if s := w.Body.String(); !strings.Contains(s, `"you":{"name":"amina","role":"manager"}`) || !strings.Contains(s, `{"name":"musa","role":"checker","added":"`) || strings.Contains(s, "hash") {
		t.Error("the people are wrong:", s)
	}
	if h := call("GET", "/api/situations", "musa", staff, at, "").Header(); h.Get("X-Harmattan-Name") != "musa" || h.Get("X-Harmattan-Role") != shared.Checker {
		t.Error("the page cannot say who is signed in", h)
	}
	if w := call("GET", "/team.html", "amina", boss, at, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `aria-current="page">Team</a>`) {
		t.Error("no team page", w.Code)
	}
	if s := w.Body.String(); !strings.Contains(s, `"who":"musa"`) || !strings.Contains(s, "cleared the counts") || strings.Contains(s, "ZZ") {
		t.Error(s)
	}
	if err := d.Remove("musa", time.Now()); err != nil {
		t.Fatal(err)
	}
	if w := call("GET", "/", "musa", staff, at, ""); w.Code != 401 {
		t.Error("a removed user is still in", w.Code)
	}
	// With no way to write history, no answer is given.
	if err := os.Remove(d.Path("history.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(d.Path("history.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	if w := call("POST", "/api/check", "amina", boss, at, rec); w.Code != 500 || strings.Contains(w.Body.String(), "results") {
		t.Error("an untraced answer was given", w.Code)
	}
}
