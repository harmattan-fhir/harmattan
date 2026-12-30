// Package feedback writes up a rule that looks wrong, for a person to read and send themself.
// It takes invented examples only, and sends nothing.
package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/issues"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/privacy"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Limits keep a write-up small enough to paste into an issue.
const (
	MostExample = 40_000
	MostWords   = 2_000
)

// Input is what the person says.
type Input struct {
	Code    string          `json:"code"`
	Expect  string          `json:"expect"` // accept, flag or reject
	Because string          `json:"because"`
	Example json.RawMessage `json:"example"`
}

// Output is the write-up.
type Output struct {
	Form  string       `json:"form,omitempty"` // where to post it; empty for a rule Harmattan did not write
	Title string       `json:"title"`
	Text  string       `json:"text"` // Markdown
	Spoke bool         `json:"spoke"`
	Got   rules.Answer `json:"got"`
}

// Start gives an invented example that makes the rule speak, to change until it shows the problem.
func Start(e *engine.Engine, code string) (any, error) {
	r, err := find(e, code)
	if err != nil {
		return nil, err
	}
	all := patients.Situations()
	for _, s := range all {
		if slices.Contains(s.Rules, r.Code) {
			return s.Document(), nil
		}
	}
	return all[0].Document(), nil
}

func find(e *engine.Engine, code string) (rules.Rule, error) {
	if r, ok := e.Pack.Find(code); ok {
		return r, nil
	}
	if r, ok := e.FHIR().Find(code); ok {
		return r, nil
	}
	return rules.Rule{}, errors.New("there is no rule with that code. See them all with harmattan rules")
}

// Write checks the example and writes the report.
func Write(ctx context.Context, version string, e *engine.Engine, in Input, now time.Time) (Output, error) {
	var out Output
	r, err := find(e, in.Code)
	if err != nil {
		return out, err
	}
	if !slices.Contains([]string{"accept", "flag", "reject"}, in.Expect) {
		return out, errors.New("say what the answer should be: accept, flag or reject")
	}
	because := strings.TrimSpace(in.Because)
	switch {
	case because == "":
		return out, errors.New("say why the answer is wrong, in a sentence or two")
	case !utf8.ValidString(because) || len(because) > MostWords:
		return out, errors.New("keep the reason under 2,000 letters")
	case privacy.Text(because):
		return out, errors.New("the reason holds what looks like a real phone number, ID or email address; take it out")
	case len(in.Example) == 0:
		return out, errors.New("add an invented example that shows the problem")
	case len(in.Example) > MostExample:
		return out, errors.New("the example is too long to share; cut it to one or two records")
	}
	b := intake.Batch{Invented: true}
	if err := b.Add("example", in.Example); err != nil {
		return out, err
	}
	if len(b.Docs) != 1 {
		return out, errors.New("give one record, or one bundle")
	}
	if !b.Invented {
		return out, errors.New("the example is not marked as invented, so it cannot go in a report. Never use a real person's record. Make one up, and put HL7's test label, HTEST, in its meta.security")
	}
	// The mark is only a promise, so look again as if it were not there.
	if l := privacy.Strict(b.Records); l.Found() || privacy.Text(string(in.Example)) {
		return out, errors.New("the example is marked as invented but looks like a real person. Use made-up details, such as phone 08000000101 and national ID 00001234567")
	}
	results := e.Check(ctx, b, now)
	if ctx.Err() != nil {
		return out, errors.New("the check was stopped")
	}
	rep := report.New(version, e.Pack, now.Format(time.DateOnly), results)
	var codes []string
	for _, c := range rep.Causes {
		codes = append(codes, c.Code)
		out.Spoke = out.Spoke || c.Code == r.Code
	}
	out.Got = rep.Answer()
	var tidy bytes.Buffer
	if err := json.Indent(&tidy, bytes.TrimSpace(bytes.TrimPrefix(in.Example, []byte("\xef\xbb\xbf"))), "", "  "); err != nil {
		return out, errors.New("the example is not valid JSON")
	}
	spoke := "yes"
	if !out.Spoke {
		spoke = "no"
	}
	said := "none"
	if len(codes) > 0 {
		said = strings.Join(codes, ", ")
	}
	out.Title = r.Code + " may be wrong: expected " + in.Expect
	var w strings.Builder
	fmt.Fprintf(&w, "# %s\n\n", out.Title)
	fmt.Fprintf(&w, "**Rule:** %s, %s\n**Expected answer:** %s\n**Harmattan's answer:** %s\n**Did this rule speak:** %s\n**Every rule that spoke:** %s\n\n", r.Code, r.Title, in.Expect, out.Got, spoke, said)
	fence := strings.Repeat("`", max(3, longest(because, '`')+1))
	fmt.Fprintf(&w, "## Why it looks wrong\n%stext\n%s\n%s\n\n", fence, because, fence)
	fence = strings.Repeat("`", max(3, longest(tidy.String(), '`')+1))
	fmt.Fprintf(&w, "## Invented example\n%sjson\n%s\n%s\n\n", fence, tidy.String(), fence)
	fmt.Fprintf(&w, "## Versions\n- %s\n- Rules: %s, id %s\n- Checked as of %s\n", rep.Tool, rep.Pack, rep.RulesID, rep.AsOf)
	if r.From != "" {
		fmt.Fprintf(&w, "- This rule was set by %s, not by Harmattan. Send this to whoever publishes that pack.\n", r.From)
	}
	if r.From == "" {
		out.Form = issues.Rule(issues.Project, r.Code)
	}
	out.Text = w.String()
	return out, nil
}

func longest(s string, c rune) (best int) {
	run := 0
	for _, r := range s {
		if r == c {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return best
}
