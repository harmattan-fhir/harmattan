package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/patients"
)

func call(args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	return run(args, &out, &errs), out.String(), errs.String()
}

func write(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExitCodes(t *testing.T) {
	good := write(t, map[string]any{"resourceType": "Patient", "birthDate": "1990-01-01"})
	bad := write(t, map[string]any{"resourceType": "Patient", "birthDate": "2031-01-01"})
	other := write(t, map[string]any{"resourceType": "Basic", "code": map[string]any{"text": "x"}})
	for _, c := range []struct {
		args []string
		want int
	}{
		{nil, 0}, {[]string{"try"}, 0}, {[]string{"rules"}, 0}, {[]string{"version"}, 0}, {[]string{"explain", "ng-place-002"}, 0}, {[]string{"patients"}, 0},
		{[]string{"check", good}, 0}, {[]string{"check", bad}, 1}, {[]string{"check", good, "--json"}, 0}, {[]string{"check", "--as-of", "2032-01-01", bad}, 0},
		{[]string{"check", other}, 2}, {[]string{"check", good, other}, 2}, {[]string{"check", bad, other}, 1},
		{[]string{"check"}, 2}, {[]string{"check", "nowhere.json"}, 2}, {[]string{"check", t.TempDir()}, 2}, {[]string{"check", good, "--as-of", "soon"}, 2}, {[]string{"check", "--what", good}, 2},
		{[]string{"explain", "NOPE"}, 2}, {[]string{"fly"}, 2}, {[]string{"patients", "--n", "0"}, 2}, {[]string{"serve", "--port", "99999"}, 2},
		{[]string{"test"}, 2}, {[]string{"test", "http://127.0.0.1:1/fhir"}, 2}, {[]string{"test", "http://127.0.0.1:1/fhir", "--test-system"}, 2},
		{[]string{"live"}, 2}, {[]string{"live", "--listen", "0.0.0.0:0"}, 2}, {[]string{"live", "--tls-cert", "x"}, 2}, {[]string{"ping", "http://127.0.0.1:1"}, 2},
		{[]string{"check", good, "--github", "--json"}, 2},
	} {
		if got, out, errs := call(c.args...); got != c.want {
			t.Errorf("%v: %d, want %d\n%s%s", c.args, got, c.want, out, errs)
		}
	}
}

func TestReports(t *testing.T) {
	bad := write(t, map[string]any{"resourceType": "Patient", "birthDate": "2031-01-01", "name": []any{map[string]any{"family": "<script>ZZNAME"}}})
	page := filepath.Join(t.TempDir(), "r.html")
	_, out, _ := call("check", bad, "--json", "--html", page)
	var r struct {
		SchemaVersion int
		Totals        struct{ Reject int }
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.SchemaVersion != 1 || r.Totals.Reject != 1 {
		t.Fatalf("%v %s", err, out)
	}
	html, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"ZZNAME", "http://localhost", "@font-face", "<script", "ZgotmplZ"} {
		if strings.Contains(string(html), no) || strings.Contains(out, "ZZNAME") {
			t.Errorf("the report holds %q", no)
		}
	}
	if !strings.Contains(string(html), "NG-DATE-001") || !strings.Contains(string(html), "--brand") {
		t.Error("the page is missing its result or its look")
	}
	if code, _, errs := call("check", bad, "--html", page); code != 2 || !strings.Contains(errs, "already exists") {
		t.Errorf("replaced a report: %d %s", code, errs)
	}
}

func TestInventedPatientsPass(t *testing.T) {
	raw, err := patients.Bundle(50, 3)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "b.json")
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := call("check", p, "--as-of", "2026-12-28"); code != 0 || errs != "" {
		t.Errorf("%d %s %s", code, out, errs)
	}
}

type sarifFile struct {
	Runs []struct {
		Tool struct {
			Driver struct{ Rules []struct{ ID string } }
		}
		Invocations []struct {
			ExecutionSuccessful        bool
			ToolExecutionNotifications []any
		}
		Results []struct {
			RuleID, Level string
			RuleIndex     int
			Message       struct{ Text string }
			Locations     []struct {
				PhysicalLocation struct {
					ArtifactLocation struct{ URI string }
					Region           struct{ StartLine, StartColumn, EndLine, EndColumn int }
				}
			}
			PartialFingerprints map[string]string
		}
	}
}

func readSARIF(t *testing.T, text string) sarifFile {
	t.Helper()
	var f sarifFile
	if err := json.Unmarshal([]byte(text), &f); err != nil || len(f.Runs) != 1 {
		t.Fatalf("%v %.300s", err, text)
	}
	return f
}

