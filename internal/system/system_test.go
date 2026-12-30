package system

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// fake is a small FHIR server whose faults we choose.
type fake struct {
	refuse  func(all []map[string]any, m map[string]any) int // 0 keeps it
	alter   func(m map[string]any)
	noPlace bool
	stuck   bool // refuses to delete
	auth    string
	kept    map[string]map[string]any
	order   []string
	n       int
	wrote   int
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	say := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	if f.auth != "" && r.Header.Get("Authorization") != f.auth {
		say(401, map[string]any{})
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/fhir/")
	switch {
	case path == "metadata":
		say(200, map[string]any{"resourceType": "CapabilityStatement", "fhirVersion": "4.0.1", "software": map[string]any{"name": "Fake", "version": "1"}})
	case r.Method == "POST":
		f.wrote++
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		var all []map[string]any
		for _, k := range f.order {
			if x := f.kept[k]; x != nil {
				all = append(all, x)
			}
		}
		if f.refuse != nil {
			if s := f.refuse(all, m); s != 0 {
				say(s, map[string]any{"resourceType": "OperationOutcome", "issue": []any{map[string]any{"severity": "error", "code": "duplicate", "diagnostics": "Amina Bello is already here", "details": map[string]any{"text": "Amina"}}}})
				return
			}
		}
		f.n++
		at := fmt.Sprintf("%s/%d", m["resourceType"], f.n)
		m["id"] = fmt.Sprint(f.n)
		if f.alter != nil {
			f.alter(m)
		}
		f.kept[at], f.order = m, append(f.order, at)
		if f.noPlace {
			w.WriteHeader(201)
			return
		}
		w.Header().Set("Location", "http://x/fhir/"+at+"/_history/1")
		w.WriteHeader(201)
	case r.Method == "GET":
		if m := f.kept[path]; m != nil {
			say(200, m)
			return
		}
		say(404, map[string]any{})
	case r.Method == "DELETE":
		if f.stuck {
			say(405, map[string]any{})
			return
		}
		delete(f.kept, path)
		w.WriteHeader(204)
	}
}

func run(t *testing.T, f *fake, auth string) (*Report, error) {
	t.Helper()
	f.kept = map[string]map[string]any{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	pack, _, err := engine.Rules()
	if err != nil {
		t.Fatal(err)
	}
	return Run(context.Background(), "test", pack, srv.URL+"/fhir/", Options{Auth: auth}, time.Now())
}

func want(t *testing.T, r *Report, err error, pass, fail, unable int) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if r.Totals != (Totals{pass, fail, unable}) {
		t.Errorf("got %+v, want %d %d %d", r.Totals, pass, fail, unable)
		for _, x := range r.Tests {
			t.Logf("%s %s: %s", x.Result, x.Code, x.What)
		}
	}
}

func expected() (keep, refuse int) {
	for _, s := range patients.Situations() {
		if !patients.Basic(s) {
			continue
		}
		switch s.Expect {
		case "reject":
			refuse++
		case "accept", "flag":
			keep++
		}
	}
	return
}

func TestSystems(t *testing.T) {
	keep, refuse := expected()
	all := keep + refuse

	// Follows the Nigerian rules: everything passes, and nothing is left behind.
	pack, _, err := engine.Rules()
	if err != nil {
		t.Fatal(err)
	}
	good := &fake{refuse: func(old []map[string]any, m map[string]any) int {
		var b intake.Batch
		parts := []any{map[string]any{"fullUrl": "http://x/new", "resource": m}}
		if link, _ := m["patient"].(map[string]any); link != nil {
			for _, x := range old {
				if link["reference"] == fmt.Sprintf("Patient/%v", x["id"]) {
					parts = append(parts, map[string]any{"fullUrl": "http://x/" + link["reference"].(string), "resource": x})
				}
			}
		}
		raw, _ := json.Marshal(map[string]any{"resourceType": "Bundle", "type": "collection", "entry": parts})
		if err := b.Add("x", raw); err != nil {
			return 400
		}
		if pack.Check(b.Records, patients.AsOf)[0].Answer == rules.Reject {
			return 422
		}
		return 0
	}}
	r, err := run(t, good, "")
	want(t, r, err, all, 0, 0)
	if len(good.kept) != 0 || len(r.Left) != 0 {
		t.Errorf("left behind: %v %v", good.kept, r.Left)
	}

	// Keeps anything it is given: every wrong record is let through.
	r, err = run(t, &fake{}, "")
	want(t, r, err, keep, refuse, 0)

	// Refuses everything: proves nothing, so no refusal may count as a pass.
	r, err = run(t, &fake{refuse: func([]map[string]any, map[string]any) int { return 422 }}, "")
	want(t, r, err, 0, 1, all-1)
	// Its own words may name a real patient or its insides, so only FHIR's fixed code for the reason is kept.
	var page, text bytes.Buffer
	raw, _ := json.Marshal(r)
	r.Text(&text, false)
	if err := r.HTML(&page, nil, nil); err != nil {
		t.Fatal(err)
	}
	if out := string(raw) + page.String() + text.String(); r.Tests[0].Said != "duplicate" || strings.Contains(out, "Amina") {
		t.Errorf("%q %v", r.Tests[0].Said, strings.Contains(out, "Amina"))
	}

	// Breaks on wrong records: a crash is not a refusal.
	n := 0
	r, err = run(t, &fake{refuse: func(_ []map[string]any, m map[string]any) int {
		if n++; n > 2 {
			return 500
		}
		return 0
	}}, "")
	want(t, r, err, 1, 0, all-1)

	// Turns a birth year into a full date, and drops names.
	r, err = run(t, &fake{alter: func(m map[string]any) {
		if m["birthDate"] == "1951" {
			m["birthDate"] = "1951-01-01"
		}
	}}, "")
	want(t, r, err, keep-1, refuse+1, 0)
	r, err = run(t, &fake{alter: func(m map[string]any) { delete(m, "address") }}, "")
	want(t, r, err, 0, 1, all-1)
	if !strings.Contains(r.Tests[0].What, "address was lost") {
		t.Error(r.Tests[0].What)
	}

	// Never says where it put things.
	r, err = run(t, &fake{noPlace: true}, "")
	want(t, r, err, 0, 0, all)
	if len(r.Notes) != 5 {
		t.Errorf("%q", r.Notes)
	}

	// Will not delete: every record is named, so a person can remove it.
	stuck := &fake{stuck: true}
	r, err = run(t, stuck, "")
	if err != nil || len(r.Left) != len(stuck.kept) || len(r.Left) == 0 {
		t.Errorf("%v %d %d", err, len(r.Left), len(stuck.kept))
	}
}

func TestSignIn(t *testing.T) {
	f := &fake{auth: "Bearer ZZSECRET"}
	if _, err := run(t, f, ""); err == nil || !strings.Contains(err.Error(), "HARMATTAN_AUTH") || f.wrote != 0 {
		t.Error(err, f.wrote)
	}
	r, err := run(t, &fake{auth: "Bearer ZZSECRET"}, "Bearer ZZSECRET")
	if err != nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	r.Text(&w, false)
	if err := errorsOf(r.JSON(&w), r.HTML(&w, nil, nil)); err != nil || strings.Contains(w.String(), "ZZSECRET") {
		t.Error("the sign-in key got into a report", err)
	}
}

func errorsOf(list ...error) error {
	for _, e := range list {
		if e != nil {
			return e
		}
	}
	return nil
}

func TestAddresses(t *testing.T) {
	for _, bad := range []string{"", "x", "ftp://a", "http://me:pw@localhost", "http://localhost?a=b", "http://localhost/#x"} {
		if _, err := newClient(context.Background(), bad, ""); err == nil {
			t.Errorf("took %q", bad)
		}
	}
	if _, err := newClient(context.Background(), "http://8.8.8.8/fhir", "Bearer x"); err == nil {
		t.Error("a key would cross the internet unprotected")
	}
	if _, err := newClient(context.Background(), "http://10.0.0.8/fhir", "Bearer x"); err != nil {
		t.Error(err)
	}
	// A redirect must not carry the key somewhere else.
	stolen := false
	thief := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { stolen = true }))
	defer thief.Close()
	srv := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	pack, _, _ := engine.Rules()
	if _, err := Run(context.Background(), "t", pack, srv.URL, Options{Auth: "Bearer x"}, time.Now()); err == nil || stolen {
		t.Error("followed a redirect")
	}
}

func TestStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &fake{kept: map[string]map[string]any{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.ServeHTTP(w, r)
		if f.wrote == 6 {
			cancel()
		}
	}))
	defer srv.Close()
	pack, _, _ := engine.Rules()
	r, err := Run(ctx, "t", pack, srv.URL+"/fhir", Options{}, time.Now())
	if err != nil || r.Totals.Unable == 0 || len(f.kept) > 1 {
		t.Errorf("%v %+v, %d records left", err, r.Totals, len(f.kept))
	}
}

func TestDifferences(t *testing.T) {
	for _, c := range []struct{ sent, got, want string }{
		{`{"a":[{"x":1},{"x":2}]}`, `{"a":[{"x":2},{"x":1.0,"y":3}],"b":1}`, ""},
		{`{"a":0.5}`, `{"a":0.50}`, ""}, {`{"a":0.5}`, `{"a":0.05}`, "a was changed"},
		{`{"a":"x"}`, `{}`, "a was lost"}, {`{"a":["x","y"]}`, `{"a":["x"]}`, "a[1] was lost"},
		{`{"p":{"reference":"Patient/1"}}`, `{"p":{"reference":"http://h/fhir/Patient/1/_history/2"}}`, ""},
		{`{"p":{"reference":"Patient/1"}}`, `{"p":{"reference":"Patient/11"}}`, "p.reference was changed"},
		{`{"a":{"b":1}}`, `{"a":3}`, "a was changed"}, {`{"id":"a","meta":{"x":1}}`, `{}`, ""},
		{`{"a":1}`, `{"a":1e999999999}`, "a was changed"},
	} {
		if d := strings.Join(differences(parse(c.sent), parse(c.got)), "; "); d != c.want {
			t.Errorf("%s then %s: %q, want %q", c.sent, c.got, d, c.want)
		}
	}
}

