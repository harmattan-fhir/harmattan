// Package layer adds programme and state rule packs on top of Nigeria's national rules.
// A layer is a data file. It may add rules or change an answer, and can never switch a check off.
package layer

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gofhir/fhirpath"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Most is the largest layer file, in bytes.
const Most = 1 << 20

const (
	slow      = 250 * time.Millisecond // the longest one check may take on one record
	mostRules = 200
	mostCheck = 2000 // characters
	mostText  = 600
	national  = "ng-national"
)

// Layer is one programme's or state's pack.
type Layer struct {
	Name    string            `json:"pack"`
	Version string            `json:"version"`
	Level   string            `json:"layer"` // programme or state
	Needs   map[string]string `json:"needs"` // the national pack it was written for
	Change  []Change          `json:"change"`
	Add     []Added           `json:"add"`

	raw []byte
}

// Change gives a national rule another answer.
type Change struct {
	Code      string       `json:"code"`
	Answer    rules.Answer `json:"answer"`
	Why       string       `json:"why"`
	Fix       string       `json:"fix"` // the old advice rarely suits a new answer
	Source    string       `json:"source"`
	Date      string       `json:"date"`
	Review    string       `json:"review"`
	By        string       `json:"reviewedBy"`
	Exception string       `json:"exception"` // why a gentler answer is safe
}

// Added is a new rule. Check is FHIRPath, and true means the record is fine.
type Added struct {
	rules.Rule
	Kind  string          `json:"kind"`
	Part  string          `json:"part"`
	Check string          `json:"check"`
	Good  json.RawMessage `json:"good"`
	Bad   json.RawMessage `json:"bad"`
}

var (
	nameForm    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,40}$`)
	versionForm = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)
	codeForm    = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,11}-[A-Z]{2,10}-[0-9]{3}$`)
	partForm    = regexp.MustCompile(`^[a-z][A-Za-z]{1,40}(\.[a-z][A-Za-z]{1,40}){0,5}$`)
	levels      = []string{"programme", "state"} // later speaks after earlier
	prints      = regexp.MustCompile(`\btrace\b\W*\(`)
	weight      = map[rules.Answer]int{rules.Flag: 1, rules.Reject: 2}
)

