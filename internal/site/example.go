package site

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"html/template"
	"slices"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/problems"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// example is a record a reader can try, and the answer the real engine gave it when the page was made.
type example struct {
	Title, Case, Record string
	Answer              rules.Answer
	Causes              []cause
	Lines               []line
}

type cause struct {
	report.Cause
	Lines string
}

type line struct {
	HTML template.HTML
	Hit  rules.Answer // the answer this line caused, or ""
}

// run gives an example its answer.
func (s *Site) run(x example) (example, error) {
	if x.Case != "" {
		i := slices.IndexFunc(s.cases, func(c patients.Situation) bool { return c.Code == x.Case })
		if i < 0 {
			return x, fmt.Errorf("there is no case %q", x.Case)
		}
		x.Title, x.Record = s.cases[i].Title, string(s.cases[i].Text())
	}
	b := intake.Batch{Invented: true}
	if err := b.Add("example", []byte(x.Record)); err != nil {
		return x, err
	}
	if !b.Invented {
		return x, fmt.Errorf("the example %q is not marked as invented", x.Title)
	}
	r := report.New(s.Version, s.Engine.Pack, patients.AsOf.Format(time.DateOnly), s.Engine.Check(context.Background(), b, patients.AsOf))
	x.Answer = r.Answer()
	at := map[string][]int{}
	for _, p := range problems.Find(r, b, 1000).All {
		if p.Spot.Line > 0 && !slices.Contains(at[p.Code], p.Spot.Line) {
			at[p.Code] = append(at[p.Code], p.Spot.Line)
		}
	}
	hit := map[int]rules.Answer{}
	for _, c := range r.Causes {
		n := at[c.Code]
		slices.Sort(n)
		for _, l := range n {
			if hit[l] != rules.Reject {
				hit[l] = c.Answer
			}
		}
		x.Causes = append(x.Causes, cause{c, spoken(n)})
	}
	for i, l := range strings.Split(paint("json", x.Record), "\n") {
		x.Lines = append(x.Lines, line{template.HTML(l), hit[i+1]})
	}
	return x, nil
}

// spoken says "line 4" or "lines 4 and 9".
func spoken(n []int) string {
	switch len(n) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("line %d", n[0])
	}
	s := fmt.Sprint(n[0])
	for i, v := range n[1:] {
		if i == len(n)-2 {
			s += " and"
		} else {
			s += ","
		}
		s += fmt.Sprintf(" %d", v)
	}
	return "lines " + s
}

var names = map[rules.Answer][2]string{
	rules.Accept: {"Accept", "Usable. Nothing to do."}, rules.Flag: {"Accept with a flag", "Usable now. Follow it up later."},
	rules.Reject: {"Reject", "Fix this before using the record."}, rules.NotChecked: {"Not fully checked", "Not a pass. Follow the fix, then check again."},
}

var shapes = map[rules.Answer]template.HTML{
	rules.Accept:     `<svg viewBox="0 0 28 28" aria-hidden="true" class="shape is-accept"><circle cx="14" cy="14" r="13"/><path class="cut" d="M8 14.5l4 4 8-9"/></svg>`,
	rules.Flag:       `<svg viewBox="0 0 28 28" aria-hidden="true" class="shape is-flag"><path d="M5 1h18v26l-9-7-9 7z"/></svg>`,
	rules.Reject:     `<svg viewBox="0 0 28 28" aria-hidden="true" class="shape is-reject"><path d="M8.4 1h11.2L27 8.4v11.2L19.6 27H8.4L1 19.6V8.4z"/><path class="cut" d="M9 9l10 10M19 9L9 19"/></svg>`,
	rules.NotChecked: `<svg viewBox="0 0 28 28" aria-hidden="true" class="shape is-not"><circle class="ring" cx="14" cy="14" r="11.5"/></svg>`,
}

