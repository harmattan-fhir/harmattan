package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/ready"
	"github.com/harmattan-fhir/harmattan/packs"
)

// saved writes the JSON a command printed to a file.
func saved(t *testing.T, args ...string) string {
	t.Helper()
	_, out, errs := call(args...)
	p := filepath.Join(t.TempDir(), "saved.json")
	if !json.Valid([]byte(out)) {
		t.Fatalf("%v printed no JSON: %s", args, errs)
	}
	if err := os.WriteFile(p, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReady(t *testing.T) {
	good := write(t, map[string]any{"resourceType": "Patient", "gender": "male"})
	bad := write(t, map[string]any{"resourceType": "Patient", "gender": "ZqMark"})
	if code, out, _ := call("ready"); code != passed || !strings.Contains(out, "COMING") || !strings.Contains(out, "0 shown") {
		t.Errorf("with no reports: %d %s", code, out)
	}
	if code, out, _ := call("ready", saved(t, "check", good, "--json"), "--as-of", "2026-12-29"); code != passed || !strings.Contains(out, "1 January 2027") {
		t.Errorf("a good record: %d %s", code, out)
	}
	page := filepath.Join(t.TempDir(), "ready.html")
	code, out, _ := call("ready", saved(t, "check", bad, "--json"), "--json", "--html", page)
	var r ready.Report
	if err := json.Unmarshal([]byte(out), &r); err != nil || code != problems || r.Totals.Failed == 0 || strings.Contains(out, "ZqMark") {
		t.Errorf("a bad record: %d %v %s", code, err, out)
	}
	if raw, err := os.ReadFile(page); err != nil || !strings.Contains(string(raw), "Records are valid FHIR R4") {
		t.Error("the page was not saved", err)
	}
	for _, args := range [][]string{{"ready", bad}, {"ready", "none.json"}, {"ready", "--as-of", "soon"}} {
		code, _, errs := call(args...)
		if code != unable || strings.Contains(errs, "ZqMark") {
			t.Errorf("%v: %d %s", args, code, errs)
		}
	}
	if _, _, errs := call("ready", saved(t, "check", good, "--json"), bad); !strings.Contains(errs, filepath.Base(bad)) {
		t.Errorf("it does not say which file: %s", errs)
	}
}

// The page must list every requirement the data holds, in the same words.
func TestReadinessPage(t *testing.T) {
	raw, err := os.ReadFile("../../docs/readiness.md")
	if err != nil {
		t.Fatal(err)
	}
	l, err := ready.Load(packs.Requirements)
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	for _, r := range l.Requirements {
		if !strings.Contains(page, "| `"+r.Code+"` | "+r.Title+" |") {
			t.Errorf("docs/readiness.md needs: %s %s", r.Code, r.Title)
		}
	}
	if n := strings.Count(page, "| `REQ-"); n != len(l.Requirements) {
		t.Errorf("the page lists %d requirements, the data %d", n, len(l.Requirements))
	}
	for _, s := range l.Sources {
		if !strings.Contains(page, "]("+s.Link+")") {
			t.Errorf("docs/readiness.md does not link to %s", s.Title)
		}
	}
}

func TestKnown(t *testing.T) {
	dir := t.TempDir()
	put := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("old.json", `{"resourceType":"Patient","gender":"nonsense"}`)
	known := saved(t, "check", dir, "--json")
	if code, out, errs := call("check", dir, "--known", known); code != passed || !strings.HasPrefix(out, "0 new problems.") || !strings.Contains(out, " known.") || !strings.Contains(out, "1 reject") {
		t.Errorf("nothing new: %d %s%s", code, out, errs)
	}
	put("new.json", `{"resourceType":"Patient","gender":"female","birthDate":"2031-01-01"}`)
	xml := filepath.Join(t.TempDir(), "r.xml")
	code, out, _ := call("check", dir, "--known", known, "--github", "--junit", xml)
	if code != problems || !strings.Contains(out, "1 new problem.") || !strings.Contains(out, "::error file=") || strings.Contains(out, "FHIR-005") {
		t.Errorf("one new: %d %s", code, out)
	}
	if raw, _ := os.ReadFile(xml); !strings.Contains(string(raw), `failures="1"`) || !strings.Contains(string(raw), "known") {
		t.Errorf("junit: %s", raw)
	}
	// The saved report stays whole, so it can be the next known file.
	if code, out, errs := call("check", dir, "--known", known, "--json"); code != problems || strings.Count(out, `"FHIR-005"`) == 0 || !strings.Contains(errs, "1 new problem.") {
		t.Errorf("json: %d %s", code, errs)
	}
	put("new.json", `{"resourceType":"Encounter","status":"planned","class":{"code":"AMB"}}`)
	if code, out, _ := call("check", dir, "--known", saved(t, "check", dir, "--json")); code != unable {
		t.Errorf("a record that was never checked passed as known: %d %s", code, out)
	}
	system := write(t, map[string]any{"schemaVersion": 1, "tool": "harmattan t", "tests": []any{}})
	for _, p := range []string{system, filepath.Join(dir, "old.json"), "none.json"} {
		if code, _, errs := call("check", dir, "--known", p); code != unable {
			t.Errorf("%s taken as known: %d %s", p, code, errs)
		}
	}
}