func parse(s string) map[string]any {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var m map[string]any
	_ = d.Decode(&m)
	return m
}

// In a pipeline the system has often only just started, so --wait gives it time. A wrong address or a refusal is told at once.
func TestWaitsForASystemThatIsStarting(t *testing.T) {
	e, err := engine.Load()
	if err != nil {
		t.Fatal(err)
	}
	pack := e.Pack
	// Each answer a starting system gives, in turn, and then the real ones.
	var early []func(http.ResponseWriter)
	soon := []func(http.ResponseWriter){
		func(http.ResponseWriter) { panic(http.ErrAbortHandler) }, // the line drops
		func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) },
		func(w http.ResponseWriter) { w.WriteHeader(http.StatusServiceUnavailable) },
	}
	var mu sync.Mutex
	f := &fake{kept: map[string]map[string]any{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if len(early) > 0 {
			next := early[0]
			early = early[1:]
			next(w)
			return
		}
		f.ServeHTTP(w, r)
	}))
	defer srv.Close()
	set := func(all ...func(http.ResponseWriter)) { mu.Lock(); early = all; mu.Unlock() }
	left := func() int { mu.Lock(); defer mu.Unlock(); return len(early) }
	for i := 1; i < len(soon); i++ {
		set(soon[i])
		if _, err := Run(context.Background(), "t", pack, srv.URL+"/fhir", Options{}, time.Now()); err == nil || !strings.Contains(err.Error(), "--wait") {
			t.Error("nothing says how to wait:", err)
		}
	}
	set(soon[1], soon[2], soon[1])
	if r, err := Run(context.Background(), "t", pack, srv.URL+"/fhir", Options{Wait: time.Minute}, time.Now()); err != nil || r.Totals.Pass == 0 || left() != 0 {
		t.Error("did not wait:", err, left())
	}
	set(soon[0], soon[0], soon[0], soon[0]) // a dropped line is asked for again by Go itself, so more than one
	if _, err := Run(context.Background(), "t", pack, srv.URL+"/fhir", Options{Wait: time.Minute}, time.Now()); err != nil || left() != 0 {
		t.Error("did not wait after a dropped line:", err, left())
	}
	set()
	// Some systems that take bundles never describe themselves, so for them "not found" is the answer.
	shy := httptest.NewServer(http.NotFoundHandler())
	defer shy.Close()
	start := time.Now()
	if _, err := Run(context.Background(), "t", pack, shy.URL, Options{Bundles: true, Wait: time.Minute}, time.Now()); err != nil || time.Since(start) > 20*time.Second {
		t.Error("waited for a description that never comes:", err, time.Since(start))
	}
	start = time.Now()
	if _, err := Run(context.Background(), "t", pack, "http://127.0.0.1:1/fhir", Options{Wait: 600 * time.Millisecond}, time.Now()); err == nil || !strings.Contains(err.Error(), "600ms") || time.Since(start) < 500*time.Millisecond {
		t.Error("the wait did not end as asked:", err)
	}
	no := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) }))
	defer no.Close()
	start = time.Now()
	if _, err := Run(context.Background(), "t", pack, no.URL, Options{Wait: time.Minute}, time.Now()); err == nil || time.Since(start) > 5*time.Second {
		t.Error("waited for a system that had already answered:", err)
	}
	done := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	defer hung.Close()
	defer close(done)
	start = time.Now()
	if _, err := Run(context.Background(), "t", pack, hung.URL, Options{Wait: 500 * time.Millisecond}, time.Now()); err == nil || time.Since(start) > 10*time.Second || !strings.Contains(err.Error(), "500ms") || strings.Contains(err.Error(), "30 seconds") {
		t.Error("a system that never answers held the test past its wait:", err, time.Since(start))
	}
}

