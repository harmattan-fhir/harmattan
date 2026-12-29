package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
)

// careful is a small server that does everything the simulator asks, except the one fault we give it.
type careful struct {
	fault string
	mu    sync.Mutex
	kept  map[string]map[string]any
	vers  map[string]int
	order []string
	n     int
	sent  []string // every record that arrived, for comparing runs
	busy  int
}

func (f *careful) search(kind, number string) (out []string) {
	for _, at := range f.order {
		if r := f.kept[at]; r != nil && r["resourceType"] == kind && ownNumber(r) == number {
			out = append(out, at)
		}
	}
	return out
}

func (f *careful) save(rec map[string]any, unless string) (int, string) {
	kind, _ := rec["resourceType"].(string)
	if f.fault == "no-conditions" && unless != "" {
		return 412, ""
	}
	if f.fault == "copies" {
		unless = ""
	}
	if unless != "" {
		if got := f.search(kind, strings.TrimPrefix(unless, "identifier=")); len(got) > 0 {
			return 200, got[0]
		}
	}
	if kind == "Immunization" {
		who, _ := rec["patient"].(map[string]any)["reference"].(string)
		if f.kept[who] == nil && f.fault != "orphans" {
			return 422, ""
		}
		for _, at := range f.order {
			if r := f.kept[at]; r != nil && r["resourceType"] == kind && reflect.DeepEqual(r["patient"], rec["patient"]) {
				switch f.fault {
				case "merges":
					return 200, at
				case "refuses-second":
					return 409, ""
				}
			}
		}
		if f.fault == "redates" {
			rec["occurrenceDateTime"] = "2026-12-28"
		}
	}
	if kind == "Patient" && f.fault == "one-per-phone" {
		for _, at := range f.order {
			if r := f.kept[at]; r != nil && len(asList(r["identifier"])) > 1 && len(asList(rec["identifier"])) > 1 {
				return 200, at
			}
		}
	}
	f.n++
	at := fmt.Sprintf("%s/%d", kind, f.n)
	rec["id"] = fmt.Sprint(f.n)
	f.kept[at], f.vers[at], f.order = rec, 1, append(f.order, at)
	return 201, at
}

func (f *careful) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	say := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	raw, err := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/fhir"), "/")
	var rec map[string]any
	if err != nil {
		if f.fault == "keeps-halves" { // it makes a record out of the part that came
			_, num, _ := strings.Cut(string(raw), `"value":"`)
			num, _, _ = strings.Cut(num, `"`)
			f.n++
			at := fmt.Sprintf("Patient/%d", f.n)
			f.kept[at] = map[string]any{"resourceType": "Patient", "id": fmt.Sprint(f.n), "identifier": []any{map[string]any{"system": "https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs", "value": num}}}
			f.order = append(f.order, at)
		}
		return
	}
	_ = json.Unmarshal(raw, &rec)
	if r.Method == "POST" {
		f.sent = append(f.sent, string(raw))
	}
	place := func(status int, at string) {
		w.Header().Set("Location", at)
		w.WriteHeader(status)
	}
	switch {
	case path == "metadata":
		say(200, map[string]any{"resourceType": "CapabilityStatement", "fhirVersion": "4.0.1"})
	case r.Method == "POST" && f.fault == "busy" && f.busy < 2:
		f.busy++
		say(503, map[string]any{})
	case r.Method == "POST" && path == "":
		e := asList(rec["entry"])[0].(map[string]any)
		req := e["request"].(map[string]any)
		status, at := 204, ""
		switch req["method"] {
		case "POST":
			unless, _ := req["ifNoneExist"].(string)
			status, at = f.save(e["resource"].(map[string]any), unless)
		case "PUT":
			match, _ := req["ifMatch"].(string)
			at, _ = req["url"].(string)
			status = f.change(at, match, e["resource"].(map[string]any))
		default:
			for _, x := range asList(rec["entry"]) {
				delete(f.kept, x.(map[string]any)["request"].(map[string]any)["url"].(string))
			}
		}
		if status >= 400 {
			say(status, map[string]any{"resourceType": "OperationOutcome"})
			return
		}
		var out []any
		for range asList(rec["entry"]) {
			out = append(out, map[string]any{"response": map[string]any{"status": fmt.Sprint(status), "location": at}})
		}
		say(200, map[string]any{"resourceType": "Bundle", "type": "transaction-response", "entry": out})
	case r.Method == "POST":
		status, at := f.save(rec, r.Header.Get("If-None-Exist"))
		place(status, at)
	case r.Method == "PUT":
		w.WriteHeader(f.change(path, r.Header.Get("If-Match"), rec))
	case r.Method == "GET" && !strings.Contains(path, "/"):
		if f.fault == "no-search" {
			say(400, map[string]any{})
			return
		}
		number := r.URL.Query().Get("identifier")
		found := f.search(path, number)
		if f.fault == "ignores-search" {
			found = f.order
		}
		var out []any
		for _, at := range found {
			out = append(out, map[string]any{"resource": f.kept[at]})
		}
		say(200, map[string]any{"resourceType": "Bundle", "type": "searchset", "entry": out})
	case r.Method == "GET":
		if m := f.kept[path]; m != nil {
			if f.fault != "no-versions" {
				w.Header().Set("ETag", fmt.Sprintf(`W/"%d"`, f.vers[path]))
			}
			say(200, m)
			return
		}
		say(404, map[string]any{})
	case r.Method == "DELETE":
		delete(f.kept, path)
		w.WriteHeader(204)
	}
}

