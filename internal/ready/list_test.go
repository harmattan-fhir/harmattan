package ready

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/system"
	"github.com/harmattan-fhir/harmattan/packs"
)

func list(t testing.TB) List {
	t.Helper()
	l, err := Load(packs.Requirements)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// Everything a requirement points to must exist, or it could never be shown.
func TestRequirementsPointToRealChecks(t *testing.T) {
	e := full(t)
	tests := system.Codes()
	for _, r := range list(t).Requirements {
		for _, c := range r.Rules {
			rule, ok := e.Pack.Find(c)
			if !ok {
				rule, ok = e.FHIR().Find(c)
			}
			if !ok || rule.Answer == rules.NotChecked {
				t.Errorf("%s: %s can't fail anything", r.Code, c)
			}
		}
		for _, c := range r.Tests {
			if !slices.Contains(tests, c) {
				t.Errorf("%s: no test is called %s", r.Code, c)
			}
		}
		for _, k := range r.Kinds {
			if k != "*" && !e.Standard.Kind(k) {
				t.Errorf("%s: %s is not a kind of record", r.Code, k)
			}
		}
		for _, g := range r.Guides {
			if g != "*" && !e.Standard.Guided(g, "Bundle") && !e.Standard.Guided(g, "Observation") {
				t.Errorf("%s: we don't hold the profile %s", r.Code, g)
			}
		}
	}
}

// "Data is accurate" must follow every rule and situation that refuses, including those added later.
func TestAccuracyFollowsEveryRefusal(t *testing.T) {
	p, _, err := engine.Rules()
	if err != nil {
		t.Fatal(err)
	}
	var codes, tests []string
	for _, r := range p.Rules {
		if r.Answer == rules.Reject {
			codes = append(codes, r.Code)
		}
	}
	for _, s := range patients.Situations() {
		if s.Expect == "reject" && patients.Basic(s) {
			tests = append(tests, s.Code)
		}
	}
	for _, r := range list(t).Requirements {
		if r.Code != "REQ-DATA-001" {
			continue
		}
		for name, x := range map[string][2][]string{"rules": {r.Rules, codes}, "tests": {r.Tests, tests}} {
			slices.Sort(x[0])
			slices.Sort(x[1])
			if !slices.Equal(x[0], x[1]) {
				t.Errorf("%s: %v, want %v", name, x[0], x[1])
			}
		}
		return
	}
	t.Error("REQ-DATA-001 is gone")
}

func TestLoadRefuses(t *testing.T) {
	good := func() map[string]any {
		return map[string]any{"read": "2026-12-29",
			"sources":      []any{map[string]any{"id": "a", "title": "A", "owner": "O", "link": "https://example.org/a", "status": "plan", "date": "2026-01"}},
			"requirements": []any{map[string]any{"code": "REQ-A-001", "title": "T", "source": "a", "place": "page 1", "how": "Do it.", "kinds": []any{"Patient"}}}}
	}
	load := func(change func(source, req map[string]any)) error {
		g := good()
		change(g["sources"].([]any)[0].(map[string]any), g["requirements"].([]any)[0].(map[string]any))
		raw, _ := json.Marshal(g)
		_, err := Load(raw)
		return err
	}
	if err := load(func(_, _ map[string]any) {}); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(s, r map[string]any){
		"no such source":               func(_, r map[string]any) { r["source"] = "b" },
		"no page":                      func(_, r map[string]any) { delete(r, "place") },
		"no advice":                    func(_, r map[string]any) { delete(r, "how") },
		"nothing to show it":           func(_, r map[string]any) { delete(r, "kinds") },
		"both ours and theirs":         func(_, r map[string]any) { r["yours"] = true },
		"rules that no record reaches": func(_, r map[string]any) { delete(r, "kinds"); r["rules"] = []any{"NG-ID-001"} },
		"a made-up status":             func(s, _ map[string]any) { s["status"] = "soon" },
		"no link":                      func(s, _ map[string]any) { delete(s, "link") },
		"a link that is not https":     func(s, _ map[string]any) { s["link"] = "http://example.org" },
		"a start nobody is named for":  func(s, _ map[string]any) { s["from"] = "2027-01-01" },
		"a start that is not a date": func(s, _ map[string]any) {
			s["from"], s["reported"], s["reportedLink"] = "2027", "X", "https://example.org"
		},
		"a field we do not know": func(_, r map[string]any) { r["rulez"] = []any{"x"} },
	} {
		if load(change) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	g := good()
	g["requirements"] = append(g["requirements"].([]any), g["requirements"].([]any)[0])
	raw, _ := json.Marshal(g)
	if _, err := Load(raw); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("a repeated code: %v", err)
	}
}
