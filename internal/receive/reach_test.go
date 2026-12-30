package receive

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Software on this machine and network may reach the practice server. A website the developer happens to open may not,
// under its own name or under one it has pointed at this machine.
func TestOnlyNearbySoftware(t *testing.T) {
	hit := false
	back := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hit = true; w.WriteHeader(200) }))
	defer back.Close()
	front, _ := url.Parse(back.URL)
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []Options{{Hosts: []string{"practice.example.org"}}, {Hosts: []string{"practice.example.org"}, Front: front}} {
		h := New("test", e, o, time.Now()).Handler()
		for _, c := range []struct {
			host, origin string
			ok           bool
		}{
			{"localhost:4895", "", true}, {"192.168.1.20:4895", "", true}, {"[fd00::1]:4895", "", true}, {"harmattan:4895", "", true}, {"host.docker.internal:4895", "", true}, {"my-mac.local:4895", "", true}, {"practice.example.org", "", true},
			{"localhost:4895", "http://localhost:3000", true}, {"localhost:4895", "http://192.168.1.9:8100", true}, {"localhost:4895", "capacitor://localhost", true}, {"localhost:4895", "https://practice.example.org", true}, {"localhost:4895", "http://app.test", true},
			{"evil.example", "", false}, {"localhost.evil.example:4895", "", false}, {"localhost:4895", "https://evil.example", false}, {"localhost:4895", "null", false}, {"localhost:4895", "http://localhost.evil.example", false}, {"localhost:4895", "http://8.8.8.8", false},
		} {
			for _, method := range []string{"GET", "POST", "OPTIONS"} {
				hit = false
				r := httptest.NewRequest(method, "http://x/fhir/Patient", strings.NewReader(`{"resourceType":"Patient"}`))
				r.Host = c.host
				r.Header.Set("Content-Type", "text/plain") // what a page can send without asking first
				if c.origin != "" {
					r.Header.Set("Origin", c.origin)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				allow := w.Header().Get("Access-Control-Allow-Origin")
				if c.ok && (w.Code == 403 || (o.Front == nil && c.origin != "" && allow != c.origin)) || !c.ok && (w.Code != 403 || allow != "" || hit) {
					t.Errorf("front %v, %s from %q to %s: %d, allows %q, passed on %v", o.Front != nil, method, c.origin, c.host, w.Code, allow, hit)
				}
			}
		}
	}
}

func TestStoreHoldsAFixedAmount(t *testing.T) {
	s := newStore()
	big := func() m { return m{"resourceType": "Patient", "x": strings.Repeat("a", 4<<20)} }
	var err error
	n := 0
	for ; n < 100 && err == nil; n++ {
		err = s.put(s.next("Patient"), big())
	}
	if err == nil || n < 10 || n*4 > 100 {
		t.Fatalf("%v after %d records of 4 MB", err, n)
	}
	c := s.copy()
	if err := s.remove("Patient/1"); err != nil {
		t.Fatal(err)
	}
	if err := s.put("Patient/1", big()); err != nil {
		t.Error("no room after one was removed")
	}
	if err := s.put("Patient/1", big()); err != nil {
		t.Error("a new version counts twice")
	}
	if !maps.Equal(c.held, s.held) {
		t.Error("the copy and the store count differently")
	}
	l := open(t)
	if code, _ := l.call("POST", "/fhir", `{"resourceType":"Bundle","type":"batch","entry":[`+strings.Repeat("{},", most)+`{}]}`); code != 413 {
		t.Errorf("a bundle with too many entries: %d", code)
	}
}
