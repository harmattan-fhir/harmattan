package ready

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/report"
)

// StatusWords say how firm a source is.
var StatusWords = map[string]string{"in_force": "in force", "approved": "approved", "draft": "a draft", "plan": "a plan", "bill": "a bill, not law"}

// Words name each result.
var Words = map[string]string{Shown: "Shown", Failed: "Failed", Untested: "Not tested", Yours: "Yours to prove"}

func long(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return "No date yet"
	}
	return t.Format("2 January 2006")
}

// Headline counts every result, so nothing missing is hidden.
func (r Report) Headline() string {
	return fmt.Sprintf("%d shown, %d failed, %d not tested, %d yours to prove.", r.Totals.Shown, r.Totals.Failed, r.Totals.Untested, r.Totals.Yours)
}

// Lines explain one result, each with a label.
func (x Item) Lines() [][2]string {
	var out [][2]string
	for _, f := range x.Found {
		out = append(out, [2]string{"found", fmt.Sprintf("%s, in %s: %s", f.Code, report.Plural(f.Records, "record"), f.Title)})
	}
	if len(x.FailedTests) > 0 {
		out = append(out, [2]string{"found", "failed tests: " + strings.Join(x.FailedTests, ", ")})
	}
	if x.Result == Shown {
		if x.Attested {
			out = append(out, [2]string{"note", "Part of this is a person's word. Harmattan did not see it."})
		}
		return out
	}
	if x.Unfinished > 0 {
		out = append(out, [2]string{"note", fmt.Sprintf("not fully checked: %s", report.Plural(x.Unfinished, "record"))})
	}
	if x.Result == Untested && len(x.Missing) > 0 && (x.Records > 0 || len(x.Missing) < 4) {
		out = append(out, [2]string{"note", "tests still to pass: " + strings.Join(x.Missing, ", ")})
	}
	if x.Result != Failed {
		out = append(out, [2]string{"how", x.How})
	}
	return append(out, [2]string{"asked", fmt.Sprintf("%s, %s (%s)", x.Source, x.Place, StatusWords[x.Status])})
}

// JSON writes the report for programs.
func (r Report) JSON(w io.Writer) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(r)
}

var order = []string{Failed, Untested, Yours, Shown}

// Text writes the report for people.
func (r Report) Text(w io.Writer, s report.Style) {
	fmt.Fprintf(w, "%s %s\n", s.Bold("Next:"), s.Wrap(r.Next.Say, 6))
	if r.Next.Run != "" {
		fmt.Fprintf(w, "      %s\n", s.Name(r.Next.Run))
	}
	fmt.Fprintf(w, "\n%s\n", s.Bold(r.Headline()))
	paint := map[string]func(string) string{Failed: s.Bad, Shown: s.Good, Untested: s.Warn, Yours: s.Soft}
	for _, result := range order {
		for i, x := range r.of(result) {
			if i == 0 {
				fmt.Fprintf(w, "\n%s\n", paint[result](strings.ToUpper(Words[result])))
			}
			fmt.Fprintf(w, "  %s\n", s.Wrap(x.Title, 2))
			for _, l := range x.Lines() {
				fmt.Fprintf(w, "    %s  %s\n", s.Soft(fmt.Sprintf("%-5s", l[0])), s.Wrap(l[1], 11))
			}
		}
	}
	if len(r.Coming) > 0 {
		fmt.Fprintf(w, "\n%s\n", s.Bold("COMING"))
	}
	for _, c := range r.Coming {
		fmt.Fprintf(w, "  %s  %s\n", s.Bold(c.When), s.Wrap(c.Title, 4+len(c.When)))
		fmt.Fprintf(w, "    %s\n", s.Wrap(c.about(), 4))
	}
	fmt.Fprintln(w)
	for _, l := range append(r.Limits, "The sources were last checked on "+long(r.Read)+".", r.Notice) {
		fmt.Fprintln(w, s.Wrap(l, 0))
	}
}

func upper(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func (c Coming) about() string {
	out := upper(StatusWords[c.Status]) + "."
	if c.Note != "" {
		out += " " + c.Note
	}
	if c.Reported != "" {
		out += " Date given by " + c.Reported + "."
	}
	return out
}

func (r Report) of(result string) []Item {
	var out []Item
	for _, x := range r.Items {
		if x.Result == result {
			out = append(out, x)
		}
	}
	return out
}

// HTML writes one file that needs no internet.
func (r Report) HTML(w io.Writer, css, logo []byte) error {
	type group struct {
		Word, Look string
		Items      []Item
	}
	var groups []group
	look := map[string]string{Failed: "reject", Untested: "not_checked", Yours: "flag", Shown: "accept"}
	for _, o := range order {
		if items := r.of(o); len(items) > 0 {
			groups = append(groups, group{Words[o], look[o], items})
		}
	}
	return page.Execute(w, map[string]any{"R": r, "CSS": template.CSS(css), "Logo": template.HTML(logo), "Groups": groups, "Read": long(r.Read)})
}

var page = template.Must(template.New("ready").Funcs(template.FuncMap{"about": Coming.about, "status": func(s string) string { return StatusWords[s] }, "upper": upper}).Parse(strings.TrimSpace(`
<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"><title>Harmattan readiness report</title><style>{{.CSS}}</style></head>
<body><header class="top band"><div class="logo">{{.Logo}}</div><h1>{{.R.Headline}}</h1><p><strong>Next:</strong> {{.R.Next.Say}}</p>{{with .R.Next.Run}}<p><code>{{.}}</code></p>{{end}}</header>
<main class="band">{{range .Groups}}{{$g := .}}{{range .Items}}<article class="cause {{$g.Look}}"><h2><span class="word">{{$g.Word}}</span> {{.Title}}</h2>{{range .Lines}}{{if ne (index . 0) "asked"}}<p>{{upper (index . 1)}}</p>{{end}}{{end}}<p class="soft">{{.Code}}. Asked by <a href="{{.Link}}">{{.Source}}</a>, {{.Place}} ({{status .Status}}).</p></article>{{end}}{{end}}
{{with .R.Coming}}<h2>Coming</h2>{{range .}}<p><strong>{{.When}}</strong>: <a href="{{.Link}}">{{.Title}}</a>. {{about .}}{{with .ReportedLink}} <a href="{{.}}">See where the date comes from</a>.{{end}}</p>{{end}}{{end}}
<p class="soft">{{range .R.Limits}}{{.}} {{end}}The sources were last checked on {{.Read}}. {{.R.Notice}} {{.R.Tool}}, rules {{.R.Pack}}.</p></main></body></html>`)))
