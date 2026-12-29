package pipeline

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/problems"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

func problem(a rules.Answer, file string) problems.Problem {
	return problems.Problem{Finding: rules.Finding{Rule: rules.Rule{Code: "X-1", Title: "Wrong, badly", Answer: a, Fix: "Mend it: 100%."}}, File: file, Spot: intake.Spot{Line: 3, Column: 2, EndLine: 3, EndColumn: 9}}
}

func TestGitHub(t *testing.T) {
	var w bytes.Buffer
	GitHub(&w, problems.List{All: []problems.Problem{problem(rules.Reject, "a,line=9::b\n::error::x.json")}})
	want := "::error file=a%2Cline=9%3A%3Ab%0A%3A%3Aerror%3A%3Ax.json,line=3,endLine=3,col=2,endColumn=9,title=X-1 Wrong%2C badly::Wrong, badly. Fix: Mend it: 100%25.\n"
	if w.String() != want {
		t.Errorf("got  %swant %s", w.String(), want)
	}
	w.Reset()
	l := problems.List{Left: 5}
	for range 13 {
		l.All = append(l.All, problem(rules.Reject, "a"), problem(rules.Flag, "a"), problem(rules.NotChecked, "a"))
	}
	GitHub(&w, l)
	s := w.String()
	if strings.Count(s, "::error ") != Shown || strings.Count(s, "::warning ") != Shown || !strings.Contains(s, "::24 more problems not marked") {
		t.Error(s)
	}
}

func TestJUnit(t *testing.T) {
	res := func(a rules.Answer) rules.Result {
		r := rules.Result{Record: "<a> & \x1b", Kind: "Patient", Answer: a}
		if a != rules.Accept {
			r.Findings = []rules.Finding{problem(rules.Flag, "").Finding, problem(a, "").Finding}
		}
		return r
	}
	var w bytes.Buffer
	if err := JUnit(&w, Records(report.Report{Results: []rules.Result{res(rules.Accept), res(rules.Flag), res(rules.Reject), res(rules.NotChecked)}})); err != nil {
		t.Fatal(err)
	}
	var got struct {
		S struct {
			Tests    int `xml:"tests,attr"`
			Failures int `xml:"failures,attr"`
			Errors   int `xml:"errors,attr"`
			C        []struct {
				F *struct{} `xml:"failure"`
				E *struct{} `xml:"error"`
			} `xml:"testcase"`
		} `xml:"testsuite"`
	}
	if err := xml.Unmarshal(w.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	s := got.S
	if s.Tests != 4 || s.Failures != 1 || s.Errors != 1 || s.C[1].F != nil || s.C[2].F == nil || s.C[3].E == nil {
		t.Errorf("%+v\n%s", s, w.String())
	}
}