func TestWaitsWithSignIn(t *testing.T) {
	e, err := engine.Load()
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{kept: map[string]map[string]any{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	was := lookup
	defer func() { lookup = was }()
	// The name of a system in the same pipeline appears only when its container starts.
	asked := 0
	lookup = func(context.Context, string) ([]net.IPAddr, error) {
		if asked++; asked < 3 {
			return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
		}
		return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}}, nil
	}
	address := "http://localhost" + port + "/fhir"
	if _, err := Run(context.Background(), "t", e.Pack, address, Options{Auth: "Bearer x"}, time.Now()); err == nil || !strings.Contains(err.Error(), "not found") || !strings.Contains(err.Error(), "--wait") || strings.Contains(err.Error(), "https") {
		t.Error("a name that is not there yet was called unsafe:", err)
	}
	asked = 0
	if r, err := Run(context.Background(), "t", e.Pack, address, Options{Auth: "Bearer x", Wait: time.Minute}, time.Now()); err != nil || r.Totals.Pass == 0 || asked < 3 {
		t.Error("did not wait for the name:", err, asked)
	}
	// A public address is refused at once, and nothing is sent to it.
	asked = 0
	lookup = func(context.Context, string) ([]net.IPAddr, error) {
		asked++
		return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}, {IP: net.IPv4(8, 8, 8, 8)}}, nil
	}
	if _, err := Run(context.Background(), "t", e.Pack, address, Options{Auth: "Bearer x", Wait: time.Minute}, time.Now()); err == nil || !strings.Contains(err.Error(), "use an https address") || asked != 1 {
		t.Error("sign-in details were let out:", err, asked)
	}
	// A name that looked near, and leads to a public address when the call is made, is refused before anything is sent.
	lookup = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}}, nil
	}
	began := time.Now()
	if _, err := Run(context.Background(), "t", e.Pack, "http://203.0.113.9/fhir", Options{Auth: "Bearer x", Wait: time.Minute}, time.Now()); err == nil || !strings.Contains(err.Error(), "use an https address") || time.Since(began) > 5*time.Second {
		t.Error("a name that moved was sent the sign-in:", err)
	}
	// So is a name that gains a public address beside a near one, and no proxy may look the name up instead.
	asked = 0
	lookup = func(context.Context, string) ([]net.IPAddr, error) {
		if asked++; asked == 1 {
			return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}}, nil
		}
		return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}, {IP: net.IPv4(203, 0, 113, 9)}}, nil
	}
	if _, err := Run(context.Background(), "t", e.Pack, address, Options{Auth: "Bearer x", Wait: time.Minute}, time.Now()); err == nil || !strings.Contains(err.Error(), "use an https address") || asked != 2 {
		t.Error("a name with a public address was used:", err, asked)
	}
	for auth, direct := range map[string]bool{"Bearer x": true, "": false} {
		asked = 0
		c, err := newClient(context.Background(), address, auth)
		if err != nil || (c.http.Transport.(*http.Transport).Proxy == nil) != direct || (c.weak.Transport.(*http.Transport).Proxy == nil) != direct {
			t.Error("the wrong requests go through a proxy:", auth != "", err)
		}
	}
	// The wait and a stop both end the search for a name.
	lookup = func(context.Context, string) ([]net.IPAddr, error) {
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	start := time.Now()
	if _, err := Run(context.Background(), "t", e.Pack, address, Options{Auth: "Bearer x", Wait: 400 * time.Millisecond}, time.Now()); err == nil || !strings.Contains(err.Error(), "waited 400ms") {
		t.Error("the wait did not end as asked:", err)
	}
	gone, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Run(gone, "t", e.Pack, address, Options{Auth: "Bearer x", Wait: time.Minute}, time.Now()); err == nil || time.Since(start) > 10*time.Second {
		t.Error("a stop did not end the wait:", err)
	}
	lookup = was
	// A refusal counts even when the rest of the answer breaks off.
	n := 0
	no := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n++
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("{"))
	}))
	defer no.Close()
	if _, err := Run(context.Background(), "t", e.Pack, no.URL, Options{Wait: 3 * time.Second}, time.Now()); err == nil || !strings.Contains(err.Error(), "HARMATTAN_AUTH") || n != 1 {
		t.Error("asked again after a refusal:", err, n)
	}
}
