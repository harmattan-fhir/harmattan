// Package pipeline writes results in the forms build systems show: GitHub's own messages, and JUnit XML.
package pipeline

import (
	"cmp"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/problems"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Shown is how many problems of each level are marked on the page. The rest are counted.
const Shown = 10

// GitHub prints messages that mark lines in a change. They need no paid feature.
func GitHub(w io.Writer, l problems.List) {
	seen := map[string]int{}
	for _, p := range l.All {
		level := problems.Level(p.Answer)
		if seen[level]++; seen[level] > Shown {
			continue
		}
		end := ""
		if p.Spot.EndLine == p.Spot.Line { // GitHub wants columns only when it is all one line
			end = fmt.Sprintf(",col=%d,endColumn=%d", p.Spot.Column, p.Spot.EndColumn)
		}
		fmt.Fprintf(w, "::%s file=%s,line=%d,endLine=%d%s,title=%s::%s\n", level, property(p.File), p.Spot.Line, p.Spot.EndLine, end, property(p.Code+" "+p.Title), data(p.Message()))
	}
	if hidden := max(0, seen["error"]-Shown) + max(0, seen["warning"]-Shown) + l.Left; hidden > 0 {
		fmt.Fprintf(w, "::notice title=Harmattan::%s not marked here. Run harmattan check to see everything.\n", report.Plural(hidden, "more problem"))
	}
}

// Stopped shows on the run itself why nothing was checked. Without it, GitHub says only that a command failed.
func Stopped(w io.Writer, err error) {
	fmt.Fprintf(w, "::error title=Harmattan could not check::%s\n", data(err.Error()))
}

// GitHub reads these characters as instructions, so a file name must not be able to hold them.
func data(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func property(s string) string {
	return strings.NewReplacer(":", "%3A", ",", "%2C").Replace(data(s))
}

// Summary writes a short page for the run, in Markdown.
func Summary(w io.Writer, r report.Report) {
	fmt.Fprintf(w, "## Harmattan: %s\n\n| Accept | Flag | Reject | Not checked |\n|---|---|---|---|\n| %d | %d | %d | %d |\n", r.Headline(), r.Totals.Accept, r.Totals.Flag, r.Totals.Reject, r.Totals.NotChecked)
	if len(r.Causes) > 0 {
		fmt.Fprint(w, "\n| Answer | Rule | Times | Fix |\n|---|---|---|---|\n")
		for _, c := range r.Causes {
			fmt.Fprintf(w, "| %s | %s: %s | %d | %s |\n", c.Answer, c.Code, cell(c.Title), c.Count, cell(c.Fix))
		}
	}
	fmt.Fprintf(w, "\n%s\n", r.Notice)
}

func cell(s string) string { return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s) }

// Case is one line of a JUnit file. At most one of Failed and Unable is set.
type Case struct {
	Group, Name  string
	Failed       string // it ran and was wrong
	Unable       string // it could not be judged, which is never a pass
	Kind, Detail string
	Note         string // shown with a pass
}

type junitNote struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Text    string `xml:",chardata"`
}

type junitCase struct {
	Class   string     `xml:"classname,attr"`
	Name    string     `xml:"name,attr"`
	Failure *junitNote `xml:"failure"`
	Error   *junitNote `xml:"error"`
	Out     string     `xml:"system-out,omitempty"`
}

// JUnit writes the file GitLab and Jenkins read.
func JUnit(w io.Writer, cases []Case) error {
	type suite struct {
		Name     string      `xml:"name,attr"`
		Tests    int         `xml:"tests,attr"`
		Failures int         `xml:"failures,attr"`
		Errors   int         `xml:"errors,attr"`
		Cases    []junitCase `xml:"testcase"`
	}
	s := suite{Name: "Harmattan", Tests: len(cases)}
	for _, c := range cases {
		j := junitCase{Class: c.Group, Name: c.Name, Out: c.Note}
		switch {
		case c.Failed != "":
			s.Failures++
			j.Failure = &junitNote{c.Failed, c.Kind, c.Detail}
		case c.Unable != "":
			s.Errors++
			j.Error = &junitNote{c.Unable, c.Kind, c.Detail}
		}
		s.Cases = append(s.Cases, j)
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	e := xml.NewEncoder(w)
	e.Indent("", " ")
	if err := e.Encode(struct {
		XMLName xml.Name `xml:"testsuites"`
		Suite   suite    `xml:"testsuite"`
	}{Suite: s}); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}

// Records turns each checked record into a case. A flag passes, with a note.
func Records(r report.Report) []Case {
	out := make([]Case, 0, len(r.Results))
	for _, res := range r.Results {
		c := Case{Group: "harmattan." + cmp.Or(res.Kind, "Unknown"), Name: res.Record}
		var said []string
		for _, f := range res.Findings {
			line := f.Code + " " + f.Title
			if f.Where != "" {
				line += ", at " + f.Where
			}
			said = append(said, line+". Fix: "+f.Fix)
			if f.Answer == res.Answer && c.Kind == "" {
				c.Kind, c.Detail = f.Code, f.Title
			}
		}
		if res.Known > 0 {
			said = append(said, report.Plural(res.Known, "problem")+" known before, not counted here.")
		}
		title, all := c.Detail, strings.Join(said, "\n")
		c.Detail = all
		switch res.Answer {
		case rules.Reject:
			c.Failed = title
		case rules.NotChecked:
			c.Unable = "Not checked: " + title
		default:
			c.Detail, c.Note = "", all
		}
		out = append(out, c)
	}
	return out
}
