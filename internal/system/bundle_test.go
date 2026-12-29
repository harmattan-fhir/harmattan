package system

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
)

// bundler puts a bundle-only front on the fake server, as Nigeria's draft guide describes.
type bundler struct {
	*fake
	path     string // where it takes bundles
	silent   bool   // answers 200 with no places
	inside   bool   // reports a refusal inside a 200 answer
	noDelete bool
	queue    bool
	muddled  bool
	noMeta   bool
	bundles  int
	singles  int
}

func (b *bundler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/fhir"), "/")
	if path == "metadata" {
		if b.noMeta {
			w.WriteHeader(404)
			return
		}
		_, _ = io.WriteString(w, `{"resourceType":"CapabilityStatement","fhirVersion":"4.0.1","rest":[{"interaction":[{"code":"transaction"}],"resource":[{"type":"Patient","interaction":[{"code":"read"}]},{"type":"Immunization","interaction":[{"code":"read"}]}]}]}`)
		return
	}
	if r.Method == "GET" {
		b.fake.ServeHTTP(w, r)
		return
	}
	if r.Method != "POST" || path != b.path {
		b.singles++
		w.WriteHeader(404)
		return
	}
	b.bundles++
	if b.queue {
		w.WriteHeader(202)
		return
	}
	if b.muddled {
		_, _ = io.WriteString(w, `{"resourceType":"OperationOutcome","issue":[{"severity":"error","diagnostics":"no"}]}`)
		return
	}
	var in struct {
		Entry []struct {
			FullURL  string
			Resource map[string]any
			Request  struct{ Method, URL string }
		}
	}
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &in)
	var out []any
	places := map[string]string{}
	for _, e := range in.Entry {
		var body io.Reader = http.NoBody
		if e.Resource != nil {
			if p, _ := e.Resource["patient"].(map[string]any); p != nil {
				if at := places[p["reference"].(string)]; at != "" {
					p["reference"] = at
				}
			}
			one, _ := json.Marshal(e.Resource)
			body = strings.NewReader(string(one))
		}
		if e.Request.Method == "DELETE" && b.noDelete {
			w.WriteHeader(405)
			return
		}
		rec := httptest.NewRecorder()
		b.fake.ServeHTTP(rec, httptest.NewRequest(e.Request.Method, "/fhir/"+e.Request.URL, body))
		if rec.Code >= 400 && !b.inside {
			w.WriteHeader(rec.Code)
			return
		}
		loc := strings.TrimSuffix(strings.TrimPrefix(rec.Header().Get("Location"), "http://x/fhir/"), "/_history/1")
		places[e.FullURL] = loc
		out = append(out, map[string]any{"response": map[string]any{"status": strconv.Itoa(rec.Code) + " x", "location": loc}})
	}
	if b.silent {
		_, _ = io.WriteString(w, `{}`)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "type": "transaction-response", "entry": out})
}

func runBundles(t *testing.T, b *bundler, o Options) *Report {
	t.Helper()
	if b.fake == nil {
		b.fake = &fake{}
	}
	b.kept = map[string]map[string]any{}
	srv := httptest.NewServer(b)
	defer srv.Close()
	pack, _, err := engine.Rules()
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(context.Background(), "test", pack, srv.URL+"/fhir", o, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBundles(t *testing.T) {
	keep, refuse := expected()
	all := keep + refuse
	badID := func(_ []map[string]any, m map[string]any) int {
		raw, _ := json.Marshal(m)
		if strings.Contains(string(raw), `"0000123456"`) {
			return 422
		}
		return 0
	}

	// It says it takes only bundles, so nobody has to tell Harmattan.
	b := &bundler{fake: &fake{refuse: badID}}
	r := runBundles(t, b, Options{})
	want(t, r, nil, keep+1, refuse-1, 0)
	if r.How != "transaction bundles" || b.singles != 0 || len(b.kept) != 0 || len(r.Left) != 0 {
		t.Errorf("%s, %d single calls, %d kept, left %v", r.How, b.singles, len(b.kept), r.Left)
	}

	// A refusal inside a 200 answer is still a refusal.
	want(t, runBundles(t, &bundler{fake: &fake{refuse: badID}, inside: true}, Options{}), nil, keep+1, refuse-1, 0)

	// Another place for bundles, and no description of itself.
	want(t, runBundles(t, &bundler{path: "Bundle/$submit-ngimm-bundle", noMeta: true}, Options{Bundles: true, BundlePath: "Bundle/$submit-ngimm-bundle"}), nil, keep, refuse, 0)

	// It loses part of a record.
	r = runBundles(t, &bundler{fake: &fake{alter: func(m map[string]any) { delete(m, "address") }}}, Options{})
	want(t, r, nil, 0, 1, all-1)

	// Gives no places: nothing can be read back, so nothing passes, unless a person says to judge less.
	want(t, runBundles(t, &bundler{silent: true}, Options{}), nil, 0, 0, all)
	r = runBundles(t, &bundler{fake: &fake{refuse: badID}, silent: true}, Options{Bundles: true, Blind: true})
	want(t, r, nil, keep+1, refuse-1, 0)
	if !strings.Contains(strings.Join(r.Notes, " "), "not kept unchanged") || !strings.Contains(strings.Join(r.Notes, " "), "may still be there") {
		t.Error(r.Notes)
	}
	// Refusing everything still proves nothing.
	want(t, runBundles(t, &bundler{fake: &fake{refuse: func([]map[string]any, map[string]any) int { return 422 }}}, Options{Bundles: true, Blind: true}), nil, 0, 1, all-1)

	// A queue, or success and error together, is not an answer.
	for _, b := range []*bundler{{queue: true}, {muddled: true}} {
		want(t, runBundles(t, b, Options{}), nil, 0, 0, all)
		want(t, runBundles(t, b, Options{Bundles: true, Blind: true}), nil, 0, 0, all)
	}

	// It cannot delete, and answers 404 to a single delete: that must not look like success.
	b = &bundler{noDelete: true}
	if r = runBundles(t, b, Options{}); len(r.Left) != len(b.kept) || len(r.Left) == 0 {
		t.Errorf("%d named, %d there", len(r.Left), len(b.kept))
	}
}

func TestBundleOptions(t *testing.T) {
	pack, _, _ := engine.Rules()
	for _, o := range []Options{{Blind: true}, {BundlePath: "x"}, {Bundles: true, BundlePath: "../x"}, {Bundles: true, BundlePath: "a?b"}} {
		if _, err := Run(context.Background(), "t", pack, "http://127.0.0.1:1", o, time.Now()); err == nil || strings.Contains(err.Error(), "reach") {
			t.Errorf("took %+v: %v", o, err)
		}
	}
}
