package diff

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

type m = map[string]any

func recs(id string, list ...m) []byte {
	raw, _ := json.Marshal(m{"schemaVersion": 1, "tool": "harmattan t", "rulesId": id, "results": list})
	return raw
}

func rec(name, answer string, codes ...string) m {
	f := []m{}
	for _, c := range codes {
		f = append(f, m{"code": c, "title": "T" + c, "answer": answer})
	}
	return m{"record": name, "answer": answer, "findings": f}
}

func tests(seed int, r ...string) []byte {
	list := []m{}
	for i := 0; i < len(r); i += 2 {
		list = append(list, m{"code": r[i], "title": r[i], "result": r[i+1]})
	}
	raw, _ := json.Marshal(m{"schemaVersion": 1, "tool": "harmattan t", "seed": seed, "tests": list})
	return raw
}

func TestCompare(t *testing.T) {
	for name, c := range map[string]struct {
		a, b  []byte
		want  string
		same  int
		worse bool
	}{
		"same":            {recs("1", rec("a", "reject", "X")), recs("1", rec("a", "reject", "X")), "", 1, false},
		"fixed":           {recs("1", rec("a", "reject", "X")), recs("1", rec("a", "accept")), "fixed a X", 0, false},
		"new":             {recs("1", rec("a", "accept")), recs("1", rec("a", "flag", "Y")), "new a Y", 0, true},
		"record gone":     {recs("1", rec("a", "reject", "X")), recs("1", rec("b", "accept")), "gone a X", 0, false},
		"no longer seen":  {recs("1", rec("a", "reject", "X")), recs("1", rec("a", "not_checked", "N")), "unsure a N,unsure a X", 0, true},
		"one of two":      {recs("1", rec("a", "flag", "X", "X")), recs("1", rec("a", "flag", "X")), "fixed a X", 1, false},
		"test fixed":      {tests(1, "p", "fail"), tests(1, "p", "pass"), "fixed  p", 0, false},
		"test broke":      {tests(1, "p", "pass"), tests(1, "p", "fail"), "new  p", 0, true},
		"test not tried":  {tests(1, "p", "fail"), tests(1, "p", "not_tested"), "unsure  p", 0, true},
		"test left out":   {tests(1, "p", "fail"), tests(1, "q", "pass"), "gone  p", 0, false},
		"still not tried": {tests(1, "p", "not_tested"), tests(1, "p", "not_tested"), "", 1, false},
	} {
		r, err := Compare(c.a, c.b)
		if err != nil {
			t.Fatal(name, err)
		}
		var got []string
		for _, l := range r.Lines {
			got = append(got, l.What+" "+l.Where+" "+l.Code)
		}
		if strings.Join(got, ",") != c.want || r.Same != c.same || r.Worse() != c.worse {
			t.Errorf("%s: %q, same %d, worse %v", name, got, r.Same, r.Worse())
		}
	}
	r, _ := Compare(recs("1", rec("a", "accept")), recs("2", rec("a", "accept")))
	if len(r.Notes) != 1 {
		t.Error("changed rules were not mentioned", r.Notes)
	}
	r, _ = Compare(tests(1, "p", "pass"), tests(2, "p", "pass"))
	if len(r.Notes) != 1 {
		t.Error("another seed was not mentioned", r.Notes)
	}
	for _, bad := range [][2][]byte{{[]byte("{}"), recs("1")}, {recs("1", rec("a", "accept")), tests(1, "p", "pass")}, {[]byte("x"), []byte("x")}} {
		if _, err := Compare(bad[0], bad[1]); err == nil {
			t.Errorf("compared %s with %s", bad[0], bad[1])
		}
	}
}

func TestKnown(t *testing.T) {
	find := func(code string, a rules.Answer) rules.Finding {
		return rules.Finding{Rule: rules.Rule{Code: code, Answer: a}}
	}
	res := func(name string, f ...rules.Finding) rules.Result {
		r := rules.Result{Record: name, Kind: "Patient", Answer: rules.Accept, Findings: []rules.Finding{}}
		for _, x := range f {
			r.Add(x.Rule, "", "")
		}
		return r
	}
	rep := func(id string, r ...rules.Result) report.Report {
		return report.Report{SchemaVersion: 1, Tool: "harmattan t", RulesID: id, Results: r}
	}
	was, err := json.Marshal(rep("1", res("a", find("X", rules.Reject), find("Y", rules.Flag)), res("b", find("Z", rules.Flag))))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name                     string
		now                      report.Report
		fresh, flags, known, not int
	}{
		{"the same", rep("1", res("a", find("X", rules.Reject), find("Y", rules.Flag))), 0, 0, 2, 0},
		{"twice as often", rep("1", res("a", find("X", rules.Reject), find("X", rules.Reject))), 1, 0, 1, 0},
		{"the same rule on another record", rep("1", res("c", find("X", rules.Reject))), 1, 0, 0, 0},
		{"a flag that now refuses", rep("2", res("b", find("Z", rules.Reject))), 1, 0, 0, 0},
		{"a new flag", rep("1", res("b", find("Y", rules.Flag))), 0, 1, 0, 0},
		{"not checked", rep("1", res("a", find("X", rules.Reject), find("K", rules.NotChecked))), 0, 0, 1, 1},
	} {
		f, err := Known(was, c.now)
		if err != nil || f.New != c.fresh || f.Flags != c.flags || f.Known != c.known || f.Unchecked != c.not {
			t.Errorf("%s: %+v %v", c.name, f, err)
		}
		if (len(f.Notes) > 0) != (c.now.RulesID != "1") {
			t.Errorf("%s: notes %v", c.name, f.Notes)
		}
	}
}
