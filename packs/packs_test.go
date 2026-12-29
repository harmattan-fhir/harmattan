package packs

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The weekly check compares the national guides with seen.txt, so the edition built in here must be on it.
func TestTheEditionWeHoldWasSeen(t *testing.T) {
	seen, err := os.ReadFile("ng/seen.txt")
	if err != nil {
		t.Fatal(err)
	}
	how, err := os.ReadFile("ng/core.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^COMMIT = "([0-9a-f]{40})"`).FindSubmatch(how)
	if m == nil || !strings.Contains(string(seen), " published "+string(m[1])+"\n") {
		t.Error("ng/seen.txt does not name the commit that ng/core.py builds from")
	}
	line := regexp.MustCompile(`^[\w.-]+/[\w.-]+ [\w./-]+ [0-9a-f]{40}$`)
	for l := range strings.Lines(string(seen)) {
		if l = strings.TrimSpace(l); l != "" && l[0] != '#' && !line.MatchString(l) {
			t.Errorf("ng/seen.txt: %q is not a repository, a branch and a commit", l)
		}
	}
}

// The README counts our rules by area, so a new rule must be added to its table.
func TestTheReadmeCountsOurRules(t *testing.T) {
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	count, all := map[string]int{}, 0
	for _, pack := range []string{"ng", "ng-immunisation", "ng-medicines", "ng-insurance", "ng-codes"} {
		raw, err := os.ReadFile(pack + "/rules.json")
		if err != nil {
			t.Fatal(err)
		}
		var p struct{ Rules []struct{ Code string } }
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatal(err)
		}
		for _, r := range p.Rules {
			count[strings.Split(r.Code, "-")[1]]++
			all++
		}
	}
	total := fmt.Sprintf("against %d Nigerian rules", all)
	for area, n := range map[string]int{
		"Identity, names and phones": count["ID"] + count["NAME"] + count["PHONE"], "Dates": count["DATE"], "Places": count["PLACE"],
		"Vaccines": count["VAX"], "Medicines": count["MED"], "Insurance claims": count["INS"], "Diagnosis and lab codes": count["DIAG"] + count["LAB"],
	} {
		if !regexp.MustCompile(fmt.Sprintf(`(?m)^\| \[%s\]\([^)]+\) \| %d \|`, area, n)).Match(readme) {
			t.Errorf("the README's table does not say that %s has %d rules", area, n)
		}
		all -= n
	}
	if all != count["KIND"] || !strings.Contains(string(readme), total) {
		t.Errorf("the README does not say %q, or its table leaves out %d rules", total, all-count["KIND"])
	}
}
