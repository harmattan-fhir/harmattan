package standard

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/harmattan-fhir/harmattan/packs"
)

// TestOfficialCases compares our accept or reject with the official HL7 checker's saved answers.
// Get the cases from github.com/FHIR/fhir-test-cases and set HL7_CASES to its validator folder.
// It covers the R4 JSON cases that need no extra guide, profile or setting.
func TestOfficialCases(t *testing.T) {
	root := os.Getenv("HL7_CASES")
	if root == "" {
		t.Skip("set HL7_CASES to run")
	}
	type suite struct {
		Version string
		Suites  []suite
		Tests   []map[string]any
	}
	var man struct{ Suites []suite }
	read(t, filepath.Join(root, "manifest.json"), &man)
	plainKeys := []string{"name", "file", "java", "description", "documentation", "explanation", "tags", "firely-sdk-current", "firely-sdk-wip", "brianpos", "version"}
	var cases []map[string]any
	total := 0
	var walk func(suite, string)
	walk = func(s suite, version string) {
		if s.Version != "" {
			version = s.Version
		}
		for _, c := range s.Tests {
			v, _ := c["version"].(string)
			if v == "" {
				v = version
			}
			if v != "4.0" {
				continue
			}
			total++
			simple := strings.HasSuffix(c["file"].(string), ".json")
			for k := range c {
				simple = simple && slices.Contains(plainKeys, k)
			}
			if _, ok := c["java"].(string); ok && simple {
				cases = append(cases, c)
			}
		}
		for _, x := range s.Suites {
			walk(x, version)
		}
	}
	for _, s := range man.Suites {
		walk(s, "")
	}
	c, err := New(Guide{"ng.gov.nphcda.immunization", "0.9.0", packs.NGGuide}, Guide{"ng.gov.digitalhealth.fhir-ig", "0.1.0", packs.NGCore})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	count, slots := map[string]int{}, make(chan struct{}, 8)
	var lines []string
	for _, x := range cases {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			file := x["file"].(string)
			raw, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				mu.Lock()
				count["file missing"]++
				mu.Unlock()
				return
			}
			var res struct {
				ResourceType string
			}
			_ = json.Unmarshal(raw, &res)
			var official struct {
				Issue []struct {
					Severity, Code string
					Details        struct{ Text string }
					Expression     []string
				}
			}
			read(t, filepath.Join(root, "outcomes", x["java"].(string)), &official)
			theirs, why := "accept", ""
			for _, i := range official.Issue {
				if i.Severity == "error" || i.Severity == "fatal" {
					theirs = "reject"
					why += " | " + i.Details.Text
				}
			}
			ours, codes := "accept", []string{}
			for _, i := range c.Check(context.Background(), raw) {
				codes = append(codes, i.Code)
				if i.Code == "FHIR-010" || i.Code == "FHIR-011" {
					if ours == "accept" {
						ours = "not checked"
					}
				} else if i.Code != "FHIR-012" {
					ours = "reject"
				}
			}
			if ours == "accept" && slices.Contains(codes, "FHIR-012") {
				ours = "flag"
			}
			mu.Lock()
			defer mu.Unlock()
			key := "official " + theirs + ", ours " + ours
			count[key]++
			if (theirs == "reject") != (ours == "reject") {
				if ours == "accept" && slices.Contains([]string{"Patient", "Immunization", "Bundle"}, res.ResourceType) {
					t.Errorf("the official checker refuses %s but we accept it", file)
				}
				if ours == "reject" {
					t.Errorf("the official checker accepts %s but we refuse it: %v", file, codes)
				}
				slices.Sort(codes)
				lines = append(lines, key+": "+file+" ["+res.ResourceType+"] "+strings.Join(slices.Compact(codes), ",")+why[:min(len(why), 260)])
			}
		})
	}
	wg.Wait()
	slices.Sort(lines)
	t.Logf("%d R4 cases in all, %d plain JSON cases compared: %v\n%s", total, len(cases), count, strings.Join(lines, "\n"))
}

func read(t *testing.T, path string, into any) {
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Error(err)
		return
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), into); err != nil {
		t.Errorf("%s: %v", path, err)
	}
}
