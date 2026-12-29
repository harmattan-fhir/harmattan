package ready

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Results. There is no score, because one number would hide what is missing.
const (
	Shown    = "shown"
	Failed   = "failed"
	Untested = "not_tested"
	Yours    = "yours" // only its maker can prove it
)

// Found is one rule that spoke against a requirement.
type Found struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Records int    `json:"records"`
}

// Item is one requirement and what the reports show about it.
type Item struct {
	Code        string   `json:"code"`
	Title       string   `json:"title"`
	Result      string   `json:"result"`
	Source      string   `json:"source"`
	Place       string   `json:"place"`
	Link        string   `json:"link"`
	Status      string   `json:"status"`
	How         string   `json:"how"`
	Records     int      `json:"records"`    // records that are evidence for it
	Unfinished  int      `json:"unfinished"` // those that could not be fully checked
	Found       []Found  `json:"found"`
	FailedTests []string `json:"failedTests"`
	Missing     []string `json:"missing"` // tests that did not run or could not tell
	// Attested means part of it rests on a person's word; Harmattan did not see it.
	Attested bool `json:"attested,omitempty"`
}

// Step is the one thing to do next.
type Step struct {
	Code string `json:"code,omitempty"` // the requirement, when it is about one
	Say  string `json:"say"`
	Run  string `json:"run,omitempty"`
}

// Coming is an official text that has not started yet.
type Coming struct {
	Source       string `json:"source"`
	Title        string `json:"title"`
	Owner        string `json:"owner"`
	Link         string `json:"link"`
	Status       string `json:"status"`
	From         string `json:"from,omitempty"`
	When         string `json:"when"`
	Note         string `json:"note,omitempty"`
	Reported     string `json:"reported,omitempty"`
	ReportedLink string `json:"reportedLink,omitempty"`
}

// Totals counts requirements by result.
type Totals struct {
	Shown    int `json:"shown"`
	Failed   int `json:"failed"`
	Untested int `json:"notTested"`
	Yours    int `json:"yours"`
}

// Report is the whole answer.
type Report struct {
	SchemaVersion int      `json:"schemaVersion"`
	Tool          string   `json:"tool"`
	Pack          string   `json:"pack"`
	RulesID       string   `json:"rulesId"`
	AsOf          string   `json:"asOf"`
	Read          string   `json:"sourcesRead"` // the day the sources were last checked
	Reports       int      `json:"reports"`
	Next          Step     `json:"next"`
	Totals        Totals   `json:"totals"`
	Items         []Item   `json:"requirements"`
	Coming        []Coming `json:"coming"`
	Limits        []string `json:"limits"`
	Notice        string   `json:"notice"`
}

// Code is the exit code: 1 when something failed, 2 when the reports showed nothing.
func (r Report) Code() int {
	switch {
	case r.Totals.Failed > 0:
		return 1
	case r.Reports > 0 && r.Totals.Shown == 0:
		return 2
	}
	return 0
}

// FileError says which report could not be used. At counts from 0.
type FileError struct {
	At  int
	Err error
}

func (e *FileError) Error() string { return fmt.Sprintf("report %d: %v", e.At+1, e.Err) }
func (e *FileError) Unwrap() error { return e.Err }

// record is what we keep of one checked record. Its name is used only to tell what is inside what.
type record struct {
	name, kind, guide string
	codes             []string
	unseen            []string
	refused           bool
	inside            bool // held in a record that names a national guide
}

type evidence struct {
	records []record
	tests   map[string]string // the worst result each test got
	word    map[string]bool   // tests passed on a person's word
	find    func(string) (rules.Rule, bool)
	sender  bool // the software only sends, so there is no system to test
}

// Judge compares saved reports with the list. Every file must come from this program's own rules.
func Judge(l List, p *rules.Pack, fhir rules.Set, version, asOf string, files ...[]byte) (Report, error) {
	r := Report{SchemaVersion: 1, Tool: "harmattan " + version, Pack: p.Title(), RulesID: p.ID(), AsOf: asOf, Read: l.Read, Reports: len(files),
		Items: []Item{}, Coming: coming(l, asOf), Notice: report.NotACertificate,
		Limits: []string{
			"This speaks only for the files and the test system it was given.",
			"Harmattan does not hold ICD-11, SNOMED CT or LOINC. It sees that a code names one of them, not that the code is right.",
		}}
	ev := evidence{tests: map[string]string{}, word: map[string]bool{}, find: func(code string) (rules.Rule, bool) {
		if x, ok := p.Find(code); ok {
			return x, true
		}
		return fhir.Find(code)
	}}
	for i, raw := range files {
		if err := ev.read(raw, p.ID()); err != nil {
			return Report{}, &FileError{i, err}
		}
	}
	for _, q := range l.Requirements {
		s, _ := l.source(q.Source)
		x := Item{Code: q.Code, Title: q.Title, Source: s.Title, Place: q.Place, Link: s.Link, Status: s.Status, How: q.How, Found: []Found{}, FailedTests: []string{}, Missing: []string{}}
		ev.judge(q, &x)
		switch x.Result {
		case Shown:
			r.Totals.Shown++
		case Failed:
			r.Totals.Failed++
		case Yours:
			r.Totals.Yours++
		default:
			r.Totals.Untested++
		}
		r.Items = append(r.Items, x)
	}
	r.Next = ev.next(r.Items)
	return r, nil
}