func (f *careful) change(at, match string, rec map[string]any) int {
	if f.fault == "no-put" {
		return 405
	}
	if match != "" && match != fmt.Sprintf(`W/"%d"`, f.vers[at]) && f.fault != "old-wins" {
		return 412
	}
	f.kept[at] = rec
	f.vers[at]++
	return 200
}

func play(t *testing.T, f *careful, seed uint32, o Options) *Report {
	t.Helper()
	f.kept, f.vers = map[string]map[string]any{}, map[string]int{}
	srv := httptest.NewServer(f)
	defer srv.Close()
	pack, _, err := engine.Rules()
	if err != nil {
		t.Fatal(err)
	}
	r, err := simulate(context.Background(), "test", pack, srv.URL+"/fhir", o, seed, time.Now(), func(_ context.Context, d time.Duration) { time.Sleep(d / 20) })
	if err != nil {
		t.Fatal(err)
	}
	if left := len(f.kept); left > 0 {
		t.Errorf("%s left %d records behind", f.fault, left)
	}
	return r
}

func TestCarefulSystemPasses(t *testing.T) {
	for _, o := range []Options{{}, {Bundles: true}} {
		for _, fault := range []string{"", "busy"} {
			t.Run(fmt.Sprintf("bundles %v %s", o.Bundles, fault), func(t *testing.T) {
				t.Parallel()
				want(t, play(t, &careful{fault: fault}, 7, o), nil, len(scenes()), 0, 0)
			})
		}
	}
}

// Each fault must be caught by the situations it hurts, and by no other.
func TestEveryFaultIsCaught(t *testing.T) {
	for fault, x := range map[string]struct{ fail, unable string }{
		"copies":         {fail: "power-cut sent-twice days-offline bad-line"},
		"no-conditions":  {fail: "power-cut sent-twice days-offline bad-line"},
		"keeps-halves":   {fail: "power-cut"},
		"orphans":        {fail: "wrong-order"},
		"merges":         {fail: "two-clinics"},
		"refuses-second": {fail: "two-clinics"},
		"one-per-phone":  {fail: "named-baby"},
		"old-wins":       {fail: "old-edit"},
		"no-versions":    {fail: "old-edit"},
		"no-put":         {unable: "old-edit"},
		"redates":        {fail: "days-offline power-cut sent-twice wrong-order two-clinics"},
		"no-search":      {unable: "all"},
		"ignores-search": {unable: "all"},
	} {
		t.Run(fault, func(t *testing.T) {
			t.Parallel()
			f := &careful{fault: fault}
			for _, got := range play(t, f, 7, Options{}).Tests {
				want := Pass
				if strings.Contains(" "+x.fail+" ", " "+got.Code+" ") {
					want = Fail
				} else if x.unable == "all" || x.unable == got.Code {
					want = Unable
				}
				if got.Result != want {
					t.Errorf("%s: got %s, want %s: %s", got.Code, got.Result, want, got.What)
				}
				if got.Result == Fail && (got.Fix == "" || got.Why == "") {
					t.Errorf("%s gives no reason or fix", got.Code)
				}
			}
		})
	}
}

// The same seed sends the same records. Only the three clinics that upload together may interleave.
func TestSeedRepeats(t *testing.T) {
	sent := func(seed uint32) map[string]int {
		f := &careful{}
		play(t, f, seed, Options{})
		out := map[string]int{}
		for _, s := range f.sent {
			var r map[string]any
			_ = json.Unmarshal([]byte(s), &r)
			delete(r, "patient") // its address depends on who arrived first
			b, _ := json.Marshal(r)
			out[string(b)]++
		}
		return out
	}
	if a, b := sent(9), sent(9); !reflect.DeepEqual(a, b) {
		t.Error("one seed sent two different sets of records")
	}
	if a, b := sent(9), sent(10); reflect.DeepEqual(a, b) {
		t.Error("two seeds sent the same records")
	}
}

func TestSimulateRefuses(t *testing.T) {
	pack, _, _ := engine.Rules()
	for _, o := range []Options{{Blind: true, Bundles: true}, {BundlePath: "Bundle"}, {Bundles: true, BundlePath: "a b"}} {
		if _, err := Simulate(context.Background(), "test", pack, "http://127.0.0.1:1/fhir", o, 1, time.Now()); err == nil {
			t.Errorf("%+v was allowed", o)
		}
	}
}

// The cut comes after the child's own number, whatever the seed and way of sending.
func TestNumberGoesBeforeTheCut(t *testing.T) {
	for seed := range uint32(200) {
		s := &clinic{runner: &runner{}, Rand: rand.New(rand.NewPCG(uint64(seed), 1)), seed: seed}
		c := s.child()
		for _, v := range []any{c, transaction([]map[string]any{c})} {
			raw, _ := json.Marshal(v)
			if at := strings.Index(string(raw), "H-"); at+16 > len(raw)*6/10 {
				t.Fatalf("the number ends at %d of %d bytes", at+16, len(raw))
			}
		}
	}
}

func TestPowerCutStopsPartWay(t *testing.T) {
	got := make(chan int, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err == nil {
			t.Error("the whole record arrived")
		}
		got <- len(b)
	}))
	defer srv.Close()
	c, err := newClient(context.Background(), srv.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.callWith(context.Background(), "POST", "Patient", map[string]any{"x": strings.Repeat("a", 992)}, extra{cut: 0.5}); !errors.Is(err, errCut) {
		t.Fatal(err)
	}
	if n := <-got; n != 500 {
		t.Errorf("%d of 1000 bytes arrived, want 500", n)
	}
}
