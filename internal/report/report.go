// Package report turns answers into something a person, or a program, can read.
package report

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Standard names what every record is checked against, besides the Nigerian rules.
const Standard = "FHIR R4 (4.0.1), and Nigeria's draft guides when a record names one: Nigeria Core 0.1.0 (20 December 2026), Immunisation 0.9.0"

// NotACertificate goes on every report.
const NotACertificate = "This is a practice check, not a government certificate."

// Sender stands in the place of an address when the software tested only sends records.
const Sender = "Software that sends records"

// Cause is one rule and every record it spoke about.
type Cause struct {
	rules.Rule
	Count int      `json:"count"`
	Seen  []string `json:"seen"`
}

// Report is the whole outcome. SchemaVersion changes when its shape does.
type Report struct {
	SchemaVersion int            `json:"schemaVersion"`
	Tool          string         `json:"tool"`
	Pack          string         `json:"pack"`
	Standard      string         `json:"standard"`
	RulesID       string         `json:"rulesId"`
	AsOf          string         `json:"asOf"`
	Notice        string         `json:"notice"`
	Warning       string         `json:"warning,omitempty"` // set when the records may be about real people
	Totals        Totals         `json:"totals"`
	Causes        []Cause        `json:"causes"`
	Results       []rules.Result `json:"results"`
	// Known is the first line when problems found before are left out. The totals still count every record.
	Known string `json:"-"`
}

// Totals counts records by answer.
type Totals struct {
	Accept     int `json:"accept"`
	Flag       int `json:"flag"`
	Reject     int `json:"reject"`
	NotChecked int `json:"notChecked"`
}

// New groups results by cause, the ones that must be fixed first.
func New(version string, p *rules.Pack, asOf string, results []rules.Result) Report {
	r := Report{SchemaVersion: 1, Tool: "harmattan " + version, Pack: p.Title(), RulesID: p.ID(), Standard: Standard, AsOf: asOf, Notice: NotACertificate, Causes: []Cause{}, Results: results}
	at := map[string]int{}
	for _, res := range results {
		switch res.Answer {
		case rules.Accept:
			r.Totals.Accept++
		case rules.Flag:
			r.Totals.Flag++
		case rules.Reject:
			r.Totals.Reject++
		default:
			r.Totals.NotChecked++
		}
		for _, f := range res.Findings {
			i, ok := at[f.Code]
			if !ok {
				i = len(r.Causes)
				at[f.Code] = i
				r.Causes = append(r.Causes, Cause{Rule: f.Rule})
			}
			c := &r.Causes[i]
			c.Count++
			if len(c.Seen) < 5 {
				seen := res.Record
				if f.Where != "" {
					seen += ", " + f.Where
				}
				if f.Detail != "" {
					seen += ": " + f.Detail
				}
				c.Seen = append(c.Seen, seen)
			}
		}
	}
	slices.SortStableFunc(r.Causes, func(a, b Cause) int {
		if a.Answer != b.Answer {
			return cmp.Compare(order(a.Answer), order(b.Answer))
		}
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Code, b.Code))
	})
	return r
}

func order(a rules.Answer) int {
	return slices.Index([]rules.Answer{rules.Reject, rules.NotChecked, rules.Flag}, a)
}

// Checked is how many records a rule could speak about.
func (r Report) Checked() int { return r.Totals.Accept + r.Totals.Flag + r.Totals.Reject }

// Answer is the worst answer any record got. Causes are already in that order.
func (r Report) Answer() rules.Answer {
	if len(r.Causes) == 0 {
		return rules.Accept
	}
	return r.Causes[0].Answer
}

// Headline says the outcome in one line. Records nobody checked are never hidden.
func (r Report) Headline() string {
	if r.Known != "" {
		return r.Known
	}
	fix := 0
	for _, c := range r.Causes {
		if c.Answer == rules.Reject {
			fix++
		}
	}
	s := ""
	switch {
	case r.Checked() == 0:
		s = "Nothing was checked."
	case fix > 0:
		s = Plural(fix, "thing") + " to fix."
	case r.Totals.Flag > 0:
		s = "Nothing to fix. " + Plural(r.Totals.Flag, "record") + " to follow up."
	default:
		s = "Nothing to fix."
	}
	if r.Totals.NotChecked > 0 {
		s += " " + Plural(r.Totals.NotChecked, "record") + " not fully checked."
	}
	return s
}

// Plural writes a count with its noun.
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// JSON writes the report for programs.
func (r Report) JSON(w io.Writer) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(r)
}

// Style colours text when asked to. Words carry the meaning, so nothing is lost without it.
type Style bool

func (s Style) paint(code, t string) string {
	if !s {
		return t
	}
	return "\x1b[" + code + "m" + t + "\x1b[0m"
}

// Bold, Sun and Word are the only styles the tool uses.
func (s Style) Bold(t string) string { return s.paint("1", t) }

// Brand is the brand colour. It never marks a result.
func (s Style) Brand(t string) string { return s.paint("1;38;2;160;125;255", t) }

// Name is for a command or option a person can type.
func (s Style) Name(t string) string { return s.paint("38;2;160;125;255", t) }

// Bad, Good and Soft mark a word as wrong, right or less important.
func (s Style) Bad(t string) string  { return s.paint("1;31", t) }
func (s Style) Good(t string) string { return s.paint("1;32", t) }
func (s Style) Soft(t string) string { return s.paint("2", t) }
func (s Style) Warn(t string) string { return s.paint("1;33", t) }

// Sign puts a sign before a word on a terminal, for people who cannot tell the colours apart.
func (s Style) Sign(sign, t string) string {
	if !s {
		return t
	}
	return sign + " " + t
}

// Edge is how wide Word is with the space after it.
func (s Style) Edge() int {
	if s {
		return 10
	}
	return 8
}

