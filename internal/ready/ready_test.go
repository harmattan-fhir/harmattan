package ready

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ikechukwuifeanyi/harmattan/internal/engine"
	"github.com/ikechukwuifeanyi/harmattan/internal/intake"
	"github.com/ikechukwuifeanyi/harmattan/internal/patients"
	"github.com/ikechukwuifeanyi/harmattan/internal/report"
	"github.com/ikechukwuifeanyi/harmattan/internal/system"
)

type m = map[string]any

const asOf = "2026-12-29"

var loaded = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

func full(t testing.TB) *engine.Engine {
	t.Helper()
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// checked gives the saved report "harmattan check --json" would write for these documents.
func checked(t testing.TB, e *engine.Engine, docs ...any) []byte {
	t.Helper()
	b := intake.Batch{Invented: true}
	for i, d := range docs {
		raw, _ := json.Marshal(d)
		if err := b.Add("SECRET-"+string(rune('a'+i))+".json", raw); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := report.New("t", e.Pack, asOf, e.Check(context.Background(), b, patients.AsOf)).JSON(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func ran(e *engine.Engine, result string, codes ...string) []byte {
	r := system.Report{SchemaVersion: 1, Tool: "harmattan t", Pack: e.Pack.Title(), RulesID: e.Pack.ID(), Address: "SECRET-address"}
	for _, c := range codes {
		r.Tests = append(r.Tests, system.Test{Code: c, Title: "SECRET-title", Result: result, What: "SECRET-what"})
	}
	raw, _ := json.Marshal(r)
	return raw
}

func judge(t testing.TB, e *engine.Engine, files ...[]byte) Report {
	t.Helper()
	r, err := Judge(list(t), e.Pack, e.FHIR(), "t", asOf, files...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func item(t testing.TB, r Report, code string) Item {
	t.Helper()
	i := slices.IndexFunc(r.Items, func(x Item) bool { return x.Code == code })
	if i < 0 {
		t.Fatalf("%s is not in the report", code)
	}
	return r.Items[i]
}

func situation(t testing.TB, code string) any {
	t.Helper()
	for _, s := range patients.Situations() {
		if s.Code == code {
			return s.Document()
		}
	}
	t.Fatalf("no situation %s", code)
	return nil
}

func lab(system, code string) m {
	return m{"resourceType": "Observation", "id": "o", "status": "final",
		"meta":     m{"profile": []any{"https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/ng-observation-results-laboratory-pathology"}},
		"category": []any{m{"coding": []any{m{"system": "http://terminology.hl7.org/CodeSystem/observation-category", "code": "laboratory", "display": "Laboratory"}}}},
		"code":     m{"coding": []any{m{"system": system, "code": code}}}, "subject": m{"reference": "Patient/p"},
		"effectiveDateTime": "2026-12-20", "performer": []any{m{"reference": "Practitioner/q"}}, "valueString": "x"}
}

func TestJudge(t *testing.T) {
	e := full(t)
	good := lab("http://loinc.org", "718-7")
	noGuide := lab("http://loinc.org", "718-7")
	delete(noGuide, "meta")
	bare := lab("https://example.org/own", "HB")
	delete(bare, "meta")
	broken := m{"resourceType": "Patient", "id": "p", "gender": "nonsense"}
	odd := m{"resourceType": "Observation", "id": "z", "status": "final", "code": m{"text": "x"}} // no guide, so never fully checked
	dose, medicine := handover()
	var tests []string
	for _, r := range list(t).Requirements {
		if r.Code == "REQ-DATA-001" {
			tests = r.Tests
		}
	}
	for _, c := range []struct {
		name, code, want string
		files            [][]byte
	}{
		{"nothing sent", "REQ-FHIR-001", Untested, nil},
		{"one good record", "REQ-FHIR-001", Shown, [][]byte{checked(t, e, situation(t, "ordinary"))}},
		{"one bad among good", "REQ-FHIR-001", Failed, [][]byte{checked(t, e, situation(t, "ordinary"), broken)}},
		{"the bad one in another file", "REQ-FHIR-001", Failed, [][]byte{checked(t, e, situation(t, "ordinary")), checked(t, e, broken)}},
		{"no Nigerian rules for the kind, but valid", "REQ-FHIR-001", Shown, [][]byte{checked(t, e, odd)}},
		{"no Nigerian rules for the kind", "REQ-REC-003", Untested, [][]byte{checked(t, e, odd)}},
		{"one unfinished among good", "REQ-REC-003", Untested, [][]byte{checked(t, e, good, odd)}},
		{"a kind that was not sent", "REQ-REC-006", Untested, [][]byte{checked(t, e, situation(t, "ordinary"))}},
		{"only one of two kinds", "REQ-REC-005", Untested, [][]byte{checked(t, e, situation(t, "ordinary"))}},
		{"names no national guide", "REQ-FHIR-002", Untested, [][]byte{checked(t, e, m{"resourceType": "Patient", "id": "p", "gender": "male"})}},
		{"follows a national guide", "REQ-FHIR-002", Shown, [][]byte{checked(t, e, good)}},
		{"names one and breaks it", "REQ-FHIR-002", Failed, [][]byte{checked(t, e, m{"resourceType": "Observation", "status": "final", "code": m{"text": "x"}, "meta": good["meta"]})}},
		{"a bad record that names none", "REQ-FHIR-002", Shown, [][]byte{checked(t, e, good, broken)}},

		{"a lab result in LOINC", "REQ-CODE-002", Shown, [][]byte{checked(t, e, good)}},
		{"a lab result in LOINC that names no guide", "REQ-CODE-002", Untested, [][]byte{checked(t, e, noGuide)}},
		{"a lab result in its own code, naming no guide", "REQ-CODE-002", Failed, [][]byte{checked(t, e, good, bare)}},

		{"a medicine with its batch", "REQ-DATA-002", Shown, [][]byte{checked(t, e, m{"resourceType": "Bundle", "type": "collection", "entry": []any{m{"fullUrl": "http://example.org/Medication/x", "resource": medicine}, m{"fullUrl": "http://example.org/MedicationDispense/y", "resource": dose}}})}},
		{"the medicine is in another system", "REQ-DATA-002", Untested, [][]byte{checked(t, e, dose)}},

		{"a power cut handled", "REQ-SYS-001", Shown, [][]byte{ran(e, system.Pass, "quiet-day", "power-cut")}},
		{"a power cut not handled", "REQ-SYS-001", Failed, [][]byte{ran(e, system.Fail, "power-cut")}},
		{"could not tell", "REQ-SYS-001", Untested, [][]byte{ran(e, system.Unable, "power-cut")}},
		{"failed once, passed later", "REQ-SYS-001", Failed, [][]byte{ran(e, system.Fail, "power-cut"), ran(e, system.Pass, "power-cut")}},
		{"one of three tests", "REQ-SYS-002", Untested, [][]byte{ran(e, system.Pass, "sent-twice")}},
		{"two passed, one failed", "REQ-SYS-002", Failed, [][]byte{ran(e, system.Pass, "sent-twice", "bad-line"), ran(e, system.Fail, "days-offline")}},

		{"records without the tests", "REQ-DATA-001", Untested, [][]byte{checked(t, e, situation(t, "ordinary"))}},
		{"the tests without records", "REQ-DATA-001", Untested, [][]byte{ran(e, system.Pass, tests...)}},
		{"both", "REQ-DATA-001", Shown, [][]byte{checked(t, e, situation(t, "ordinary")), ran(e, system.Pass, tests...)}},
		{"a record with a wrong state", "REQ-DATA-001", Failed, [][]byte{checked(t, e, situation(t, "wrong-state")), ran(e, system.Pass, tests...)}},
		{"never ours to say", "REQ-ORG-001", Yours, [][]byte{checked(t, e, situation(t, "ordinary"))}},
	} {
		if got := item(t, judge(t, e, c.files...), c.code); got.Result != c.want {
			t.Errorf("%s: %s is %q, want %q: %+v", c.name, c.code, got.Result, c.want, got)
		}
	}
}

func handover() (dose, medicine m) {
	medicine = m{"resourceType": "Medication", "id": "x", "code": m{"text": "Amoxicillin"}, "batch": m{"lotNumber": "B1", "expirationDate": "2028-01-31"}}
	dose = m{"resourceType": "MedicationDispense", "id": "y", "status": "completed", "medicationReference": m{"reference": "http://example.org/Medication/x"}, "whenHandedOver": "2026-12-20"}
	return
}

// A summary holding a broken record has not shown that summaries work.
func TestSummary(t *testing.T) {
	e := full(t)
	entry := func(gender string) any {
		return m{"resourceType": "Bundle", "type": "collection", "meta": m{"profile": []any{"https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/ng-ips-bundle"}},
			"entry": []any{m{"fullUrl": "http://example.org/Patient/p", "resource": m{"resourceType": "Patient", "id": "p", "gender": gender}}}}
	}
	if got := item(t, judge(t, e, checked(t, e, entry("nonsense"))), "REQ-REC-008"); got.Result != Failed {
		t.Errorf("a broken summary: %+v", got)
	}
	// The bundle itself may be sound while a record in it is not.
	saved := []byte(`{"schemaVersion":1,"tool":"harmattan t","pack":"p","rulesId":"` + e.Pack.ID() + `","results":[
		{"record":"s.json","kind":"Bundle","answer":"accept","findings":[],"guide":"https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/ng-ips-bundle"},
		{"record":"s.json, entry 1","kind":"Patient","answer":"ENTRY","findings":[FINDING]}]}`)
	put := func(answer, finding string) []byte {
		return []byte(strings.NewReplacer("ENTRY", answer, "FINDING", finding).Replace(string(saved)))
	}
	for want, file := range map[string][]byte{
		Shown:    put("accept", ""),
		Failed:   put("reject", `{"code":"FHIR-005"}`),
		Untested: put("not_checked", `{"code":"FHIR-010"}`),
	} {
		if got := item(t, judge(t, e, file), "REQ-REC-008"); got.Result != want {
			t.Errorf("want %s: %+v", want, got)
		}
	}
}

func TestJudgeRefuses(t *testing.T) {
	e := full(t)
	ok := checked(t, e, situation(t, "ordinary"))
	change := func(old, new string) []byte { return bytes.Replace(ok, []byte(old), []byte(new), 1) }
	for name, bad := range map[string][]byte{
		"not JSON":                 []byte("SECRET"),
		"a record, not a report":   []byte(`{"resourceType":"Patient"}`),
		"other rules":              change(e.Pack.ID(), "0123456789abcdef"),
		"no rules named":           change(`"rulesId"`, `"was"`),
		"a rule we do not have":    []byte(`{"schemaVersion":1,"tool":"harmattan t","rulesId":"` + e.Pack.ID() + `","results":[{"record":"SECRET","kind":"Patient","answer":"reject","findings":[{"code":"SECRET-1"}]}]}`),
		"an answer that is untrue": []byte(`{"schemaVersion":1,"tool":"harmattan t","rulesId":"` + e.Pack.ID() + `","results":[{"record":"SECRET","kind":"Patient","answer":"accept","findings":[{"code":"FHIR-001"}]}]}`),
		"a result we do not know":  ran(e, "SECRET", "power-cut"),
	} {
		_, err := Judge(list(t), e.Pack, e.FHIR(), "t", asOf, ok, bad)
		var f *FileError
		if !errors.As(err, &f) || f.At != 1 || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNext(t *testing.T) {
	e := full(t)
	own := lab("https://example.org/own", "HB")
	delete(own, "meta")
	ordinary := checked(t, e, situation(t, "ordinary"))
	var all []string
	for _, r := range list(t).Requirements {
		all = append(all, r.Tests...)
	}
	for _, c := range []struct {
		name, code, run string
		files           [][]byte
	}{
		{"nothing yet", "", "harmattan check", nil},
		// Data protection is in force. Lab codes are only planned, however many records miss them.
		{"what is in force comes first", "REQ-DATA-001", "harmattan explain NG-PLACE-002", [][]byte{checked(t, e, own, own, own, situation(t, "wrong-state"))}},
		{"a plan, when nothing firmer failed", "REQ-CODE-002", "harmattan explain NG-LAB-001", [][]byte{checked(t, e, situation(t, "ordinary"), own)}},
		{"a failed test", "REQ-SYS-001", "harmattan simulate", [][]byte{ordinary, ran(e, system.Fail, "power-cut")}},
		{"no system tested", "", "harmattan test", [][]byte{ordinary}},
		{"no bad day tried", "", "harmattan simulate", [][]byte{ordinary, ran(e, system.Pass, "ordinary", "short-nin")}},
		{"the rest is theirs", "REQ-DATA-003", "", [][]byte{ordinary, ran(e, system.Pass, all...)}},
	} {
		n := judge(t, e, c.files...).Next
		if n.Code != c.code || !strings.HasPrefix(n.Run, c.run) || (c.run == "" && n.Run != "") {
			t.Errorf("%s: %+v", c.name, n)
		}
	}
}

func TestComing(t *testing.T) {
	e := full(t)
	on := func(day string) (out []string) {
		r, err := Judge(list(t), e.Pack, e.FHIR(), "t", day)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range r.Coming {
			out = append(out, c.Source)
		}
		return
	}
	if got := on(asOf); !slices.Equal(got, []string{"nafdac", "cloud", "quality", "telemedicine", "ng-core", "ndha", "ehealth-bill"}) {
		t.Errorf("before the year ends: %v", got)
	}
	if got := on("2027-01-01"); slices.Contains(got, "nafdac") || !slices.Contains(got, "quality") {
		t.Errorf("a rule that has started is not coming: %v", got)
	}
	if _, err := time.Parse(time.DateOnly, list(t).Read); err != nil {
		t.Error(err)
	}
}

// No form of the report may repeat a name from a file. A word taken on trust must say so.
func TestShow(t *testing.T) {
	e := full(t)
	var said system.Report
	_ = json.Unmarshal(ran(e, system.Pass, "power-cut"), &said)
	said.Tests[0].Attested = true
	word, _ := json.Marshal(said)
	r := judge(t, e, checked(t, e, situation(t, "wrong-state")), word)
	if !item(t, r, "REQ-SYS-001").Attested {
		t.Error("a person's word is not marked")
	}
	var text, page, js bytes.Buffer
	r.Text(&text, false)
	if err := errors.Join(r.HTML(&page, nil, nil), r.JSON(&js)); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]string{"text": text.String(), "page": page.String(), "json": js.String()} {
		if strings.Contains(s, "SECRET") {
			t.Errorf("%s repeats a name", name)
		}
		for _, want := range []string{"NG-PLACE-002", report.NotACertificate, "NAFDAC directive"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	if strings.Contains(page.String(), "<script") || !strings.HasPrefix(text.String(), "Next: ") {
		t.Errorf("text starts %.80s", text.String())
	}
	if r.Code() != 1 || judge(t, e).Code() != 0 || judge(t, e, checked(t, e, situation(t, "ordinary"))).Code() != 0 || judge(t, e, ran(e, system.Unable, "power-cut")).Code() != 2 {
		t.Error("exit codes")
	}
}