var tryView = template.Must(template.New("try").Funcs(template.FuncMap{
	"mark": look.Mark, "place": func(i, n int) string { return fmt.Sprintf("%d of %d", i+1, n) },
	"name": func(a rules.Answer) string { return names[a][0] }, "means": func(a rules.Answer) string { return names[a][1] }, "shape": func(a rules.Answer) template.HTML { return shapes[a] },
	"word": func(a rules.Answer) string {
		return map[rules.Answer]string{rules.Reject: "Reject", rules.Flag: "Flag"}[a]
	},
	"page": func(code string) string { return strings.ToLower(code) },
}).Parse(strings.TrimSpace(`
<section class="try" aria-label="Example to try"><div class="chrome" aria-hidden="true"><i></i><i></i><i></i><span>localhost:4880</span>{{mark}}<b>Harmattan</b></div><div class="desk">{{if gt (len .Set) 1}}<div class="cases"><div class="bar"><strong>Cases</strong></div><div class="tabs" role="tablist" aria-label="Records">{{range $i, $x := .Set}}<button type="button" role="tab" id="{{$.ID}}-t{{$i}}" aria-controls="{{$.ID}}-{{$i}}" aria-selected="{{eq $i 0}}"{{if $i}} tabindex="-1"{{end}}>{{shape $x.Answer}}<span>{{$x.Title}}</span></button>{{end}}</div></div>{{end}}
{{range $i, $x := .Set}}<div class="panel" id="{{$.ID}}-{{$i}}"{{if gt (len $.Set) 1}} role="tabpanel" aria-labelledby="{{$.ID}}-t{{$i}}"{{end}}{{if $i}} hidden{{end}} data-as-of="{{$.AsOf}}">{{if gt (len $.Set) 1}}<p class="which"><strong>{{$x.Title}}</strong><span>{{place $i (len $.Set)}}</span></p>{{end}}<div class="record"><div class="bar"><strong>Record</strong></div><pre tabindex="0" aria-label="Record: {{$x.Title}}">{{range $x.Lines}}<span class="ln{{with .Hit}} hit {{.}}{{end}}">{{.HTML}}
</span>{{end}}</pre><p class="status"><span>Marked as invented.</span><span>Nothing is saved or sent.</span></p></div>
<div class="said"><div class="bar"><strong>Answer</strong><a class="soft" href="{{$.Means}}">What the answers mean</a></div><div class="out"><div class="answer">{{shape $x.Answer}}<div><strong>{{name $x.Answer}}</strong><p>{{means $x.Answer}}</p></div></div>
{{range $x.Causes}}<div class="cause {{.Answer}}" data-code="{{.Code}}"><p class="what"><span class="word">{{word .Answer}}</span> {{.Title}}</p><p>{{.Why}}</p><p class="fix"><strong>Fix:</strong> {{.Fix}}</p><dl><dt>Rule</dt><dd><a href="{{$.Rules}}{{page .Code}}">{{.Code}}</a></dd>{{with .Lines}}<dt>Where</dt><dd>{{.}}</dd>{{end}}{{with .Source}}<dt>Source</dt><dd>{{.}}</dd>{{end}}</dl></div>{{end}}</div><p class="about-it" hidden><button type="button" data-about>Ask AI about this answer</button></p></div></div>{{end}}</div></section>
`)))

// try draws a set of examples. to is the way to the rule pages.
func (s *Site) try(id, to string, set []example) (string, error) {
	means := strings.TrimSuffix(to, "rules/") + "answers"
	for i := range set {
		var err error
		if set[i], err = s.run(set[i]); err != nil {
			return "", err
		}
	}
	var b bytes.Buffer
	err := tryView.Execute(&b, map[string]any{"Set": set, "ID": id, "Rules": to, "Means": means, "AsOf": patients.AsOf.Format(time.DateOnly)})
	return b.String() + "\n", err
}

// told is the answer in plain text, for the Markdown copy that agents read.
func (x example) told() string {
	s := fmt.Sprintf("Answer when this page was made: **%s**.", names[x.Answer][0])
	for _, c := range x.Causes {
		s += fmt.Sprintf("\n- %s, %s", c.Code, c.Title)
		if c.Lines != "" {
			s += " (" + c.Lines + ")"
		}
		s += ". Fix: " + c.Fix
	}
	return html.UnescapeString(s)
}
