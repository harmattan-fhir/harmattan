package receive

import (
	"encoding/json"
	"fmt"
	"github.com/harmattan-fhir/harmattan/internal/practice"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/system"
)

func strict(t *testing.T) *lab {
	l := open(t)
	l.s = New("test", l.s.engine, Options{Strict: true}, time.Now())
	l.h = l.s.Handler()
	return l
}

// Harmattan's own clinics must find nothing wrong with Harmattan's own exchange.
func TestOwnClinicsPass(t *testing.T) {
	for _, bundles := range []bool{false, true} {
		for _, kind := range []string{"simulate", "test"} {
			l := strict(t)
			srv := httptest.NewServer(l.h)
			o := system.Options{Bundles: bundles}
			var r *system.Report
			var err error
			if kind == "simulate" {
				r, err = system.Simulate(t.Context(), "test", l.s.engine.Pack, srv.URL+"/fhir", o, 7, time.Now())
			} else {
				r, err = system.Run(t.Context(), "test", l.s.engine.Pack, srv.URL+"/fhir", o, time.Now())
			}
			srv.Close()
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range r.Tests {
				if x.Result != system.Pass {
					t.Errorf("%s, bundles %v: %s %s: %s", kind, bundles, x.Code, x.Result, x.What)
				}
			}
			if n := l.s.store.count(""); n != 0 || len(r.Left) != 0 {
				t.Errorf("%s, bundles %v: %d records left behind", kind, bundles, n)
			}
		}
	}
}

func TestFacilities(t *testing.T) {
	l := open(t)
	for _, r := range patients.Facilities() {
		raw, _ := json.Marshal(r)
		for _, is := range l.s.engine.Standard.Check(t.Context(), raw) {
			t.Errorf("%v %v breaks a rule: %s %s %s", r["resourceType"], r["id"], is.Code, is.Path, is.Detail)
		}
	}
	for q, want := range map[string]float64{
		"Location": 6, "Organization": 6, "Location?address-state=en": 2, "Location?name=zaria": 1, "Organization?identifier=HCF-00003": 1,
		"Location?organization=Organization/practice-2": 1, "Location?name=ria": 0, "Location?gender=male": 0, "Location?status=active": 6,
	} {
		if _, b := l.call("GET", "/fhir/"+q, ""); b["total"] != want {
			t.Errorf("%s: %v, want %v", q, b["total"], want)
		}
	}
}

func TestPatientSearch(t *testing.T) {
	l := open(t)
	l.call("POST", "/fhir/Patient", m{"resourceType": "Patient", "gender": "female", "birthDate": "2026-03-04", "name": []any{m{"family": "Okafor", "given": []any{"Ngozi", "Ada"}}}})
	for q, want := range map[string]float64{
		"name=oka": 1, "name=ada": 1, "name=kafor": 0, "family=ngozi": 0, "given=ngo&family=OKAFOR": 1, "birthdate=2026-03-04": 1, "birthdate=2026": 1, "birthdate=2025": 0,
		"birthdate=ge2020-01-01": 0, "gender=female": 1, "gender=male": 0, "name=": 0, "name=oka,ibe": 0, "name:exact=Okafor": 0, "_count=5&name=oka": 1, "name=oka&_summary=count": 1,
	} {
		if _, b := l.call("GET", "/fhir/Patient?"+q, ""); b["total"] != want {
			t.Errorf("%s: %v, want %v", q, b["total"], want)
		}
	}
}

func TestVersions(t *testing.T) {
	l := open(t)
	p := m{"resourceType": "Patient"}
	_, a := l.call("POST", "/fhir/Patient", p)
	at := fmt.Sprintf("/fhir/Patient/%v", a["id"])
	if asMap(a["meta"])["versionId"] != "1" {
		t.Error(a)
	}
	if c, _ := l.call("PUT", at, p, "If-Match", `W/"1"`); c != 200 {
		t.Error("a fresh change was refused", c)
	}
	if c, _ := l.call("PUT", at, p, "If-Match", `W/"1"`); c != 412 {
		t.Error("an old change was taken", c)
	}
	bundle := func(match string) m {
		return m{"resourceType": "Bundle", "type": "transaction", "entry": []any{m{"resource": p, "request": m{"method": "PUT", "url": strings.TrimPrefix(at, "/fhir/"), "ifMatch": match}}}}
	}
	if c, _ := l.call("POST", "/fhir", bundle(`W/"1"`)); c != 412 {
		t.Error("an old change was taken in a bundle", c)
	}
	if c, _ := l.call("POST", "/fhir", bundle(`W/"2"`)); c != 200 {
		t.Error("a fresh change was refused in a bundle", c)
	}
	if _, now := l.call("GET", at, ""); asMap(now["meta"])["versionId"] != "3" {
		t.Error(now)
	}
}

