package report

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

var colour = regexp.MustCompile("\x1b\\[[0-9;]*m")

// On a terminal every line fits 80 columns, and a long one goes on under its own column. A file keeps lines whole.
func TestTextFitsATerminal(t *testing.T) {
	long := "records/unnamed-baby.json, name: Nigeria's draft guide would refuse this record; the FHIR standard allows it."
	r := Report{Standard: strings.Repeat("a health standard ", 12), Pack: "ng 0.1.0", RulesID: "abc", Notice: "A practice check.", Causes: []Cause{{Rule: rules.Rule{Answer: rules.Flag, Code: "NG-NAME-001", Title: "The baby has no name yet, so this title is long enough to need a second line", Why: "w", Fix: "f"}, Count: 1, Seen: []string{long}}}}
	var seen, file bytes.Buffer
	r.Text(&seen, true)
	r.Text(&file, false)
	plain := colour.ReplaceAllString(seen.String(), "")
	for _, line := range strings.Split(plain, "\n") {
		if utf8.RuneCountInString(line) > 80 {
			t.Error("too long for a terminal:", line)
		}
	}
	if !strings.Contains(plain, "\n         this record;") && !strings.Contains(plain, "\n         refuse this record;") {
		t.Error("the place does not go on under its own column:\n" + plain)
	}
	if !strings.Contains(file.String(), long) || strings.Contains(file.String(), "\x1b") {
		t.Error("a file must keep the line whole and plain:\n" + file.String())
	}
}
