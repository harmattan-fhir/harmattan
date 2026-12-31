package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/standard"
)

var loaded = sync.OnceValues(func() (*Engine, error) { return Load() })

func check(t testing.TB, raws ...string) []rules.Result {
	t.Helper()
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	var b intake.Batch
	for _, raw := range raws {
		if err := b.Add("t.json", []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	return e.Check(context.Background(), b, patients.AsOf)
}

func codes(res []rules.Result) []string {
	var out []string
	for _, r := range res {
		for _, f := range r.Findings {
			out = append(out, f.Code)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Every built-in situation must come out as promised with both checks on.
func TestSituations(t *testing.T) {
	for _, s := range patients.Situations() {
		raw, _ := json.Marshal(s.Document())
		r := report.New("", mustPack(t), "", check(t, string(raw)))
		worst := rules.Accept
		if len(r.Causes) > 0 {
			worst = r.Causes[0].Answer
		}
		if string(worst) != s.Expect {
			t.Errorf("%s: %s, want %s: %v", s.Code, worst, s.Expect, r.Causes)
		}
		for _, want := range s.Rules {
			if !slices.ContainsFunc(r.Causes, func(c report.Cause) bool { return c.Code == want }) {
				t.Errorf("%s: %s did not speak", s.Code, want)
			}
		}
		// Only situations about a bad date or code may also break the standard itself.
		for _, c := range r.Causes {
			if s.Code == "mistyped-lab-code" && c.Code == "FHIR-012" {
				continue // any LOINC number is flagged as "not looked up"
			}
			if strings.HasPrefix(c.Code, "FHIR-") && s.Expect != "reject" {
				t.Errorf("%s: unexpected %s at %v", s.Code, c.Code, c.Seen)
			}
		}
	}
}

func mustPack(t testing.TB) *rules.Pack {
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	return e.Pack
}

// The 10 situations of 28 December, and the guide's own samples.
func TestSavedCases(t *testing.T) {
	want := map[string]rules.Answer{"i00": "accept", "i01": "flag", "i02": "reject", "i03": "reject", "i04": "reject", "p00": "accept", "p01": "flag", "p02": "flag",
		"p03": "flag", "p04": "reject", "p05": "reject", "p06": "reject", "p07": "reject", "p08": "reject",
		// these two hold a SNOMED or other outside code, which cannot be checked here
		"own-Immunization-immunization-001": "flag", "own-Immunization-immunization-002": "flag", "own-Immunization-immunization-003": "flag",
		// the guide's own sample puts a ward from Abuja in Lagos
		"own-Patient-patient-003": "flag"}
	files, _ := filepath.Glob("../../docs/research/reality-check/cases/*.json")
	if len(files) != 20 {
		t.Fatalf("%d saved cases", len(files))
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".json")
		answer, ok := want[name]
		if !ok {
			answer, ok = want[name[:3]]
		}
		if !ok {
			answer = rules.Accept
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if res := check(t, string(raw)); res[0].Answer != answer {
			t.Errorf("%s: %s, want %s: %v", name, res[0].Answer, answer, codes(res))
		}
	}
}

func TestStandardFaults(t *testing.T) {
	const person = `"identifier":[{"value":"1"}],"name":[{"family":"A","given":["B"]}],"birthDate":"1990-01-01"`
	for name, c := range map[string]struct {
		raw    string
		answer rules.Answer
		code   string
	}{
		"fine":                                 {`{"resourceType":"Patient",` + person + `}`, "accept", ""},
		"unknown part":                         {`{"resourceType":"Patient","shoeSize":"9",` + person + `}`, "reject", "FHIR-001"},
		"same part twice":                      {`{"resourceType":"Patient","active":true,"active":false,` + person + `}`, "reject", "FHIR-001"},
		"number for a name":                    {`{"resourceType":"Patient","active":"yes",` + person + `}`, "reject", "FHIR-004"},
		"bad code":                             {`{"resourceType":"Patient","gender":"woman",` + person + `}`, "reject", "FHIR-005"},
		"vaccine with no status":               {`{"resourceType":"Immunization","vaccineCode":{"text":"x"},"patient":{"reference":"Patient/1"},"occurrenceDateTime":"2026-01-01"}`, "reject", "FHIR-002"},
		"contact with nothing in it":           {`{"resourceType":"Patient","contact":[{"gender":"male"}],` + person + `}`, "reject", "FHIR-006"},
		"link to the wrong kind":               {`{"resourceType":"Patient","generalPractitioner":[{"reference":"Patient/1"}],` + person + `}`, "reject", "FHIR-007"},
		"a guide we do not have":               {`{"resourceType":"Patient","meta":{"profile":["https://example.org/guide"]},` + person + `}`, "not_checked", "FHIR-010"},
		"an extension we do not know":          {`{"resourceType":"Patient","extension":[{"url":"https://example.org/x","valueString":"y"}],` + person + `}`, "flag", "FHIR-012"},
		"a code from an outside list":          {`{"resourceType":"Patient","maritalStatus":{"coding":[{"system":"http://snomed.info/sct","code":"999"}]},` + person + `}`, "flag", "FHIR-012"},
		"the wrong vaccine name":               {`{"resourceType":"Immunization","status":"completed","vaccineCode":{"coding":[{"system":"https://nphcda.gov.ng/ig/CodeSystem/ng-vaccine-local","code":"IMMZ.Z.DE4","display":"BCG"}]},"patient":{"reference":"Patient/1"},"occurrenceDateTime":"2026-01-01","lotNumber":"x","expirationDate":"2027-01-01"}`, "reject", "FHIR-013"},
		"a photo that is not the size it says": {`{"resourceType":"Patient","photo":[{"contentType":"image/png","data":"aGk=","size":9}],` + person + `}`, "reject", "FHIR-004"},
		"same part twice, deeper":              {`{"resourceType":"Patient","gender":"female","birthDate":"1990-01-01","name":[{"family":"A","family":"B"}]}`, "reject", "FHIR-001"},
		"two kinds at once":                    {`{"resourceType":"Basic","resourceType":"Patient",` + person + `}`, "reject", "FHIR-001"},
		"same part twice in a bundle":          {`{"resourceType":"Bundle","type":"collection","entry":[{"fullUrl":"http://x.org/Patient/1","resource":{"resourceType":"Patient","id":"1","active":true,"active":false,` + person + `}}]}`, "reject", "FHIR-001"},
		"unknown kind":                         {`{"resourceType":"Sandwich"}`, "reject", "FHIR-001"},
	} {
		res := check(t, c.raw)
		if got := codes(res); res[0].Answer != c.answer || (c.code != "" && !slices.Contains(got, c.code)) {
			t.Errorf("%s: %s %v, want %s %s", name, res[0].Answer, got, c.answer, c.code)
		}
	}
}

func TestBundleFaultsReachTheRightRecord(t *testing.T) {
	good := `{"fullUrl":"https://example.org/Patient/a","resource":{"resourceType":"Patient","id":"a","identifier":[{"value":"1"}],"name":[{"family":"A","given":["B"]}]}}`
	bad := strings.ReplaceAll(strings.ReplaceAll(good, `"a"`, `"b"`), `Patient/a`, `Patient/b`)
	bad = strings.Replace(bad, `"identifier"`, `"gender":"woman","identifier"`, 1)
	res := check(t, `{"resourceType":"Bundle","type":"collection","entry":[`+good+`,`+bad+`]}`)
	if res[0].Answer != rules.Accept || res[1].Answer != rules.Reject || res[1].Findings[0].Where != "Patient.gender" || len(res) != 2 {
		t.Fatalf("%+v", res)
	}
	res = check(t, `{"resourceType":"Bundle","entry":[`+good+`]}`)
	if last := res[len(res)-1]; len(res) != 2 || last.Kind != "Bundle" || last.Answer != rules.Reject {
		t.Fatalf("a bundle with no type passed: %+v", res)
	}
}

func TestStandardNeverRepeatsTheRecord(t *testing.T) {
	const s = "ZZSECRET99ZZ"
	for _, raw := range []string{
		`{"resourceType":"` + s + `"}`,
		`{"resourceType":"Patient","id":"` + s + ` x","meta":{"profile":["https://` + s + `"]},"gender":"` + s + `","birthDate":"` + s + `","name":"` + s + `","` + s + ` 1":"` + s + `","extension":[{"url":"` + s + `","valueString":"` + s + `"}],"identifier":[{"system":"` + s + `","value":"` + s + `"}],"maritalStatus":{"coding":[{"system":"http://terminology.hl7.org/CodeSystem/v3-MaritalStatus","code":"` + s + `","display":"` + s + `"}]},"managingOrganization":{"reference":"` + s + `"},"contact":[{"telecom":[{"value":"` + s + `"}]}],"photo":[{"data":"` + s + `!"}]}`,
		`{"resourceType":"Bundle","type":"` + s + `","entry":[{"fullUrl":"` + s + `","resource":{"resourceType":"Patient","text":{"status":"` + s + `","div":"<div>` + s + `</div>"}}}]}`,
	} {
		out, _ := json.Marshal(check(t, raw))
		if strings.Contains(string(out), "ZZSECRET") {
			t.Errorf("a result repeated the record: %s", out)
		}
	}
}

type broken struct{}

func (broken) Check(context.Context, []byte) []standard.Issue {
	return []standard.Issue{{Code: "FHIR-011"}}
}
func (broken) Guided(string, string) bool { return true }
func (broken) Kind(string) bool           { return true }

func TestAStoppedCheckIsNotAPass(t *testing.T) {
	p, fhir, err := Rules()
	if err != nil {
		t.Fatal(err)
	}
	var b intake.Batch
	raw, _ := patients.Bundle(1, 1)
	if err := b.Add("b", raw); err != nil {
		t.Fatal(err)
	}
	res := (&Engine{Pack: p, Standard: broken{}, fhir: fhir}).Check(context.Background(), b, patients.AsOf)
	if last := res[len(res)-1]; last.Answer != rules.NotChecked {
		t.Fatalf("%+v", res)
	}
	for _, code := range []string{"FHIR-001", "FHIR-002", "FHIR-003", "FHIR-004", "FHIR-005", "FHIR-006", "FHIR-007", "FHIR-008", "FHIR-009", "FHIR-010", "FHIR-011", "FHIR-012", "FHIR-013"} {
		if _, ok := fhir.Find(code); !ok {
			t.Errorf("no words for %s", code)
		}
	}
}

func FuzzBothChecks(f *testing.F) {
	e, err := loaded()
	if err != nil {
		f.Fatal(err)
	}
	for _, s := range patients.Situations() {
		for _, r := range s.Records {
			raw, _ := json.Marshal(r)
			f.Add(raw)
		}
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		var b intake.Batch
		if b.Add("f", raw) != nil {
			return
		}
		for _, r := range e.Check(context.Background(), b, patients.AsOf) {
			for _, x := range r.Findings {
				if x.Code == "FHIR-011" {
					t.Fatalf("the check stopped on %s", raw)
				}
			}
		}
	})
}

// A dose must not be refused because its patient has something we only flag, and must be otherwise.
func TestADoseFollowsItsPatient(t *testing.T) {
	const guide = "https://nphcda.gov.ng/ig/StructureDefinition/NgImm"
	build := func(change func(baby, dose map[string]any)) string {
		var baby, dose map[string]any
		for _, s := range patients.Situations() {
			switch s.Code {
			case "unnamed-baby":
				raw, _ := json.Marshal(s.Records[0])
				_ = json.Unmarshal(raw, &baby)
			case "ordinary":
				raw, _ := json.Marshal(s.Records[1])
				_ = json.Unmarshal(raw, &dose)
			}
		}
		baby["id"], dose["occurrenceDateTime"] = "b", baby["birthDate"]
		dose["id"], dose["patient"] = "d", map[string]any{"reference": "Patient/b"}
		change(baby, dose)
		entry := func(x map[string]any) map[string]any {
			return map[string]any{"fullUrl": "https://example.org/" + x["resourceType"].(string) + "/" + x["id"].(string), "resource": x}
		}
		entries := []any{entry(dose)}
		if dose["contained"] == nil {
			entries = []any{entry(baby), entry(dose)}
		}
		raw, _ := json.Marshal(map[string]any{"resourceType": "Bundle", "type": "collection", "entry": entries})
		return string(raw)
	}
	unnamed := func(x map[string]any) { delete(x["meta"].(map[string]any), "profile") }
	undated := func(x map[string]any) { delete(x["meta"].(map[string]any), "lastUpdated") }
	hold := func(b, d map[string]any) {
		d["contained"], d["patient"] = []any{b}, map[string]any{"reference": "#b"}
	}
	for name, x := range map[string]struct {
		change func(baby, dose map[string]any)
		reject bool
	}{
		"both name the guide":    {func(_, _ map[string]any) {}, false},
		"only the dose names it": {func(b, _ map[string]any) { unnamed(b) }, false},
		"neither names it":       {func(b, d map[string]any) { unnamed(b); unnamed(d) }, false},
		"held inside, no guide":  {func(b, d map[string]any) { unnamed(b); unnamed(d); undated(b); hold(b, d) }, false},
		// FHIR forbids a held patient's lastUpdated and the guide demands it, so none can meet both.
		"held inside, with guide": {func(b, d map[string]any) { undated(b); hold(b, d) }, true},
		"another fault as well":   {func(b, _ map[string]any) { unnamed(b); undated(b) }, true},
		"a fault the guide names": {func(b, _ map[string]any) { undated(b) }, true},
		"its own links": {func(b, _ map[string]any) {
			unnamed(b)
			b["managingOrganization"] = map[string]any{"reference": "Organization/x"}
		}, false},
		"its own link is wrong": {func(b, _ map[string]any) {
			unnamed(b)
			b["managingOrganization"] = map[string]any{"reference": "Immunization/d"}
		}, true},
		"a lying link": {func(_, d map[string]any) {
			d["patient"] = map[string]any{"reference": "Patient/zz among choices: " + guide + "Patient"}
		}, true},
	} {
		res := check(t, build(x.change))
		rejected := slices.ContainsFunc(res, func(r rules.Result) bool { return r.Answer == rules.Reject })
		flagged := slices.Contains(codes(res), "NG-NAME-001")
		if rejected != x.reject || !flagged {
			t.Errorf("%s: rejected=%v, want %v: %+v", name, rejected, x.reject, res)
		}
	}
}

// A server returns a national summary inside a search result. The Nigerian rules do not read the inner
// bundle, so the record is never accepted.
func TestABundleInsideABundleIsNotAPass(t *testing.T) {
	summary := `{"resourceType":"Bundle","id":"s","meta":{"profile":["https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/ng-ips-bundle"]},"type":"collection","entry":[{"fullUrl":"https://a.example.org/fhir/Patient/1","resource":{"resourceType":"Patient","id":"1","birthDate":"2031-01-01"}}]}`
	res := check(t, `{"resourceType":"Bundle","type":"searchset","entry":[{"fullUrl":"https://a.example.org/fhir/Bundle/s","resource":`+summary+`}]}`)
	if got := codes(res); !slices.Contains(got, "NG-KIND-001") {
		t.Errorf("the inner bundle was not marked as unread: %v", got)
	}
}

// Many servers number patients 1, 2, 3, so files from two clinics often both hold a Patient/1.
func TestTwoClinicsWithTheSamePatientNumber(t *testing.T) {
	clinic := func(host, name, born, day string) string {
		return `{"resourceType":"Bundle","type":"collection","entry":[
{"fullUrl":"https://` + host + `/fhir/Patient/1","resource":{"resourceType":"Patient","id":"1","name":[{"family":"` + name + `","given":["Ada"]}],"birthDate":"` + born + `"}},
{"fullUrl":"https://` + host + `/fhir/Immunization/1","resource":{"resourceType":"Immunization","id":"1","status":"completed","vaccineCode":{"coding":[{"system":"https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local-cs","code":"IMMZ.Z.DE4"}]},"patient":{"reference":"Patient/1"},"occurrenceDateTime":"` + day + `"}}]}`
	}
	has := func(res []rules.Result, i int, code string) bool {
		return slices.ContainsFunc(res[i].Findings, func(f rules.Finding) bool { return f.Code == code })
	}
	older := clinic("a.example.org", "Okafor", "2024-01-12", "2024-03-13")
	younger := clinic("b.example.org", "Bello", "2026-08-12", "2026-10-13")
	early := clinic("b.example.org", "Bello", "2026-08-12", "2026-08-01")
	for _, both := range [][]string{{older, younger}, {younger, older}} {
		res := check(t, both...)
		for _, i := range []int{1, 3} {
			if has(res, i, "NG-VAX-004") || has(res, i, "NG-VAX-007") {
				t.Errorf("a dose was judged against the other clinic's child: %v", codes(res))
			}
		}
	}
	for _, both := range [][]string{{early, older}, {older, early}} {
		res, at := check(t, both...), 1
		if both[1] == early {
			at = 3
		}
		if !has(res, at, "NG-VAX-004") {
			t.Errorf("a dose before birth was hidden by the other clinic's child: %v", codes(res))
		}
	}
	// The same child in two files is still one child.
	res := check(t, older, clinic("a.example.org", "Okafor", "2024-01-12", "2024-04-13"))
	if !has(res, 1, "NG-VAX-007") || !has(res, 3, "NG-VAX-007") {
		t.Errorf("one child's repeated dose was missed across two files: %v", codes(res))
	}
}

// A child whose name or birth date was corrected between two files is still one child.
func TestACorrectedChildIsStillOneChild(t *testing.T) {
	file := func(url, name, born, day string) string {
		if url != "" {
			url = `"fullUrl":"` + url + `",`
		}
		return `{"resourceType":"Bundle","type":"collection","entry":[
{` + url + `"resource":{"resourceType":"Patient","id":"1","identifier":[{"system":"https://a.example.org/numbers","value":"C-1"}],"name":[{"family":"` + name + `","given":["Ada"]}],"birthDate":"` + born + `"}},
{"resource":{"resourceType":"Immunization","id":"1","status":"completed","vaccineCode":{"coding":[{"system":"https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local-cs","code":"IMMZ.Z.DE4"}]},"patient":{"reference":"Patient/1"},"occurrenceDateTime":"` + day + `"}}]}`
	}
	const at = "https://a.example.org/fhir/Patient/1"
	for name, two := range map[string][2]string{
		"name corrected":              {file(at, "Okafor", "2024-01-12", "2024-03-13"), file(at, "Okafour", "2024-01-12", "2024-04-13")},
		"birth date corrected":        {file(at, "Okafor", "2024-01-12", "2024-03-13"), file(at, "Okafor", "2024-01-13", "2024-04-13")},
		"name corrected, no address":  {file("", "Okafor", "2024-01-12", "2024-03-13"), file("", "Okafour", "2024-01-12", "2024-04-13")},
		"address in only one of them": {file(at, "Okafor", "2024-01-12", "2024-03-13"), file("", "Okafor", "2024-01-12", "2024-04-13")},
	} {
		if got := codes(check(t, two[0], two[1])); !slices.Contains(got, "NG-VAX-007") {
			t.Errorf("%s: the repeated dose was missed: %v", name, got)
		}
	}
}