// read takes only kinds, codes and results from a report, and refuses one that does not add up.
func (ev *evidence) read(raw []byte, id string) error {
	var s struct {
		SchemaVersion          int
		Tool, RulesID, Address string
		Results                []struct {
			Record, Kind, Guide string
			Answer              rules.Answer
			Findings            []struct{ Code string }
			Unseen              []string
		}
		Tests []struct {
			Code, Result string
			Attested     bool
		}
	}
	if json.Unmarshal(raw, &s) != nil || s.SchemaVersion != 1 || !strings.HasPrefix(s.Tool, "harmattan ") || (s.Results == nil) == (s.Tests == nil) {
		return errors.New("that is not a report saved with --json by check, test, simulate or receive")
	}
	if s.RulesID != id {
		return errors.New("it was made with other rules, or by an older Harmattan. Make it again")
	}
	from := len(ev.records)
	for _, x := range s.Results {
		rec := record{name: x.Record, kind: x.Kind, guide: x.Guide, unseen: x.Unseen}
		var sum rules.Result
		sum.Answer = rules.Accept
		for _, f := range x.Findings {
			rule, ok := ev.find(f.Code)
			if !ok {
				return errors.New("it names a rule this Harmattan does not have")
			}
			sum.Add(rule, "", "")
			rec.codes = append(rec.codes, rule.Code)
		}
		if sum.Answer != x.Answer {
			return errors.New("its answers do not match its findings, so it may have been changed by hand")
		}
		rec.refused = x.Answer == rules.Reject
		ev.records = append(ev.records, rec)
	}
	guided := map[string]bool{}
	for _, x := range ev.records[from:] {
		if x.guide != "" {
			guided[x.name] = true
		}
	}
	for i := range ev.records[from:] {
		x := &ev.records[from+i]
		for name := x.name; !x.inside; {
			at := strings.LastIndex(name, ", ")
			if at < 0 {
				break
			}
			name = name[:at]
			if guided[name] {
				x.inside = true
				x.guide = cmp.Or(x.guide, guideOf(ev.records[from:], name))
			}
		}
	}
	for _, t := range s.Tests {
		rank := []string{"pass", "not_tested", "fail"}
		if !slices.Contains(rank, t.Result) {
			return errors.New("it holds a result this Harmattan does not know")
		}
		if old, seen := ev.tests[t.Code]; !seen || slices.Index(rank, t.Result) > slices.Index(rank, old) {
			ev.tests[t.Code] = t.Result
		}
		ev.word[t.Code] = ev.word[t.Code] || t.Attested
	}
	ev.sender = ev.sender || s.Address == report.Sender
	return nil
}

func guideOf(all []record, name string) string {
	for _, x := range all {
		if x.name == name && x.guide != "" {
			return x.guide
		}
	}
	return ""
}

func has(list []string, x string) bool {
	return slices.Contains(list, x) || (x != "" && slices.Contains(list, "*"))
}

