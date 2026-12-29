package live

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/apidoc/apitest"
	"github.com/harmattan-fhir/harmattan/internal/patients"
)

// The contract in api/live.json and the service must say the same thing.
func TestContract(t *testing.T) {
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, _ := service1(t, e, 4)
	c := apitest.Open(t, "live")
	for _, s := range patients.Situations() {
		raw, _ := json.Marshal(s.Document())
		c.Saw("POST /check", post(h, string(raw), nil))
	}
	c.Saw("POST /check", post(h, "{", nil))
	c.Saw("POST /check", post(h, strings.Repeat(" ", 21<<20), nil))
	for _, route := range []string{"GET /health", "GET /metrics"} {
		_, path, _ := strings.Cut(route, " ")
		for _, given := range []string{key, "wrong"} {
			r := httptest.NewRequest("GET", path, nil)
			r.SetBasicAuth("x", given)
			c.Saw(route, apitest.Ask(h, r))
		}
	}
	for _, head := range []string{"Authorization", "Content-Type"} {
		r := httptest.NewRequest("POST", "/check", strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Content-Type", "application/fhir+json")
		r.Header.Del(head)
		c.Saw("POST /check", apitest.Ask(h, r))
	}
	c.Done()
}