func TestBundlesAreWholeOrSeparate(t *testing.T) {
	child := m{"resourceType": "Patient", "name": []any{m{"family": "Bello"}}, "birthDate": "2026-01-02"}
	future := m{"resourceType": "Patient", "name": []any{m{"family": "Bello"}}, "birthDate": "2090-01-02"}
	send := func(kind string, list ...m) m {
		var e []any
		for _, r := range list {
			e = append(e, m{"resource": r, "request": m{"method": "POST", "url": r["resourceType"]}})
		}
		return m{"resourceType": "Bundle", "type": kind, "entry": e}
	}
	l := strict(t)
	c, out := l.call("POST", "/fhir", send("transaction", child, future))
	if c != 422 || l.s.store.count("") != 0 {
		t.Errorf("half a transaction was kept: %d, %d records", c, l.s.store.count(""))
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "2090") || strings.Contains(string(raw), "Bello") {
		t.Errorf("the refusal repeats the record: %s", raw)
	}
	c, out = l.call("POST", "/fhir", send("batch", child, future))
	if c != 200 || out["type"] != "batch-response" || l.s.store.count("") != 1 {
		t.Error(c, out, l.s.store.count(""))
	}
	for i, want := range []string{"201 Created", "422 Unprocessable Entity"} {
		if got := asMap(asMap(asList(out["entry"])[i])["response"])["status"]; got != want {
			t.Errorf("entry %d: %v, want %s", i, got, want)
		}
	}
	// Removing a record another still points to is refused, and undone whole.
	_, p := l.call("GET", "/fhir/Patient", "")
	at := "Patient/" + fmt.Sprint(asMap(asMap(asList(p["entry"])[0])["resource"])["id"])
	dose := patients.ToSend()[0].Records[1]
	dose["patient"] = m{"reference": "http://192.168.1.20:4895/fhir/" + at} // software may spell the whole address
	c, d := l.call("POST", "/fhir/Immunization", dose)
	if c != 201 {
		t.Fatal(c, d)
	}
	if c, _ := l.call("DELETE", "/fhir/"+at, ""); c != 409 {
		t.Error("a child was removed from under a dose", c)
	}
	for _, x := range []string{fmt.Sprintf("Immunization/%v", d["id"]), at} {
		if c, _ := l.call("DELETE", "/fhir/"+x, ""); c != 204 {
			t.Error(x, c)
		}
	}
	dose["patient"] = m{"reference": "Patient/nobody"}
	if c, _ := l.call("POST", "/fhir/Immunization", dose); c != 422 {
		t.Error("a dose for nobody was kept", c)
	}
}

// The line drops after saving. Software that repeats without a guard makes two children of one.
func TestLostAnswerMakesTwo(t *testing.T) {
	for _, guard := range []string{"", "identifier=http://clinic.example|7"} {
		l := open(t)
		srv := httptest.NewServer(l.h)
		l.call("POST", "/api/test/start", m{"code": "no-id"})
		l.call("POST", "/api/practice", m{"fault": "lost-answer", "times": 1})
		rec := patients.ToSend()
		var child m
		for _, s := range rec {
			if s.Code == "no-id" {
				child = s.Records[0]
			}
		}
		child["identifier"] = []any{m{"system": "http://clinic.example", "value": "7"}}
		raw, _ := json.Marshal(child)
		for i := range 2 {
			r := httptest.NewRequest("POST", srv.URL+"/fhir/Patient", strings.NewReader(string(raw)))
			r.RequestURI = ""
			r.Header.Set("Content-Type", "application/fhir+json")
			if guard != "" {
				r.Header.Set("If-None-Exist", guard)
			}
			res, err := srv.Client().Do(r)
			if (err != nil) != (i == 0) {
				t.Fatal(i, err)
			}
			if err == nil {
				res.Body.Close()
			}
		}
		srv.Close()
		n := 0
		for at := range l.s.store.records {
			if strings.HasPrefix(at, "Patient/") {
				n++
			}
		}
		l.call("POST", "/api/test/done", m{})
		r := l.result("no-id")
		if guard == "" && (n != 2 || r.Result != system.Fail || !strings.Contains(r.What, "separate records")) {
			t.Error("two copies were not noticed:", n, r.Result, r.What)
		}
		if guard != "" && (n != 1 || strings.Contains(r.What, "separate records")) {
			t.Error("a guarded repeat was counted twice:", n, r.What)
		}
	}
}

