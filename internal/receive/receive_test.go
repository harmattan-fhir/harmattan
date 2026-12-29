package receive

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/system"
)

var load = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

type lab struct {
	t *testing.T
	s *Server
	h http.Handler
}

func open(t *testing.T) *lab {
	t.Helper()
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	s := New("test", e, Options{}, time.Now())
	return &lab{t, s, s.Handler()}
}

func (l *lab) call(method, path string, body any, head ...string) (int, map[string]any) {
	l.t.Helper()
	raw, ok := body.(string)
	if !ok {
		b, _ := json.Marshal(body)
		raw = string(b)
	}
	r := httptest.NewRequest(method, "http://localhost:4895"+path, strings.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	if strings.HasPrefix(path, "/fhir") {
		r.Host = "192.168.1.20:4895" // software reaches it by any name
		r.Header.Set("Content-Type", "application/fhir+json")
	}
	for i := 0; i+1 < len(head); i += 2 {
		if head[i] == "Host" {
			r.Host = head[i+1]
		}
		r.Header.Set(head[i], head[i+1])
	}
	w := httptest.NewRecorder()
	l.h.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// type1 plays one situation. edit is the software's mistake; stops is what it does with wrong records.
func (l *lab) play(code string, edit func(m), stops, single bool) system.Test {
	l.t.Helper()
	for _, s := range patients.ToSend() {
		if s.Code != code {
			continue
		}
		if c, _ := l.call("POST", "/api/test/start", m{"code": code}); c != 200 {
			l.t.Fatal(code, c)
		}
		records := s.Records
		if s.Expect == "reject" && stops {
			records = records[:len(records)-1]
		}
		var entries []any
		for i, r := range records {
			raw, _ := json.Marshal(r)
			var x m
			_ = json.Unmarshal(raw, &x)
			if edit != nil {
				edit(x)
			}
			kind := x["resourceType"].(string)
			if single {
				if c, out := l.call("POST", "/fhir/"+kind, x); c != 201 {
					l.t.Fatalf("%s: %d %v", code, c, out)
				} else if kind == "Patient" && len(records) > i+1 && records[i+1]["resourceType"] == "Immunization" {
					records[i+1]["patient"] = m{"reference": fmt.Sprintf("Patient/%v", out["id"])}
				}
				continue
			}
			id := fmt.Sprintf("urn:uuid:00000000-0000-4000-8000-%012d", i)
			if p := asMap(x["patient"]); p != nil {
				p["reference"] = "urn:uuid:00000000-0000-4000-8000-000000000000"
			}
			delete(x, "id")
			entries = append(entries, m{"fullUrl": id, "resource": x, "request": m{"method": "POST", "url": kind}})
		}
		if !single && len(entries) > 0 {
			if c, out := l.call("POST", "/fhir", m{"resourceType": "Bundle", "type": "transaction", "entry": entries}); c != 200 || out["type"] != "transaction-response" {
				l.t.Fatalf("%s: %d %v", code, c, out)
			}
		}
		l.call("POST", "/api/test/done", m{"stopped": s.Expect == "reject" && stops})
		return l.result(code)
	}
	l.t.Fatal("no situation ", code)
	return system.Test{}
}

func (l *lab) result(code string) system.Test {
	for _, x := range l.s.Report().Tests {
		if x.Code == code {
			return x
		}
	}
	return system.Test{}
}

func TestGoodAndCarelessSoftware(t *testing.T) {
	for _, single := range []bool{false, true} {
		good, careless := open(t), open(t)
		send, stop := 0, 0
		for _, s := range patients.ToSend() {
			good.play(s.Code, nil, true, single)
			careless.play(s.Code, nil, false, single)
			if s.Expect == "reject" {
				stop++
			} else {
				send++
			}
		}
		if r := good.s.Report(); r.Totals != (system.Totals{Pass: send + stop}) {
			t.Errorf("good software, single %v: %+v", single, r.Totals)
			for _, x := range r.Tests {
				t.Log(x.Code, x.Result, x.What)
			}
		}
		if r := careless.s.Report(); r.Totals != (system.Totals{Pass: send, Fail: stop}) {
			t.Errorf("careless software, single %v: %+v", single, r.Totals)
			for _, x := range r.Tests {
				t.Log(x.Code, x.Result, x.What)
			}
		}
		if note := strings.Contains(strings.Join(good.s.Report().Notes, " "), "single records"); note != single {
			t.Error("notes:", good.s.Report().Notes)
		}
	}
}

func TestMistakes(t *testing.T) {
	name := func(r m) m { return asMap(asList(r["name"])[0]) }
	for _, c := range []struct {
		code, want string
		edit       func(m)
	}{
		{"unnamed-baby", "a given name was added that nobody gave", func(r m) { name(r)["given"] = []any{"Baby"} }},
		{"one-name", "a family name was added that nobody gave", func(r m) { name(r)["family"] = "Unknown" }},
		{"birth-year-only", "the birth date was changed", func(r m) { r["birthDate"] = "1951-01-01" }},
		{"paper-card", "a lot number was added that nobody gave", func(r m) {
			if r["resourceType"] == "Immunization" {
				r["lotNumber"] = "N/A"
			}
		}},
		{"ordinary", "the vaccine is not on the national list", func(r m) {
			if r["resourceType"] == "Immunization" {
				r["vaccineCode"] = m{"text": "Penta"}
			}
		}},
		{"ordinary", "the national ID was lost or changed", func(r m) {
			if r["resourceType"] == "Patient" {
				delete(r, "identifier")
			}
		}},
		{"twins", "the phone was lost or changed", func(r m) { delete(r, "identifier") }},
	} {
		l := open(t)
		if r := l.play(c.code, c.edit, true, false); r.Result != system.Fail || !strings.Contains(r.What, c.want) {
			t.Errorf("%s: %s %q, want %q", c.code, r.Result, r.What, c.want)
		}
	}
	// Things software may fairly do differently.
	l := open(t)
	for code, edit := range map[string]func(m){
		"twins": func(r m) {
			id := asMap(asList(r["identifier"])[0])
			r["telecom"] = []any{m{"system": "phone", "value": "+234 " + id["value"].(string)[1:]}}
			delete(r, "identifier")
		},
		"one-name": func(r m) { n := name(r); n["family"] = asList(n["given"])[0]; delete(n, "given") },
		"no-id":    func(r m) { r["identifier"] = []any{m{"system": "http://clinic.example", "value": "12"}} },
		"ordinary": func(r m) {
			if r["resourceType"] == "Immunization" {
				r["occurrenceDateTime"] = r["occurrenceDateTime"].(string) + "T09:30:00+01:00"
			} else {
				r["address"] = []any{m{"state": "EN", "line": []any{"12 Market Road, Aninri"}}}
			}
		},
	} {
		if r := l.play(code, edit, true, false); r.Result != system.Pass {
			t.Errorf("%s: %s %s", code, r.Result, r.What)
		}
	}
}

func TestNothingProved(t *testing.T) {
	l := open(t)
	// Software that sends nothing cannot pass by "stopping".
	l.call("POST", "/api/test/start", m{"code": "short-nin"})
	l.call("POST", "/api/test/done", m{"stopped": true})
	if r := l.result("short-nin"); r.Result != system.Unable {
		t.Error(r.Result, r.What)
	}
	l.call("POST", "/api/test/start", m{"code": "ordinary"})
	l.call("POST", "/api/test/done", m{"stopped": false})
	if r := l.result("ordinary"); r.Result != system.Unable || !strings.Contains(r.What, "Nothing arrived") {
		t.Error(r.Result, r.What)
	}
	l.play("ordinary", nil, true, false)
	if r := l.result("short-nin"); r.Result != system.Pass || !r.Attested {
		t.Error(r.Result, r.What)
	}
	// It said it stopped, but the wrong record came anyway.
	l.call("POST", "/api/test/start", m{"code": "born-in-future"})
	l.call("POST", "/fhir/Patient", m{"resourceType": "Patient", "birthDate": "2031-02-01"})
	l.call("POST", "/api/test/done", m{"stopped": true})
	if r := l.result("born-in-future"); r.Result != system.Fail {
		t.Error(r.Result, r.What)
	}
	// The dose points at another child.
	_, other := l.call("POST", "/fhir/Patient", m{"resourceType": "Patient"})
	r := l.play("paper-card", func(r m) {}, true, true)
	if r.Result != system.Pass {
		t.Error(r.What)
	}
	l.call("POST", "/api/test/start", m{"code": "ordinary"})
	recs := patients.ToSend()[0].Records
	l.call("POST", "/fhir/Patient", recs[0])
	recs[1]["patient"] = m{"reference": fmt.Sprintf("Patient/%v", other["id"])}
	l.call("POST", "/fhir/Immunization", recs[1])
	l.call("POST", "/api/test/done", m{})
	if r := l.result("ordinary"); r.Result != system.Fail {
		t.Error(r.Result, r.What)
	}
}

func TestServer(t *testing.T) {
	l := open(t)
	if c, b := l.call("GET", "/fhir/metadata", ""); c != 200 || b["fhirVersion"] != "4.0.1" {
		t.Error(c, b)
	}
	e, _ := load()
	raw, _ := json.Marshal(statement(true))
	for _, is := range e.Standard.Check(t.Context(), raw) {
		t.Errorf("our description breaks FHIR: %s %s %s", is.Code, is.Path, is.Detail)
	}
	p := m{"resourceType": "Patient", "identifier": []any{m{"system": "s", "value": "ZZ1"}}}
	c, a := l.call("POST", "/fhir/Patient", p, "If-None-Exist", "identifier=s|ZZ1")
	c2, b := l.call("POST", "/fhir/Patient", p, "If-None-Exist", "identifier=s|ZZ1")
	if c != 201 || c2 != 200 || a["id"] != b["id"] {
		t.Error(c, c2, a, b)
	}
	if _, b := l.call("GET", "/fhir/Patient?identifier=s%7CZZ1", ""); b["total"] != 1.0 {
		t.Error(b)
	}
	if _, b := l.call("GET", "/fhir/Patient?shoe=9", ""); b["total"] != 0.0 {
		t.Error(b)
	}
	// Nigeria's own operation, with the record wrapped; and the same patient again inside a bundle.
	b1 := m{"resourceType": "Bundle", "type": "transaction", "entry": []any{
		m{"fullUrl": "urn:uuid:a", "resource": p, "request": m{"method": "POST", "url": "Patient", "ifNoneExist": "identifier=s|ZZ1"}},
		m{"resource": m{"resourceType": "Immunization", "patient": m{"reference": "urn:uuid:a"}}, "request": m{"method": "POST", "url": "Immunization"}}}}
	if c, b := l.call("POST", "/fhir/Bundle/$submit-ngimm-bundle", m{"resourceType": "Parameters", "parameter": []any{m{"name": "bundle", "resource": b1}}}); c != 200 {
		t.Error(c, b)
	}
	if _, x := l.call("GET", fmt.Sprintf("/fhir/Immunization?patient=Patient/%v", a["id"]), ""); x["total"] != 1.0 {
		t.Error("the dose lost its link", x)
	}
	for _, c := range []struct {
		method, path string
		body         any
		want         int
	}{
		{"POST", "/fhir/Patient", "{", 400}, {"POST", "/fhir/Patient", "null", 400}, {"POST", "/fhir/Patient", m{"resourceType": "Basic"}, 400}, {"POST", "/fhir", m{"resourceType": "Bundle"}, 400},
		{"PATCH", "/fhir/Patient/1", "[]", 405}, {"DELETE", "/fhir/Patient/1", "", 409}, {"GET", "/fhir/Patient/none", "", 404}, {"PUT", "/fhir/Patient/a%20b", m{"resourceType": "Patient"}, 400},
		{"POST", "/fhir/Patient", strings.Repeat(" ", maxBody+1), 413}, {"POST", "/fhir/$submit-ngimm-bundle", b1, 200},
		{"POST", "/api/test/start", m{"code": "x"}, 400}, {"POST", "/api/test/done", m{}, 400}, {"GET", "/report.html", "", 200}, {"GET", "/", "", 200}, {"GET", "/other", "", 404},
	} {
		if got, b := l.call(c.method, c.path, c.body); got != c.want {
			t.Errorf("%s %s: %d, want %d %v", c.method, c.path, got, c.want, b)
		}
	}
	if c, _ := l.call("POST", "/fhir/Patient", "<Patient/>", "Content-Type", "application/fhir+xml"); c != 415 {
		t.Error("xml", c)
	}
	// Another site, or another computer's name, cannot open the page or press its buttons.
	for _, path := range []string{"/", "/api/test", "/report.json"} {
		if c, _ := l.call("GET", path, "", "Host", "evil.example"); c != 403 {
			t.Error(path, c)
		}
	}
	if c, _ := l.call("POST", "/api/test/start", m{"code": "ordinary"}, "Content-Type", "text/plain"); c != 415 {
		t.Error(c)
	}
	// Nothing a record says reaches the report.
	l.play("ordinary", func(r m) { r["ZZfield"] = "ZZvalue"; r["gender"] = "ZZ" }, true, false)
	out, _ := json.Marshal(l.s.Report())
	if st, _ := json.Marshal(l.s.state()); strings.Contains(string(out)+string(st), "ZZ") {
		t.Errorf("the report repeats a record: %s", out)
	}
}

func TestFull(t *testing.T) {
	l := open(t)
	for range most {
		if err := l.s.store.put(l.s.store.next("Patient"), m{}); err != nil {
			t.Fatal(err)
		}
	}
	if c, _ := l.call("POST", "/fhir/Patient", m{"resourceType": "Patient"}); c != 507 {
		t.Error(c)
	}
}

func TestEverySituationIsDifferent(t *testing.T) {
	seen := map[string]string{}
	for _, s := range patients.ToSend() {
		for _, r := range s.Records {
			for _, x := range asList(r["identifier"]) {
				v := asMap(x)["value"].(string)
				if by := seen[v]; by != "" && by != s.Code {
					t.Errorf("%s and %s share a number", by, s.Code)
				}
				seen[v] = s.Code
			}
		}
	}
	for _, x := range open(t).s.tasks {
		if x.Do == "" || len(x.Groups) == 0 {
			t.Error(x.Code)
		}
	}
}

// Losing a middle name is losing part of the name.
func TestMiddleName(t *testing.T) {
	x := open(t).play("same-person", func(r m) {
		if n := asMap(asList(r["name"])[0]); len(asList(n["given"])) > 1 {
			n["given"] = asList(n["given"])[:1]
		}
	}, true, true)
	if x.Result != system.Fail || !strings.Contains(x.What, "the given name was changed") {
		t.Fatal(x)
	}
}