// Every problem must point at the very words that caused it, in a file laid out by hand.
func TestSARIFPointsAtTheFault(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	file := `{
  "resourceType": "Bundle", "type": "collection",
  "entry": [
    {
      "fullUrl": "https://example.org/Patient/a",
      "resource": {
        "resourceType": "Patient",
        "id": "a",
        "gender": "ZZgirl",
        "birthDate": "2031-01-01",
        "name": [{"family": "ZZOkafor", "given": ["ZZAda"]}],
        "telecom": [
          {"system": "phone", "value": "08031234567"},
          {"system": "phone", "value": "0803ZZ"}
        ],
        "identifier": [{"system": "https://example.org/id", "value": "ZZ1"}],
        "address": [
          {"state": "EN"},
          {"state": "KD", "district": "en-aninri"}
        ]
      }
    }
  ]
}
`
	if err := os.MkdirAll("my records", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("my records/a#1.json", []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errs := call("check", "my records", "--sarif", "-", "--as-of", "2026-12-28")
	f := readSARIF(t, out)
	if code != 1 || strings.Contains(out, "ZZ") || strings.Contains(out, dir) || strings.Contains(errs, "outside") {
		t.Fatalf("exit %d %s\n%s", code, errs, out)
	}
	want := map[string]string{
		"FHIR-005":     `"gender": "ZZgirl"`,
		"NG-DATE-001":  `"birthDate": "2031-01-01"`,
		"NG-PHONE-001": `"value": "0803ZZ"`,
		"NG-PLACE-002": `"district": "en-aninri"`,
	}
	lines := strings.Split(file, "\n")
	for _, r := range f.Runs[0].Results {
		at := r.Locations[0].PhysicalLocation
		got := lines[at.Region.StartLine-1][at.Region.StartColumn-1 : at.Region.EndColumn-1]
		if w, ok := want[r.RuleID]; !ok || got != w || at.ArtifactLocation.URI != "my%20records/a%231.json" || r.Level != map[bool]string{true: "warning", false: "error"}[r.RuleID == "NG-PHONE-001"] {
			t.Errorf("%s: %q at %+v, want %q", r.RuleID, got, at, w)
		}
		if f.Runs[0].Tool.Driver.Rules[r.RuleIndex].ID != r.RuleID || len(r.PartialFingerprints) != 1 {
			t.Errorf("%s: wrong rule or no fingerprint", r.RuleID)
		}
		delete(want, r.RuleID)
	}
	if len(want) > 0 {
		t.Errorf("never reported: %v", want)
	}
}

func TestSARIFIsNeverAFalsePass(t *testing.T) {
	good := write(t, map[string]any{"resourceType": "Patient", "birthDate": "1990-01-01"})
	other := write(t, map[string]any{"resourceType": "Basic", "code": map[string]any{"text": "x"}})
	t.Chdir(filepath.Dir(other))
	code, out, _ := call("check", "r.json", "--sarif", "-")
	r := readSARIF(t, out).Runs[0]
	if code != 2 || r.Invocations[0].ExecutionSuccessful || len(r.Results) != 1 || r.Results[0].Level != "error" || !strings.HasPrefix(r.Results[0].Message.Text, "Not checked.") {
		t.Errorf("exit %d %s", code, out)
	}
	code, out, errs := call("check", good, "--sarif", "-")
	if strings.Contains(out, filepath.Dir(good)) || !strings.Contains(errs, "outside this folder") || code != 0 {
		t.Errorf("a file outside the folder: exit %d %s", code, errs)
	}
	if code, _, errs = call("check", good, "--sarif", "r.json"); code != 2 || !strings.Contains(errs, "already exists") {
		t.Errorf("replaced a file: exit %d %s", code, errs)
	}
	if code, out, _ = call("check", good, "--sarif", "-", "--json"); code != 2 || out != "" {
		t.Error("two reports printed into one")
	}
	if code, out, _ = call("check", good, "--sarif", "new.sarif", "--json"); code != 0 || !json.Valid([]byte(out)) {
		t.Error("a saved SARIF file must not disturb --json")
	}
}

func TestSARIFLeavesOutTheLeastAndSaysSo(t *testing.T) {
	many := make([]any, 26_000)
	for i := range many {
		many[i] = map[string]any{"fullUrl": fmt.Sprintf("https://example.org/Patient/%d", i), "resource": map[string]any{"resourceType": "Patient", "birthDate": "1990"}}
	}
	many[25_999].(map[string]any)["resource"].(map[string]any)["birthDate"] = "2031-01-01"
	p := write(t, map[string]any{"resourceType": "Bundle", "type": "collection", "entry": many})
	t.Chdir(filepath.Dir(p))
	_, out, errs := call("check", "r.json", "--sarif", "-")
	r := readSARIF(t, out).Runs[0]
	if len(r.Results) != 25_000 || r.Results[0].RuleID != "NG-DATE-001" || len(r.Invocations[0].ToolExecutionNotifications) != 1 || !strings.Contains(errs, "Left out:") {
		t.Errorf("%d results, first %s, %s", len(r.Results), r.Results[0].RuleID, errs)
	}
}

func TestACopyMadeByGoInstallNamesItsRelease(t *testing.T) {
	for _, c := range []struct{ set, module, want string }{
		{"1.1.0-dev", "v1.1.0", "1.1.0"},
		{"1.1.0-dev", "v1.2.0-rc.1", "1.2.0-rc.1"},
		{"1.1.0-dev", "(devel)", "1.1.0-dev"},
		{"1.1.0-dev", "", "1.1.0-dev"},
		{"1.1.0-dev", "v1.1.0+dirty", "1.1.0-dev"},
		{"1.1.0-dev", "v1.1.1-0.20261230201357-cd5e4c7aaaaa", "1.1.0-dev"},
		{"1.1.0-dev", "v1.2.0-rc.1.0.20261230201357-cd5e4c7aaaaa", "1.1.0-dev"},
		{"1.0.0", "v1.1.0", "1.0.0"},
	} {
		if got := named(c.set, c.module); got != c.want {
			t.Errorf("%s built as %q is called %s, want %s", c.set, c.module, got, c.want)
		}
	}
}