func (ev *evidence) judge(q Requirement, x *Item) {
	if q.Yours {
		x.Result = Yours
		return
	}
	found := map[string]int{}
	kinds := map[string]bool{}
	for _, r := range ev.records {
		kind := len(q.Kinds) == 0 || has(q.Kinds, r.kind) || slices.Contains(q.Kinds, "*")
		guide := len(q.Guides) == 0 || has(q.Guides, r.guide)
		mine := kind && guide && len(q.Kinds)+len(q.Guides) > 0
		// A named rule is a failure wherever it speaks. Only a requirement about guides alone looks at guided records alone.
		if len(q.Rules) > 0 && (mine || len(q.Kinds) > 0) || mine && r.refused {
			for _, c := range slices.Compact(slices.Sorted(slices.Values(r.codes))) {
				rule, _ := ev.find(c)
				if slices.Contains(q.Rules, c) || len(q.Rules) == 0 && rule.Answer == rules.Reject {
					found[c]++
				}
			}
		}
		if !mine {
			continue
		}
		x.Records++
		kinds[r.kind] = true
		if ev.unfinished(r, q) {
			x.Unfinished++
		}
	}
	for c, n := range found {
		rule, _ := ev.find(c)
		x.Found = append(x.Found, Found{c, rule.Title, n})
	}
	slices.SortFunc(x.Found, func(a, b Found) int {
		return cmp.Or(cmp.Compare(b.Records, a.Records), cmp.Compare(a.Code, b.Code))
	})
	for _, c := range q.Tests {
		switch ev.tests[c] {
		case "fail":
			x.FailedTests = append(x.FailedTests, c)
		case "pass":
			x.Attested = x.Attested || ev.word[c]
		default:
			x.Missing = append(x.Missing, c)
		}
	}
	enough := len(q.Kinds)+len(q.Guides) == 0 || x.Records > 0
	if len(q.Rules) == 0 {
		for _, k := range q.Kinds {
			enough = enough && (k == "*" || kinds[k])
		}
	}
	switch {
	case len(x.Found)+len(x.FailedTests) > 0:
		x.Result = Failed
	case !enough || x.Unfinished > 0 || len(x.Missing) > 0:
		x.Result = Untested
	default:
		x.Result = Shown
	}
}

// unfinished reports whether a check this requirement rests on did not finish.
func (ev *evidence) unfinished(r record, q Requirement) bool {
	if slices.ContainsFunc(r.unseen, func(c string) bool { return slices.Contains(q.Rules, c) }) {
		return true
	}
	return slices.ContainsFunc(r.codes, func(c string) bool {
		rule, _ := ev.find(c)
		if c == "NG-KIND-001" { // no Nigerian rules for the kind: matters only when nothing else says what to look for
			return len(q.Rules) == 0 && !r.inside
		}
		return rule.Answer == rules.NotChecked
	})
}

// command is the one that runs a test.
func command(test string) string {
	if slices.ContainsFunc(patients.Situations(), func(s patients.Situation) bool { return s.Code == test }) {
		return "test"
	}
	return "simulate"
}

func (ev *evidence) next(items []Item) Step {
	first := func(result string) *Item {
		var best *Item
		size := func(x *Item) int {
			n := len(x.FailedTests)
			for _, f := range x.Found {
				n = max(n, f.Records)
			}
			return n
		}
		for i := range items {
			x := &items[i]
			if x.Result != result {
				continue
			}
			if best == nil || cmp.Or(cmp.Compare(slices.Index(Statuses, x.Status), slices.Index(Statuses, best.Status)), cmp.Compare(size(best), size(x))) < 0 {
				best = x
			}
		}
		return best
	}
	if x := first(Failed); x != nil {
		if len(x.Found) > 0 {
			f := x.Found[0]
			return Step{x.Code, fmt.Sprintf("fix this in %s. %s.", report.Plural(f.Records, "record"), f.Title), "harmattan explain " + f.Code}
		}
		return Step{x.Code, fmt.Sprintf("fix the test %q. %s.", x.FailedTests[0], x.Title), "harmattan " + command(x.FailedTests[0]) + " <address>"}
	}
	if len(ev.records) == 0 && !ev.sender {
		return Step{Say: "check the records your software makes.", Run: "harmattan check <your test records> --json > check.json"}
	}
	if !ev.sender {
		for _, c := range []string{"test", "simulate"} {
			ran := false
			for code := range ev.tests {
				ran = ran || command(code) == c
			}
			if !ran {
				return Step{Say: "try it on a test system.", Run: "harmattan " + c + " <address> --json > " + c + ".json"}
			}
		}
	}
	if x := first(Yours); x != nil {
		return Step{Code: x.Code, Say: "prove this yourself. " + x.Title + ". " + x.How}
	}
	return Step{Say: "nothing more to suggest."}
}

func coming(l List, asOf string) []Coming {
	out := []Coming{}
	for _, s := range l.Sources {
		if s.From != "" && s.From <= asOf || s.From == "" && s.Status == "in_force" {
			continue
		}
		c := Coming{Source: s.ID, Title: s.Title, Owner: s.Owner, Link: s.Link, Status: s.Status, From: s.From, When: s.When, Note: s.Note, Reported: s.Reported, ReportedLink: s.ReportedLink}
		if c.When == "" {
			c.When = long(s.From)
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b Coming) int {
		return cmp.Or(cmp.Compare(cmp.Or(a.From, "9999"), cmp.Or(b.From, "9999")), cmp.Compare(slices.Index(Statuses, a.Status), slices.Index(Statuses, b.Status)))
	})
	return out
}