func TestInFront(t *testing.T) {
	back := open(t)
	behind := httptest.NewServer(back.h)
	defer behind.Close()
	u, _ := url.Parse(behind.URL + "/fhir")
	l := open(t)
	l.s = New("test", l.s.engine, Options{Strict: true, Front: u}, time.Now())
	l.h = l.s.Handler()
	child := m{"resourceType": "Patient"}
	if c, out := l.call("POST", "/fhir/Patient", child); c != 201 || out["id"] == nil || back.s.store.count("") != 1 || l.s.store.count("") != 0 {
		t.Error(c, out, back.s.store.count(""))
	}
	if c, _ := l.call("POST", "/fhir", m{"resourceType": "Bundle", "type": "transaction", "entry": []any{m{"resource": child, "request": m{"method": "POST", "url": "Patient"}}}}); c != 200 || back.s.store.count("") != 2 {
		t.Error("a bundle did not pass through", c)
	}
	l.call("POST", "/api/practice", m{"fault": "down", "times": 1})
	if c, _ := l.call("POST", "/fhir/Patient", child); c != 503 || back.s.store.count("") != 2 {
		t.Error("the fault did not hold the record back", c)
	}
	if c, _ := l.call("POST", "/api/practice", m{"signIn": true}); c != 400 {
		t.Error("sign-in belongs to the other system", c)
	}
	behind.Close()
	if c, out := l.call("GET", "/fhir/Patient", ""); c != 502 || strings.Contains(fmt.Sprint(out), "127.0.0.1") {
		t.Error(c, out)
	}
}

func TestResetForgets(t *testing.T) {
	l := strict(t)
	l.play("ordinary", nil, true, false)
	l.call("POST", "/api/practice", m{"fault": "down", "strict": false})
	c, s := l.call("POST", "/api/practice/reset", m{})
	if c != 200 || s["records"] != 0.0 || s["fault"] != "" || s["strict"] != true || len(asList(s["log"])) != 0 || l.result("ordinary").What != "Not tried." {
		t.Error(c, s)
	}
	if _, b := l.call("GET", "/fhir/Location", ""); b["total"] != 6.0 {
		t.Error("the facilities did not come back", b["total"])
	}
	for _, path := range []string{"/api/practice", "/practice.html"} {
		if c, _ := l.call("GET", path, "", "Host", "evil.example"); c != 403 {
			t.Error(path, c)
		}
	}
	if c, _ := l.call("POST", "/api/practice/reset", m{}, "Content-Type", "text/plain"); c != 415 {
		t.Error("another website could reset it", c)
	}
}

// The log names the rules that spoke, and nothing a record says.
func TestLogRules(t *testing.T) {
	l := strict(t)
	l.call("POST", "/fhir/Patient", m{"resourceType": "Patient", "name": []any{m{"family": "ZZ"}}, "birthDate": "2091-01-01"})
	_, s := l.call("GET", "/api/practice", "")
	raw, _ := json.Marshal(s)
	log := asList(s["log"])
	if len(log) != 1 || len(asList(asMap(log[0])["rules"])) == 0 || strings.Contains(string(raw), "ZZ") || strings.Contains(string(raw), "2091") {
		t.Errorf("%s", raw)
	}
}

func TestTheClinicCannotFillTheAppsRoom(t *testing.T) {
	s := newStore()
	s.from = "clinic"
	for i := range most {
		if err := s.put(fmt.Sprintf("Patient/%d", i), m{"resourceType": "Patient"}); err != nil {
			t.Fatal(i, err)
		}
	}
	if s.put("Patient/more", m{}) == nil {
		t.Error("the clinic has no limit")
	}
	if s.put("Patient/1", m{"gender": "male"}) != nil {
		t.Error("a full store still takes a change to a record")
	}
	s.from = "app"
	big := s.held["clinic"]
	before := s.copy()
	if err := s.put("Patient/2", m{"x": strings.Repeat("a", 9<<20)}); err != nil || s.held["clinic"] >= big {
		t.Error("the app's change is charged to the clinic:", err)
	}
	if before.held["clinic"] != big || before.whose["Patient/2"] != "clinic" {
		t.Error("an undone bundle would leave the count wrong")
	}
	*s = before
	if err := s.put("Patient/mine", m{}); err != nil {
		t.Error("the app was shut out:", err)
	}
	if err := s.remove("Patient/1"); err != nil {
		t.Error(err)
	}
	s.from = "clinic"
	if err := s.put("Patient/more", m{}); err != nil {
		t.Error("a removed record still took room:", err)
	}
}

// The room is kept by who sends, as the marker on the request says.
func TestTheStoreKnowsWhoSends(t *testing.T) {
	l := open(t)
	child := m{"resourceType": "Patient"}
	for want, head := range map[string][]string{"app": nil, "clinic": {practice.From, "clinic"}} {
		c, out := l.call("POST", "/fhir/Patient", child, head...)
		if id, _ := out["id"].(string); c != 201 || l.s.store.whose["Patient/"+id] != want {
			t.Error(want, c, l.s.store.whose)
		}
	}
}
