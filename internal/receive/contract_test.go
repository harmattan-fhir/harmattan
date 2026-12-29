package receive

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/apidoc/apitest"
	"github.com/harmattan-fhir/harmattan/internal/patients"
)

// The contract in api/receive.json and the service must say the same thing.
func TestContract(t *testing.T) {
	l := open(t)
	c := apitest.Open(t, "receive")
	saw := func(route, path, body string, want int, head ...string) string {
		t.Helper()
		method, _, _ := strings.Cut(route, " ")
		r := httptest.NewRequest(method, "http://localhost:4895"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(path, "/fhir") {
			r.Header.Set("Content-Type", "application/fhir+json")
		}
		if want == 403 {
			r.Host = "evil.example"
		}
		for i := 0; i+1 < len(head); i += 2 {
			r.Header.Set(head[i], head[i+1])
		}
		w := apitest.Ask(l.h, r)
		if w.Code != want {
			t.Errorf("%s %s: %d, want %d: %.200s", method, path, w.Code, want, w.Body)
		}
		c.Saw(route, w)
		return w.Body.String()
	}
	child, _ := json.Marshal(patients.Situations()[0].Records[0])
	saw("GET /api/test", "/api/test", "", 200)
	saw("POST /api/test/done", "/api/test/done", `{"stopped":false}`, 400)
	saw("POST /api/test/start", "/api/test/start", `{"code":"none"}`, 400)
	for _, k := range patients.ToSend() {
		saw("POST /api/test/start", "/api/test/start", `{"code":"`+k.Code+`"}`, 200)
		if k.Expect != "reject" {
			saw("POST /fhir/{kind}", "/fhir/Patient", string(child), 201)
		}
		saw("POST /api/test/done", "/api/test/done", `{"stopped":true}`, 200)
	}
	for _, do := range []string{"start", "done"} {
		saw("POST /api/test/"+do, "/api/test/"+do, "{}", 415, "Content-Type", "text/plain")
	}
	saw("GET /report.json", "/report.json", "", 200)
	saw("GET /report.html", "/report.html", "", 200)
	saw("GET /openapi.json", "/openapi.json", "", 200)
	saw("GET /api.html", "/api.html", "", 200)
	saw("GET /fhir/metadata", "/fhir/metadata", "", 200)
	saw("GET /fhir/{kind}", "/fhir/Patient", "", 200)
	const all = `{"resourceType":"Bundle","type":"transaction","entry":[{"fullUrl":"urn:uuid:00000000-0000-4000-8000-000000000000","request":{"method":"POST","url":"Patient"},"resource":`
	saw("POST /fhir", "/fhir", all+string(child)+`}]}`, 200)
	saw("POST /fhir", "/fhir", "{", 400)
	saw("PUT /fhir/{kind}/{id}", "/fhir/Patient/zz1", string(child), 201)
	saw("PUT /fhir/{kind}/{id}", "/fhir/Patient/zz1", string(child), 200)
	saw("PUT /fhir/{kind}/{id}", "/fhir/Patient/zz1", `{"resourceType":"Basic"}`, 400)
	saw("GET /fhir/{kind}/{id}", "/fhir/Patient/zz1", "", 200)
	saw("GET /fhir/{kind}/{id}", "/fhir/Patient/zz2", "", 404)
	saw("POST /fhir/{kind}", "/fhir/Patient", string(child), 412, "If-None-Exist", "nothing-known=1")
	const later = `{"resourceType":"Patient","birthDate":"2090-01-01"}`
	saw("PUT /fhir/{kind}/{id}", "/fhir/Patient/zz1", string(child), 412, "If-Match", `W/"1"`)
	saw("POST /fhir", "/fhir", `{"resourceType":"Bundle","type":"transaction","entry":[{"request":{"method":"PUT","url":"Patient/zz1","ifMatch":"W/\"1\""},"resource":`+string(child)+`}]}`, 412)
	saw("POST /fhir", "/fhir", `{"resourceType":"Bundle","type":"batch","entry":[{"request":{"method":"POST","url":"Patient"},"resource":`+string(child)+`}]}`, 200)
	saw("GET /api/practice", "/api/practice", "", 200)
	saw("POST /api/practice", "/api/practice", `{"strict":true}`, 200)
	saw("POST /api/practice", "/api/practice", `{"fault":"none-such"}`, 400)
	saw("POST /fhir/{kind}", "/fhir/Patient", later, 422)
	saw("POST /fhir", "/fhir", all+later+`}]}`, 422)
	saw("PUT /fhir/{kind}/{id}", "/fhir/Patient/zz1", later, 422)
	given := patients.ToSend()[0].Records[1]
	given["patient"] = map[string]any{"reference": "Patient/zz1"}
	dose, _ := json.Marshal(given)
	saw("POST /fhir/{kind}", "/fhir/Immunization", string(dose), 201)
	saw("DELETE /fhir/{kind}/{id}", "/fhir/Patient/zz1", "", 409)
	saw("DELETE /fhir/{kind}/{id}", "/fhir/Patient/zz2", "", 204)
	saw("GET /fhir/.well-known/smart-configuration", "/fhir/.well-known/smart-configuration", "", 200)
	const form = "application/x-www-form-urlencoded"
	saw("POST /auth/token", "/auth/token", "grant_type=client_credentials&client_id=practice-app&client_secret=practice-only", 200, "Content-Type", form)
	saw("POST /auth/token", "/auth/token", "grant_type=client_credentials", 401, "Content-Type", form)
	saw("POST /auth/token", "/auth/token", "{}", 400)
	saw("POST /api/practice", "/api/practice", `{"signIn":true}`, 200)
	saw("GET /fhir/{kind}", "/fhir/Patient", "", 401)
	saw("GET /fhir/{kind}/{id}", "/fhir/Patient/zz1", "", 401)
	saw("DELETE /fhir/{kind}/{id}", "/fhir/Patient/zz1", "", 401)
	for route, path := range map[string]string{"POST /fhir": "/fhir", "POST /fhir/{kind}": "/fhir/Patient", "PUT /fhir/{kind}/{id}": "/fhir/Patient/zz1"} {
		saw(route, path, string(child), 401)
	}
	for _, do := range []string{"", "/reset"} {
		saw("POST /api/practice"+do, "/api/practice"+do, "{}", 415, "Content-Type", "text/plain")
	}
	saw("POST /api/practice/reset", "/api/practice/reset", "{}", 200)
	big := strings.Repeat(" ", maxBody+1)
	for route, path := range map[string]string{"POST /fhir": "/fhir", "POST /fhir/{kind}": "/fhir/Patient", "PUT /fhir/{kind}/{id}": "/fhir/Patient/zz1"} {
		saw(route, path, big, 413)
		saw(route, path, "<x/>", 415, "Content-Type", "application/fhir+xml")
	}
	for _, route := range []string{"GET /api/test", "POST /api/test/start", "POST /api/test/done", "GET /api/practice", "POST /api/practice", "POST /api/practice/reset", "GET /report.json", "GET /report.html", "GET /openapi.json", "GET /api.html"} {
		_, path, _ := strings.Cut(route, " ")
		saw(route, path, "{}", 403)
	}
	c.Done()
}
