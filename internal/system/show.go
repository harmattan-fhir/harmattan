package system

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/pipeline"
	"github.com/harmattan-fhir/harmattan/internal/report"
)

// Headline says the outcome in one line.
func (r *Report) Headline() string {
	s := fmt.Sprintf("Handled %d of %d situations.", r.Totals.Pass, len(r.Tests))
	if r.Totals.Unable > 0 {
		s += fmt.Sprintf(" Not tested: %d.", r.Totals.Unable)
	}
	return s
}

// JSON writes the report for programs.
func (r *Report) JSON(w io.Writer) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(r)
}

// advice reports whether a pass still leaves a person something to look at.
func advice(what string) bool { return strings.Contains(what, "Harmattan cannot see") }

// Text writes the report for people.
func (r *Report) Text(w io.Writer, s report.Style) {
	fmt.Fprintf(w, "%s\n%s\n\n", s.Bold(r.Headline()), strings.TrimSpace(r.Address+"  "+r.Software))
	for _, t := range r.Tests {
		fmt.Fprintf(w, "%s  %s\n", s.Outcome(t.Result), s.Bold(t.Title))
		if t.Result == Pass && !advice(t.What) {
			continue
		}
		fmt.Fprintf(w, "  what   %s\n", s.Wrap(t.What, 9))
		for _, x := range [][2]string{{"said", t.Said}, {"why", t.Why}, {"fix", t.Fix}} {
			if x[1] != "" {
				fmt.Fprintf(w, "  %-5s  %s\n", x[0], s.Wrap(x[1], 9))
			}
		}
	}
	for _, n := range r.Notes {
		fmt.Fprintf(w, "\nNote: %s\n", n)
	}
	if r.Seed > 0 {
		fmt.Fprintf(w, "\nSeed %d. Add --seed %d to send exactly the same records again.\n", r.Seed, r.Seed)
	}
	if len(r.Left) > 0 {
		fmt.Fprintf(w, "\nInvented records still on the system, please remove: %s\n", strings.Join(r.Left, ", "))
	}
	fmt.Fprintf(w, "\nA clinician has not reviewed the Nigerian rules yet.\n%s\n", r.Notice)
}

// Cases turns the run into JUnit lines.
func (r *Report) Cases() []pipeline.Case {
	var out []pipeline.Case
	for _, t := range r.Tests {
		c := pipeline.Case{Group: "harmattan.system", Name: t.Title}
		more := strings.TrimSpace(strings.Join([]string{t.What, t.Why, t.Fix, t.Said}, "\n"))
		switch t.Result {
		case Fail:
			c.Failed, c.Kind, c.Detail = t.What, t.Code, more
		case Unable:
			c.Unable, c.Kind, c.Detail = t.What, t.Code, more
		}
		out = append(out, c)
	}
	return out
}

// HTML writes one page that needs no internet.
func (r *Report) HTML(w io.Writer, css, logo []byte) error {
	return page.Execute(w, map[string]any{"R": r, "CSS": template.CSS(css), "Logo": template.HTML(logo), "Left": strings.Join(r.Left, ", ")})
}

var page = template.Must(template.New("system").Funcs(template.FuncMap{
	"word": func(s string) string {
		return map[string]string{Pass: "Pass", Fail: "Fail", Unable: "Not tested"}[s]
	},
	"advice": advice,
	"look":   func(s string) string { return map[string]string{Fail: "reject", Unable: "not_checked"}[s] },
}).Parse(strings.TrimSpace(`
<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"><title>Harmattan system test</title><style>{{.CSS}}</style></head>
<body><header class="top band"><div class="logo">{{.Logo}}</div><h1>{{.R.Headline}}</h1><p>{{.R.Address}}{{with .R.Software}}, {{.}}{{end}}</p></header>
<main class="band">{{range .R.Tests}}{{if ne .Result "pass"}}<article class="cause {{look .Result}}"><h2><span class="word">{{word .Result}}</span> {{.Title}}</h2><p>{{.What}}{{with .Why}} {{.}}{{end}}</p>{{with .Fix}}<p><strong>Fix:</strong> {{.}}</p>{{end}}
<ul>{{range .Calls}}<li>{{.Method}} {{.Path}}: {{if .Status}}{{.Status}}{{else}}no answer{{end}}</li>{{end}}</ul>{{with .Said}}<p class="soft">The system said: {{.}}</p>{{end}}</article>{{end}}{{end}}
{{if .R.Totals.Pass}}<h2>Passed</h2><ul>{{range .R.Tests}}{{if eq .Result "pass"}}<li>{{.Title}}{{if advice .What}}. {{.What}}{{end}}</li>{{end}}{{end}}</ul>{{end}}
{{range .R.Notes}}<p>{{.}}</p>{{end}}{{with .R.Seed}}<p>Seed {{.}}. Add --seed {{.}} to send exactly the same records again.</p>{{end}}{{with .Left}}<p>Invented records still on the system: {{.}}</p>{{end}}
<p class="soft">A clinician has not reviewed the Nigerian rules yet. {{.R.Notice}} {{.R.Tool}}, rules {{.R.Pack}}, {{.R.Started}}.</p></main></body></html>`)))