// Wrap fits text into 80 columns on a terminal. Lines after the first start under it. A file keeps the line whole.
func (s Style) Wrap(t string, indent int) string {
	if !s {
		return t
	}
	var b strings.Builder
	at := indent
	for i, word := range strings.Fields(t) {
		n := utf8.RuneCountInString(word)
		switch {
		case i == 0:
		case at+1+n > 80:
			b.WriteString("\n" + strings.Repeat(" ", indent))
			at = indent
		default:
			b.WriteByte(' ')
			at++
		}
		b.WriteString(word)
		at += n
	}
	return b.String()
}

// tally writes a count, in the answer's colour when there is something to see.
func (s Style) tally(n int, word string, colour func(string) string) string {
	t := fmt.Sprintf("%d %s", n, word)
	if n == 0 {
		return s.Soft(t)
	}
	return colour(t)
}

// Word names an answer the same way everywhere.
func (s Style) Word(a rules.Answer) string {
	switch a {
	case rules.Reject:
		return s.Bad(s.Sign("✗", "REJECT"))
	case rules.Flag:
		return s.Warn(s.Sign("!", "FLAG  "))
	case rules.Accept:
		return s.Good(s.Sign("✓", "ACCEPT"))
	}
	return "NOT CHECKED"
}

// Outcome names a test's result, for tests of a running system.
func (s Style) Outcome(o string) string {
	switch o {
	case "pass":
		return s.Good(s.Sign("✓", "PASS"))
	case "fail":
		return s.Bad(s.Sign("✗", "FAIL"))
	}
	return "NOT TESTED"
}

// Text writes the report for people.
func (r Report) Text(w io.Writer, s Style) {
	fmt.Fprintf(w, "%s\n", s.Bold(r.Headline()))
	fmt.Fprintf(w, "%s checked: %s, %s, %s\n", Plural(r.Checked(), "record"), s.tally(r.Totals.Accept, "accept", s.Good), s.tally(r.Totals.Flag, "flag", s.Warn), s.tally(r.Totals.Reject, "reject", s.Bad))
	for _, c := range r.Causes {
		fmt.Fprintf(w, "\n%s  %s  %s\n", s.Word(c.Answer), s.Bold(c.Code), s.Wrap(c.Title, s.Edge()+len(c.Code)+2))
		for i, seen := range c.Seen {
			label := "     "
			if i == 0 {
				label = s.Soft("where")
			}
			fmt.Fprintf(w, "  %s  %s\n", label, s.Wrap(seen, 9))
		}
		if more := c.Count - len(c.Seen); more > 0 {
			fmt.Fprintf(w, "         and %d more\n", more)
		}
		if c.From != "" {
			fmt.Fprintf(w, "  set by %s, not by Harmattan\n", c.From)
		}
		fmt.Fprintf(w, "  %s    %s\n  %s    %s\n  %s   %s\n", s.Soft("why"), s.Wrap(c.Why, 9), s.Bold("fix"), s.Wrap(c.Fix, 9), s.Soft("more"), s.Name("harmattan explain "+c.Code))
	}
	if slices.ContainsFunc(r.Causes, func(c Cause) bool { return c.Review == "awaiting_clinician" }) {
		fmt.Fprintln(w, "\nA clinician has not reviewed the Nigerian rules yet.")
	}
	fmt.Fprintf(w, "\n%s\n", s.Wrap(fmt.Sprintf("Checked against %s, rules %s (id %s).", r.Standard, r.Pack, r.RulesID), 0))
	fmt.Fprintln(w, r.Notice)
}

// HTML writes one file that needs no internet. css is the shared look; logo is trusted SVG from this program.
func (r Report) HTML(w io.Writer, css, logo []byte) error {
	return page.Execute(w, map[string]any{"R": r, "CSS": template.CSS(css), "Logo": template.HTML(logo), "Head": r.Headline(), "Checked": r.Checked()})
}

var page = template.Must(template.New("report").Funcs(template.FuncMap{"word": func(a rules.Answer) string {
	return map[rules.Answer]string{rules.Reject: "Reject", rules.Flag: "Flag", rules.NotChecked: "Not checked"}[a]
}, "more": func(c Cause) int { return c.Count - len(c.Seen) }, "waiting": func(s string) bool { return s == "awaiting_clinician" }}).Parse(strings.TrimSpace(`
<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"><title>Harmattan report</title><style>{{.CSS}}</style></head>
<body><header class="top band"><div class="logo">{{.Logo}}</div><h1>{{.Head}}</h1><p>{{.Checked}} checked on {{.R.AsOf}}: {{.R.Totals.Accept}} accept, {{.R.Totals.Flag}} flag, {{.R.Totals.Reject}} reject.{{if .R.Totals.NotChecked}} Not fully checked: {{.R.Totals.NotChecked}}.{{end}}</p></header>
<main class="band">{{with .R.Warning}}<article class="cause reject" role="note"><h2><span class="word">Warning</span></h2><p>{{.}}</p></article>{{end}}{{range .R.Causes}}<article class="cause {{.Answer}}"><h2><span class="word">{{word .Answer}}</span> {{.Title}}</h2><p>{{.Why}}</p><p><strong>Fix:</strong> {{.Fix}}</p>
<ul>{{range .Seen}}<li>{{.}}</li>{{end}}{{if more .}}<li>and {{more .}} more</li>{{end}}</ul><p class="soft">{{.Code}}. Source: {{.Source}}.{{if waiting .Review}} Not yet reviewed by a clinician.{{end}}</p></article>{{end}}
<p class="soft">Checked against {{.R.Standard}}. {{.R.Notice}} {{.R.Tool}}, rules {{.R.Pack}}.</p></main></body></html>`)))
