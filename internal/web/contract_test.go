package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/apidoc/apitest"
	"github.com/harmattan-fhir/harmattan/internal/shared"
	"github.com/harmattan-fhir/harmattan/internal/usage"
)

// The contract in api/practice.json and the service must say the same thing.
func TestContract(t *testing.T) {
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	c := apitest.Open(t, "practice")
	paths := slices.Sorted(slices.Values(Paths))
	if !slices.Equal(paths, c.Routes()) {
		t.Fatalf("the service answers %v, the contract lists %v", paths, c.Routes())
	}
	file := filepath.Join(t.TempDir(), "c.json")
	h := Handler(Config{Version: "test", Engine: e, Clock: time.Now, Counts: usage.At(file)})
	saw := func(route, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		method, _, _ := strings.Cut(route, " ")
		r := httptest.NewRequest(method, "http://localhost:4880"+path, strings.NewReader(body))
		if method == "POST" && want != http.StatusUnsupportedMediaType {
			r.Header.Set("Content-Type", map[bool]string{true: "application/octet-stream", false: "application/json"}[path == "/api/read"])
		}
		if want == http.StatusForbidden {
			r.Host = "evil.example"
		}
		w := apitest.Ask(h, r)
		if w.Code != want {
			t.Errorf("%s: %d, want %d: %.200s", path, w.Code, want, w.Body)
		}
		c.Saw(route, w)
		return w
	}
	var list []struct {
		AsOf   string
		Record json.RawMessage
	}
	if err := json.Unmarshal(saw("GET /api/situations", "/api/situations", "", 200).Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		saw("POST /api/check", "/api/check?asOf="+s.AsOf, string(s.Record), 200)
	}
	real := `{"resourceType":"Patient","name":[{"family":"A","given":["B"]}],"birthDate":"1988-05-02","telecom":[{"value":"08035927461"}]}`
	if w := saw("POST /api/check", "/api/check", real, 200); !strings.Contains(w.Body.String(), `"warning":"This may be real`) {
		t.Error("no warning about a real-looking record")
	}
	saw("POST /api/check", "/api/check", "{", 400)
	saw("POST /api/check", "/api/check", "{}", 415)
	saw("POST /api/check", "/api/check", strings.Repeat(" ", 21<<20), 413)
	saw("POST /api/read", "/api/read", "Surname,Sex\nOkafor,F\n", 200)
	saw("POST /api/read", "/api/read", "%PDF", 400)
	saw("POST /api/read", "/api/read", "{}", 415)
	saw("POST /api/read", "/api/read", strings.Repeat(" ", 21<<20), 413)
	saw("GET /api/rules", "/api/rules", "", 200)
	saw("GET /api/rules/{code}", "/api/rules/NG-ID-001", "", 200)
	saw("GET /api/rules/{code}", "/api/rules/FHIR-001", "", 200)
	saw("GET /api/rules/{code}", "/api/rules/none", "", 404)
	example := saw("GET /api/rules/{code}/example", "/api/rules/NG-PHONE-001/example", "", 200).Body.String()
	saw("GET /api/rules/{code}/example", "/api/rules/none/example", "", 404)
	wrong := func(code string) string {
		return `{"code":"` + code + `","expect":"accept","because":"It is common here.","example":` + example + `}`
	}
	saw("POST /api/wrong-rule", "/api/wrong-rule", wrong("NG-PHONE-001"), 200)
	saw("POST /api/wrong-rule", "/api/wrong-rule", wrong("none"), 400)
	saw("POST /api/wrong-rule", "/api/wrong-rule", "{}", 415)
	saw("POST /api/wrong-rule", "/api/wrong-rule", strings.Repeat(" ", 1<<20), 413)
	saw("GET /api/patients", "/api/patients?n=3&seed=9", "", 200)
	for _, q := range []string{"n=0", "n=1001", "n=x", "seed=-1"} {
		saw("GET /api/patients", "/api/patients?"+q, "", 400)
	}
	if w := saw("GET /api/counts", "/api/counts", "", 200); !strings.Contains(w.Body.String(), `"page":`) {
		t.Errorf("the page's checks were not counted: %s", w.Body)
	}
	saw("DELETE /api/counts", "/api/counts", "", 204)
	if w := saw("GET /api/counts", "/api/counts", "", 200); strings.Contains(w.Body.String(), `"page":`) {
		t.Errorf("the counts were not cleared: %s", w.Body)
	}
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	saw("GET /api/counts", "/api/counts", "", 500)
	saw("GET /api/history", "/api/history", "", 404)
	desk, err := shared.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pass, err := desk.Add("amina", shared.Manager, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	team := Handler(Config{Version: "test", Engine: e, Clock: time.Now, Desk: desk})
	r := httptest.NewRequest("GET", "http://localhost:4880/api/history", nil)
	r.SetBasicAuth("amina", pass)
	c.Saw("GET /api/history", apitest.Ask(team, r))
	saw("GET /openapi.json", "/openapi.json", "", 200)
	saw("GET /api.html", "/api.html", "", 200)
	for _, route := range Paths {
		_, path, _ := strings.Cut(route, " ")
		saw(route, strings.Replace(path, "{code}", "NG-ID-001", 1), "", 403)
	}
	c.Done()
}
