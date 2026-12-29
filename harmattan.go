// Package harmattan checks health records against FHIR R4 and real Nigerian situations.
//
// It runs inside your program: it opens no network connection, writes no file and keeps no record.
// Answers name the part of a record that is wrong, in the standard's own words, and never repeat what the
// record says. A field the standard does not have is found by its line, not by its name.
//
// Only Accept and Flag are usable. NotChecked and errors are never a pass. No answer is a government
// certificate, and use invented patients only.
package harmattan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/layer"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/privacy"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Answer is what a rule, a record or a whole report comes to.
type Answer string

const (
	Accept     Answer = "accept"      // it met the FHIR standard and the Nigerian rules
	Flag       Answer = "flag"        // usable, with something to follow up
	Reject     Answer = "reject"      // certainly wrong
	NotChecked Answer = "not_checked" // could not be fully checked, which is never a pass
)

// Usable is true for Accept and Flag only.
func (a Answer) Usable() bool { return a == Accept || a == Flag }

// Options change how a Checker is made. The zero value uses the national and vaccine rules.
type Options struct {
	// Packs are programme or state rule packs, each the content of one file. See docs/rule-packs.md.
	Packs [][]byte
	// RulesID, when set, makes New fail unless exactly these rules are in use.
	RulesID string
}

// Checker holds the loaded rules. It is safe to use from many goroutines at once.
type Checker struct{ e *engine.Engine }

// New loads the health standard and the rules. This takes a few seconds, so make one Checker and keep it.
func New(o Options) (*Checker, error) {
	var layers []layer.Layer
	for i, raw := range o.Packs {
		l, err := layer.Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("rule pack %d: %w", i+1, err)
		}
		layers = append(layers, l)
	}
	e, err := engine.Load(layers...)
	if err != nil {
		return nil, err
	}
	if id := e.Pack.ID(); o.RulesID != "" && o.RulesID != id {
		return nil, fmt.Errorf("the rules in use are %s, not the ones asked for", id)
	}
	return &Checker{e}, nil
}

// Rule explains one check in plain words.
type Rule struct {
	Code       string `json:"code"`
	Title      string `json:"title"`
	Answer     Answer `json:"answer"`
	Why        string `json:"why"`
	Fix        string `json:"fix"`
	Source     string `json:"source"`
	Date       string `json:"date"`                 // when the rule last changed
	Review     string `json:"review"`               // awaiting_clinician, not_needed or reviewed
	ReviewedBy string `json:"reviewedBy,omitempty"` // as the pack claims; Harmattan cannot verify it
	From       string `json:"from,omitempty"`       // the added pack that set this rule
}

// Finding is one rule that spoke about one record.
type Finding struct {
	Rule
	Where  string `json:"where"`            // the part it is about, such as birthDate, in the standard's own words
	Path   string `json:"path,omitempty"`   // the exact place when there can be several, such as identifier[1].value
	Detail string `json:"detail,omitempty"` // more help, never the record's own words
}

// Result is the answer for one record.
type Result struct {
	Record   string    `json:"record"` // its place in what you gave, such as "record, entry 2"
	Kind     string    `json:"kind"`
	Answer   Answer    `json:"answer"`
	Findings []Finding `json:"findings"`
}

// Report is the outcome of one check.
type Report struct {
	Answer   Answer   `json:"answer"` // the worst answer any record got
	Results  []Result `json:"results"`
	Packs    string   `json:"packs"`
	RulesID  string   `json:"rulesId"`
	Standard string   `json:"standard"`
	AsOf     string   `json:"asOf"`
	Warning  string   `json:"warning,omitempty"` // set when the records may be about real people; show it to a person
	Notice   string   `json:"notice"`
}

// Input is what to check.
type Input struct {
	// JSON holds one record, one bundle, or many records one after another. The most is 20 MB.
	JSON []byte
	// AsOf is the day to check as of. Leave it empty for now.
	AsOf time.Time
}

// Check answers for every record. An error means nothing was checked.
func (c *Checker) Check(ctx context.Context, in Input) (Report, error) {
	if c == nil || c.e == nil {
		return Report{}, errors.New("make a Checker with harmattan.New")
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	b := intake.Batch{Invented: true}
	if err := b.Add("record", in.JSON); err != nil {
		return Report{}, err
	}
	now := in.AsOf
	if now.IsZero() {
		now = time.Now()
	}
	results := c.e.Check(ctx, b, now)
	if err := ctx.Err(); err != nil {
		return Report{}, err // a part-finished check is not an answer
	}
	if len(results) == 0 {
		return Report{}, errors.New("there was no record to check")
	}
	r := report.New("", c.e.Pack, now.Format(time.DateOnly), results)
	out := Report{Answer: Answer(r.Answer()), Packs: r.Pack, RulesID: r.RulesID, Standard: r.Standard, AsOf: r.AsOf, Warning: privacy.Check(b.Records).Warning(), Notice: r.Notice}
	for _, x := range results {
		one := Result{Record: x.Record, Kind: x.Kind, Answer: Answer(x.Answer), Findings: []Finding{}}
		for _, f := range x.Findings {
			one.Findings = append(one.Findings, Finding{Rule: public(f.Rule), Where: f.Where, Path: f.At, Detail: f.Detail})
		}
		out.Results = append(out.Results, one)
	}
	return out, nil
}

// Rules lists every rule in use: the Nigerian ones, any from added packs, then the FHIR ones.
func (c *Checker) Rules() []Rule {
	var out []Rule
	for _, r := range rules.Save(c.e.Pack, c.e.FHIR()).Rules {
		out = append(out, public(r))
	}
	return out
}

// RulesID names the exact rules in use. Keep it to repeat a result later.
func (c *Checker) RulesID() string { return c.e.Pack.ID() }

func public(r rules.Rule) Rule {
	return Rule{r.Code, r.Title, Answer(r.Answer), r.Why, r.Fix, r.Source, r.Date, r.Review, r.ReviewedBy, r.From}
}

// Situation is one Nigerian situation, with invented patients.
type Situation struct {
	Code   string          `json:"code"`
	Title  string          `json:"title"`
	Expect Answer          `json:"expect"`
	AsOf   time.Time       `json:"asOf"` // the day it is set on; pass it to Check
	JSON   json.RawMessage `json:"record"`
}

// Situations gives every built-in situation, to try on your own software.
func Situations() ([]Situation, error) {
	var out []Situation
	for _, s := range patients.Situations() {
		raw, err := json.Marshal(s.Document())
		if err != nil {
			return nil, err
		}
		out = append(out, Situation{s.Code, s.Title, Answer(s.Expect), patients.AsOf, raw})
	}
	return out, nil
}

// MostPatients is the most InventPatients makes at once.
const MostPatients = 10_000

// InventPatients makes a bundle of n ordinary children, each with one dose. The same seed gives the
// same children. Check them as of the day in Situation.AsOf or later.
func InventPatients(n int, seed uint64) (json.RawMessage, error) {
	if n < 1 || n > MostPatients {
		return nil, fmt.Errorf("ask for 1 to %d patients", MostPatients)
	}
	return patients.Bundle(n, seed)
}