// Parse reads one layer. An unknown word in the file is an error, because it is probably a typing mistake.
func Parse(raw []byte) (Layer, error) {
	var l Layer
	if len(raw) > Most {
		return l, errors.New("the rule pack is over 1 MB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&l); err != nil {
		return l, fmt.Errorf("the rule pack cannot be read: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return l, errors.New("the rule pack has something after its end")
	}
	switch {
	case !nameForm.MatchString(l.Name):
		return l, errors.New("the rule pack needs a name in small letters, such as my-programme")
	case !versionForm.MatchString(l.Version):
		return l, fmt.Errorf("%s needs a version such as 1.0.0", l.Name)
	case !slices.Contains(levels, l.Level):
		return l, fmt.Errorf(`%s needs "layer": "programme" or "state"`, l.Name)
	case len(l.Change)+len(l.Add) == 0:
		return l, fmt.Errorf("%s changes nothing", l.Name)
	case len(l.Change)+len(l.Add) > mostRules:
		return l, fmt.Errorf("%s has more than %d rules", l.Name, mostRules)
	}
	for _, c := range l.Change {
		if !plain(c.Why, c.Fix, c.Source, c.By, c.Exception) {
			return l, fmt.Errorf("%s, rule %s: text must be under %d characters, on one line, with no hidden characters", l.Name, clean(c.Code), mostText)
		}
	}
	for _, a := range l.Add {
		if !plain(a.Title, a.Why, a.Fix, a.Source, a.ReviewedBy) {
			return l, fmt.Errorf("%s, rule %s: text must be under %d characters, on one line, with no hidden characters", l.Name, clean(a.Code), mostText)
		}
		if a.From != "" {
			return l, fmt.Errorf("%s, rule %s: leave out from; Harmattan fills it in", l.Name, clean(a.Code))
		}
	}
	l.raw = raw
	return l, nil
}

// Apply returns a new pack with the layers on top: programmes first, then states, whatever order they came in.
func Apply(base *rules.Pack, layers []Layer, fields fhirpath.Model) (*rules.Pack, error) {
	layers = slices.Clone(layers)
	slices.SortStableFunc(layers, func(a, b Layer) int {
		return cmp.Or(cmp.Compare(slices.Index(levels, a.Level), slices.Index(levels, b.Level)), cmp.Compare(a.Name, b.Name))
	})
	p, by := base.Copy(), map[string]Layer{}
	for _, l := range layers {
		if _, dup := p.Have[l.Name]; dup {
			return nil, fmt.Errorf("there are two packs called %s", l.Name)
		}
		if l.Needs[national] == "" {
			return nil, fmt.Errorf(`%s must say which national rules it was written for: "needs": {"%s": "%s"}`, l.Name, national, p.Have[national])
		}
		if err := p.Meets(l.Name, l.Needs); err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, c := range l.Change {
			if seen[c.Code] {
				return nil, fmt.Errorf("%s changes %s twice", l.Name, c.Code)
			}
			seen[c.Code] = true
			old, ok := p.Find(c.Code)
			switch {
			case !ok || old.Code != c.Code:
				return nil, fmt.Errorf("%s changes %s, which is not a rule it can change", l.Name, clean(c.Code))
			case l.Needs[p.Owner[c.Code]] == "":
				return nil, fmt.Errorf("%s changes %s, so it must name %s in needs", l.Name, c.Code, p.Owner[c.Code])
			case weight[old.Answer] == 0:
				return nil, fmt.Errorf("%s cannot change %s: what nobody checked is never a pass", l.Name, c.Code)
			case weight[c.Answer] == 0:
				return nil, fmt.Errorf("%s must answer flag or reject for %s", l.Name, c.Code)
			case c.Why == "" || c.Fix == "" || c.Source == "":
				return nil, fmt.Errorf("%s must give a why, a fix and a source for changing %s", l.Name, c.Code)
			}
			if other, ok := by[c.Code]; ok && other.Level == l.Level && old.Answer != c.Answer {
				return nil, fmt.Errorf("%s and %s disagree about %s. %s says %s (%s). %s says %s (%s)", other.Name, l.Name, c.Code, other.Name, old.Answer, old.Source, l.Name, c.Answer, c.Source)
			}
			if weight[c.Answer] < weight[old.Answer] && c.Exception == "" {
				return nil, fmt.Errorf(`%s makes %s gentler, so it needs an "exception" that says why this is safe`, l.Name, c.Code)
			}
			by[c.Code] = l
			old.Answer, old.Why, old.Fix, old.Source, old.Date, old.Review, old.ReviewedBy, old.From = c.Answer, c.Why, c.Fix, c.Source, c.Date, c.Review, c.By, l.Name+" "+l.Version
			if c.Exception != "" {
				old.Why += " " + c.Exception
			}
			p.Put(old)
		}
		for _, a := range l.Add {
			extra, err := a.extra(l, fields)
			if err != nil {
				return nil, err
			}
			if _, dup := p.Find(a.Code); dup {
				return nil, fmt.Errorf("%s adds %s, which already exists", l.Name, a.Code)
			}
			a.From = l.Name + " " + l.Version
			p.Put(a.Rule)
			p.Owner[a.Code] = l.Name
			p.Extra = append(p.Extra, extra)
		}
		p.Name(l.Name, l.Version)
		p.Stack(l.raw)
	}
	return p, p.Ready()
}

func (a Added) extra(l Layer, fields fhirpath.Model) (rules.Extra, error) {
	x := rules.Extra{Code: a.Code, Kind: a.Kind, Part: a.Part}
	fail := func(say string) (rules.Extra, error) {
		return x, fmt.Errorf("%s, rule %s: %s", l.Name, clean(a.Code), say)
	}
	switch {
	case !codeForm.MatchString(a.Code) || strings.HasPrefix(a.Code, "NG-") || strings.HasPrefix(a.Code, "FHIR-"):
		return fail("use a code such as ABC-PHONE-001. NG and FHIR are taken")
	case !rules.Covers(a.Kind):
		return fail(`"kind" must be one of ` + strings.Join(rules.Kinds, ", "))
	case !partForm.MatchString(a.Part):
		return fail(`"part" must name the part it is about, such as telecom`)
	case weight[a.Answer] == 0:
		return fail("answer flag or reject")
	case len(a.Check) > mostCheck:
		return fail(fmt.Sprintf("the check is over %d characters", mostCheck))
	case prints.MatchString(a.Check):
		return fail("trace is not allowed, because it exists to print what it reads")
	}
	e, err := fhirpath.Compile(a.Check)
	if err != nil {
		return fail("the check is not valid FHIRPath")
	}
	// The part and the check must name real fields, or the rule would refuse everyone in silence.
	where, err := fhirpath.Compile(a.Part)
	if err != nil || where.Analyze(fields, a.Kind) != nil {
		return fail(fmt.Sprintf("FHIR has no part called %s in %s", a.Part, a.Kind))
	}
	if err := e.Analyze(fields, a.Kind); err != nil {
		why := ""
		if bad, ok := errors.AsType[*fhirpath.AnalysisError](err); ok {
			why = ": " + bad.Reason
		}
		return fail("the check names a field that FHIR does not have, or uses one wrongly" + why)
	}
	x.Fine = func(raw []byte, now time.Time) (ok bool, err error) {
		defer func() { // a library fault must not take the program down
			if recover() != nil {
				ok, err = false, errors.New("the check broke")
			}
		}()
		doc, err := fhirpath.NewDocument(raw)
		if err != nil {
			return false, err
		}
		got, err := doc.EvaluateWithOptions(e, fhirpath.WithNow(now), fhirpath.WithTimeout(slow), fhirpath.WithMaxDepth(20), func(o *fhirpath.EvalOptions) { o.Model = fields })
		if err != nil {
			return false, err
		}
		if got.Empty() { // as in FHIR's own rules, nothing found means not met
			return false, nil
		}
		return got.ToBoolean()
	}
	// The two examples show that the rule does what its author means.
	for _, t := range []struct {
		name string
		raw  []byte
		want bool
	}{{"good", a.Good, true}, {"bad", a.Bad, false}} {
		var r struct {
			Kind string `json:"resourceType"`
		}
		if json.Unmarshal(t.raw, &r) != nil || r.Kind != a.Kind {
			return fail(fmt.Sprintf("give a %q example, an invented %s", t.name, a.Kind))
		}
		ok, err := x.Fine(t.raw, time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
		if err != nil {
			return fail(fmt.Sprintf("the check does not work on the %s example. It must come to true or false", t.name))
		}
		if ok != t.want {
			return fail(fmt.Sprintf("the check gives the wrong answer for the %s example", t.name))
		}
	}
	return x, nil
}

// plain refuses text that could upset a screen or hide something.
func plain(all ...string) bool {
	for _, s := range all {
		if len(s) > mostText || strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
			return false
		}
	}
	return true
}

// clean keeps odd text from a file out of messages.
func clean(s string) string {
	if codeForm.MatchString(s) {
		return s
	}
	return "with an odd code"
}
