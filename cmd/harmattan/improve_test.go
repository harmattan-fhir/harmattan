package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests must never count towards the usage of whoever runs them.
func TestMain(m *testing.M) {
	os.Setenv("HARMATTAN_COUNTS", "off")
	os.Exit(m.Run())
}

func TestImprove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HARMATTAN_COUNTS", "")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "conf"))
	bad := write(t, map[string]any{"resourceType": "Patient", "birthDate": "2031-01-01"})
	for i, want := range []bool{true, false} {
		if _, _, errs := call("check", bad); strings.Contains(errs, "Nothing is sent. See it with") != want {
			t.Errorf("run %d: %s", i, errs)
		}
	}
	if code, out, _ := call("improve"); code != 0 || !strings.Contains(out, "NG-DATE-001 reject") || strings.Contains(out, filepath.Base(filepath.Dir(bad))+"/r.json") {
		t.Errorf("%d %s", code, out)
	}
	if code, out, _ := call("improve", "show", "--json"); code != 0 || !strings.Contains(out, `"check": 2`) {
		t.Errorf("%d %s", code, out)
	}
	for _, c := range [][2]string{{"clear", "Every count is gone"}, {"show", "Nothing has been counted"}, {"off", "Counting is off"}, {"show", "nothing is kept"}, {"on", "Counting is on"}} {
		if code, out, errs := call("improve", c[0]); code != 0 || !strings.Contains(out, c[1]) {
			t.Errorf("improve %s: %d %s%s", c[0], code, out, errs)
		}
	}
	if code, _, _ := call("improve", "sell"); code != 2 {
		t.Error("improve took a word it does not know")
	}
}

func TestLooksReal(t *testing.T) {
	real := write(t, map[string]any{"resourceType": "Patient", "birthDate": "1988-05-02", "name": []any{map[string]any{"family": "ZZA", "given": []any{"ZZB"}}}, "telecom": []any{map[string]any{"value": "08035927461"}}})
	code, out, errs := call("check", real, "--github")
	if code == 2 || !strings.Contains(errs, "WARNING: This may be real patient data") || !strings.Contains(out, "::warning title=Harmattan::This may be real") || strings.Contains(out+errs, "ZZ") || strings.Contains(out+errs, "5927461") {
		t.Errorf("%d %s %s", code, out, errs)
	}
	if code, out, errs := call("check", real, "--stop-if-real"); code != 2 || out != "" || !strings.Contains(errs, "Nothing was checked") {
		t.Errorf("%d %s %s", code, out, errs)
	}
}

func TestWrongRule(t *testing.T) {
	code, example, errs := call("wrong", "NG-PHONE-001", "--start")
	if code != 0 {
		t.Fatal(errs)
	}
	dir := t.TempDir()
	file, to := filepath.Join(dir, "e.json"), filepath.Join(dir, "report.md")
	if err := os.WriteFile(file, []byte(example), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"wrong", "NG-PHONE-001", "--example", file, "--expect", "accept", "--because", "It is common here."}
	if code, out, errs := call(args...); code != 0 || !strings.Contains(out, "# NG-PHONE-001 may be wrong") || !strings.Contains(errs, "Nothing was sent") {
		t.Errorf("%d %s %s", code, out, errs)
	}
	if code, _, errs := call(append(args, "--save", to)...); code != 0 || !strings.Contains(errs, "Saved to") {
		t.Errorf("%d %s", code, errs)
	}
	if code, _, _ := call(append(args, "--save", to)...); code != 2 {
		t.Error("wrote over a file")
	}
	for _, bad := range [][]string{{"wrong"}, {"wrong", "NG-PHONE-001"}, {"wrong", "none", "--start"}, {"wrong", "NG-PHONE-001", "--example", "nowhere.json"}, {"wrong", "NG-PHONE-001", "--example", file, "--as-of", "soon"}} {
		if code, _, _ := call(bad...); code != 2 {
			t.Errorf("%v: %d", bad, code)
		}
	}
}

// A rule from a pack is not Harmattan's, and the next command finds it only when it names the pack too.
func TestAPackRuleLeadsToItsOwner(t *testing.T) {
	pack := []string{"--pack", "../../packs/example/outreach.json"}
	if code, out, errs := call(append([]string{"explain", "EXA-PHONE-001"}, pack...)...); code != 0 || strings.Contains(out, "harmattan wrong") || !strings.Contains(out, "whoever gave you the pack") {
		t.Error(code, out, errs)
	}
	for _, args := range [][]string{{"wrong", "EXA-PHONE-001", "--start"}, {"wrong", "EXA-PHONE-001"}} {
		if _, _, errs := call(append(args, pack...)...); !strings.Contains(errs, "same --pack") {
			t.Error(args, errs)
		}
	}
	if _, _, errs := call("wrong", "NG-PHONE-001", "--start"); strings.Contains(errs, "--pack") {
		t.Error(errs)
	}
}
