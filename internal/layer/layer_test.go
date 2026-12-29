package layer_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/layer"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/standard"
	"github.com/harmattan-fhir/harmattan/packs"
)

type m = map[string]any

var base = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

func begin(t testing.TB) (*rules.Pack, *standard.Checker) {
	t.Helper()
	e, err := base()
	if err != nil {
		t.Fatal(err)
	}
	return e.Pack, e.Standard.(*standard.Checker)
}

// example is the pack in the documents, ready to be spoilt.
func example(t testing.TB) m {
	t.Helper()
	raw, err := os.ReadFile("../../packs/example/outreach.json")
	if err != nil {
		t.Fatal(err)
	}
	var x m
	if err := json.Unmarshal(raw, &x); err != nil {
		t.Fatal(err)
	}
	return x
}

func change(x m) m { return x["change"].([]any)[0].(m) }
func added(x m) m  { return x["add"].([]any)[0].(m) }

func apply(t testing.TB, all ...m) (*rules.Pack, error) {
	t.Helper()
	p, c := begin(t)
	var ls []layer.Layer
	for _, x := range all {
		raw, _ := json.Marshal(x)
		l, err := layer.Parse(raw)
		if err != nil {
			return nil, err
		}
		ls = append(ls, l)
	}
	return layer.Apply(p, ls, c.Fields())
}

func schema(t testing.TB) *jsonschema.Resolved {
	t.Helper()
	var s jsonschema.Schema
	if err := json.Unmarshal(packs.Schema, &s); err != nil {
		t.Fatal(err)
	}
	r, err := s.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExample(t *testing.T) {
	national, _ := begin(t)
	was := national.ID()
	p, err := apply(t, example(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema(t).Validate(example(t)); err != nil {
		t.Error("schema:", err)
	}
	if want := "ng-national 1.0.0 + ng-immunisation 1.0.0 + ng-medicines 1.0.0 + ng-insurance 1.0.0 + ng-codes 1.0.0 + example-outreach 1.0.0"; p.Title() != want {
		t.Error(p.Title())
	}
	if p.ID() == was || national.ID() != was || len(p.Rules) != len(national.Rules)+1 {
		t.Error("the ID or the national pack is wrong")
	}
	if r, _ := national.Find("NG-VAX-005"); r.Answer != rules.Flag {
		t.Error("the national pack was changed in place")
	}
	if r, _ := p.Find("NG-VAX-005"); r.Answer != rules.Reject || r.From != "example-outreach 1.0.0" {
		t.Error(r)
	}
}

func TestAnswers(t *testing.T) {
	p, err := apply(t, example(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		rec  m
		want string // for our rule: "" means it did not speak
	}{
		{"a phone", m{"resourceType": "Patient", "telecom": []any{m{"system": "phone", "value": "08012345678"}}}, ""},
		{"a phone kept as an ID", m{"resourceType": "Patient", "identifier": []any{m{"value": "08012345678", "type": m{"coding": []any{m{"code": "MOBILE"}}}}}}, ""},
		{"no phone", m{"resourceType": "Patient"}, "flag"},
		{"a phone with two labels", m{"resourceType": "Patient", "identifier": []any{m{"value": "1", "type": m{"coding": []any{m{"code": "MRN"}, m{"code": "MOBILE"}}}}}}, ""},
		{"a dose", m{"resourceType": "Immunization"}, ""},
	} {
		raw, _ := json.Marshal(c.rec)
		var b intake.Batch
		if err := b.Add("x.json", raw); err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, f := range p.Check(b.Records, patients.AsOf)[0].Findings {
			if f.Code == "EXA-PHONE-001" {
				got = string(f.Answer)
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestBrokenPacks(t *testing.T) {
	for _, c := range []struct {
		name, want string
		schema     bool // the schema alone can see it
		spoil      func(m)
	}{
		{"a typing mistake in a word", "cannot be read", true, func(x m) { x["chnage"] = []any{} }},
		{"no version", "needs a version", true, func(x m) { delete(x, "version") }},
		{"a made-up layer", "programme", true, func(x m) { x["layer"] = "national" }},
		{"nothing in it", "changes nothing", true, func(x m) { delete(x, "change"); delete(x, "add") }},
		{"no national version", "which national rules", true, func(x m) { delete(x["needs"].(m), "ng-national") }},
		{"another national version", "another version", false, func(x m) { x["needs"].(m)["ng-national"] = "0.0.9" }},
		{"a pack that is not here", "not here", false, func(x m) { x["needs"].(m)["referral"] = "1.0.0" }},
		{"a rule from a pack it does not name", "must name ng-immunisation", false, func(x m) { delete(x["needs"].(m), "ng-immunisation") }},
		{"our own name", "two packs", false, func(x m) { x["pack"] = "ng-national" }},
		{"a rule that is not there", "not a rule it can change", false, func(x m) { change(x)["code"] = "NG-VAX-099" }},
		{"a FHIR rule", "not a rule it can change", false, func(x m) { change(x)["code"] = "FHIR-001" }},
		{"what nobody checks", "never a pass", false, func(x m) { change(x)["code"] = "NG-KIND-001" }},
		{"switching a rule off", "flag or reject", true, func(x m) { change(x)["answer"] = "accept" }},
		{"gentler with no reason", "exception", false, func(x m) { change(x)["code"], change(x)["answer"] = "NG-VAX-003", "flag" }},
		{"a change with no source", "source", true, func(x m) { delete(change(x), "source") }},
		{"a change that keeps the old advice", "a fix", true, func(x m) { delete(change(x), "fix") }},
		{"a change with no date", "date", true, func(x m) { delete(change(x), "date") }},
		{"a review by nobody", "clinician", true, func(x m) { added(x)["review"] = "reviewed" }},
		{"a made-up review", "review status", true, func(x m) { added(x)["review"] = "approved" }},
		{"our own code", "NG and FHIR are taken", true, func(x m) { added(x)["code"] = "NG-PHONE-009" }},
		{"a kind we do not check", `"kind" must be one of Patient`, true, func(x m) { added(x)["kind"] = "Encounter" }},
		{"a part FHIR does not have", "no part called", false, func(x m) { added(x)["part"] = "telcom" }},
		{"a misspelt field", "telcom", false, func(x m) { added(x)["check"] = "telcom.exists()" }},
		{"not FHIRPath", "not valid", false, func(x m) { added(x)["check"] = "telecom.where(" }},
		{"a check that prints", "trace", false, func(x m) { added(x)["check"] = "telecom.trace('x').exists()" }},
		{"a check that prints, quoted", "trace", false, func(x m) { added(x)["check"] = "telecom.`trace` ('x').exists()" }},
		{"a huge check", "2000", true, func(x m) { added(x)["check"] = strings.Repeat("(", 2001) }},
		{"a check that gives text", "true or false", false, func(x m) { added(x)["check"] = "telecom.value" }},
		{"always fine", "bad example", false, func(x m) { added(x)["check"] = "true" }},
		{"never fine", "good example", false, func(x m) { added(x)["check"] = "false" }},
		{"no good example", `"good" example`, true, func(x m) { delete(added(x), "good") }},
		{"a hidden character", "hidden", false, func(x m) { added(x)["title"] = "a\u001b[31mb" }},
		{"text that runs backwards", "hidden", false, func(x m) { change(x)["why"] = "a\u202eb" }},
		{"pretending to be ours", "leave out from", true, func(x m) { added(x)["from"] = "ng-national 1.0.0" }},
	} {
		x := example(t)
		c.spoil(x)
		_, err := apply(t, x)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
		if seen := schema(t).Validate(x) != nil; seen != c.schema {
			t.Errorf("%s: schema refused it: %v, want %v", c.name, seen, c.schema)
		}
	}
	if _, err := layer.Parse(make([]byte, layer.Most+1)); err == nil {
		t.Error("a huge file was read")
	}
	if _, err := layer.Parse([]byte(`{} {}`)); err == nil {
		t.Error("two packs in one file were read")
	}
}

func TestLayersTogether(t *testing.T) {
	make := func(name, level, answer string) m {
		x := example(t)
		x["pack"], x["layer"] = name, level
		change(x)["answer"], change(x)["source"] = answer, name+" manual"
		delete(x, "add")
		return x
	}
	// The state speaks last, whichever file comes first.
	state := make("a-state", "state", "flag")
	change(state)["exception"] = "Old cards are entered here."
	for _, order := range [][]m{{state, make("z-programme", "programme", "reject")}, {make("z-programme", "programme", "reject"), state}} {
		change(state)["exception"] = "Old cards are entered here."
		state["needs"].(m)["z-programme"] = "1.0.0"
		p, err := apply(t, order...)
		if err != nil {
			t.Fatal(err)
		}
		if r, _ := p.Find("NG-VAX-005"); r.Answer != rules.Flag || r.From != "a-state 1.0.0" || !strings.Contains(r.Why, "Old cards") {
			t.Error(r)
		}
	}
	// Undoing a programme's stricter answer also needs a reason.
	delete(change(state), "exception")
	if _, err := apply(t, state, make("z-programme", "programme", "reject")); err == nil || !strings.Contains(err.Error(), "exception") {
		t.Error(err)
	}
	// Equals that disagree stop, and both sources are shown.
	_, err := apply(t, make("one", "programme", "reject"), make("two", "programme", "flag"))
	if err == nil || !strings.Contains(err.Error(), "one manual") || !strings.Contains(err.Error(), "two manual") {
		t.Error(err)
	}
	if _, err := apply(t, make("one", "programme", "reject"), make("two", "programme", "reject")); err != nil {
		t.Error(err)
	}
	if _, err := apply(t, make("one", "programme", "reject"), make("one", "state", "reject")); err == nil {
		t.Error("one name was used twice")
	}
	x := example(t)
	x["pack"] = "copy"
	delete(x, "change")
	if _, err := apply(t, example(t), x); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Error(err)
	}
}

// A check that breaks on one record is "not checked", never a pass.
func TestCheckThatBreaks(t *testing.T) {
	x := example(t)
	added(x)["check"] = "telecom.value.startsWith('0')" // breaks when there are two
	p, err := apply(t, x)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(m{"resourceType": "Patient", "telecom": []any{m{"system": "phone", "value": "08012345678"}, m{"system": "phone", "value": "08012345679"}}})
	var b intake.Batch
	if err := b.Add("x.json", raw); err != nil {
		t.Fatal(err)
	}
	res := p.Check(b.Records, patients.AsOf)[0]
	i := slices.IndexFunc(res.Findings, func(f rules.Finding) bool { return f.Code == "EXA-PHONE-001" })
	if i < 0 || res.Findings[i].Answer != rules.NotChecked || res.Answer == rules.Accept || strings.Contains(res.Findings[i].Detail, "080") {
		t.Error(res)
	}
}

// A slow check must end, and must never look like a pass.
func TestSlowCheck(t *testing.T) {
	x := example(t)
	added(x)["check"] = "telecom.where(system = 'phone').exists() and (identifier.count() < 50 or identifier.where(%resource.identifier.where(%resource.identifier.where(value != 'x').count() > 1).count() > 1).count() > 1)"
	p, err := apply(t, x)
	if err != nil {
		t.Fatal(err)
	}
	var ids []any
	for range 3000 {
		ids = append(ids, m{"value": "1"})
	}
	raw, _ := json.Marshal(m{"resourceType": "Patient", "telecom": []any{m{"system": "phone"}}, "identifier": ids})
	var b intake.Batch
	if err := b.Add("x.json", raw); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res := p.Check(b.Records, patients.AsOf)[0]
	took := time.Since(start)
	i := slices.IndexFunc(res.Findings, func(f rules.Finding) bool { return f.Code == "EXA-PHONE-001" })
	if i < 0 || res.Findings[i].Answer != rules.NotChecked {
		t.Error("a check that ran out of time was not reported")
	}
	if took > 3*time.Second {
		t.Error("it took", took)
	}
	t.Log(took)
}

// Every built-in situation still gets its own answer when an unrelated pack is on top.
func TestSituationsUnderALayer(t *testing.T) {
	x := example(t)
	delete(x, "change")
	p, err := apply(t, x)
	if err != nil {
		t.Fatal(err)
	}
	national, _ := begin(t)
	for _, s := range patients.Situations() {
		raw, _ := json.Marshal(s.Document())
		var b intake.Batch
		if err := b.Add(s.Code, raw); err != nil {
			t.Fatal(err)
		}
		with, without := p.Check(b.Records, patients.AsOf), national.Check(b.Records, patients.AsOf)
		for i := range with {
			kept := slices.DeleteFunc(slices.Clone(with[i].Findings), func(f rules.Finding) bool { return f.Code == "EXA-PHONE-001" })
			if len(kept) != len(without[i].Findings) {
				t.Error(s.Code)
			}
		}
	}
}

func TestCompare(t *testing.T) {
	national, _ := begin(t)
	p, err := apply(t, example(t))
	if err != nil {
		t.Fatal(err)
	}
	a, b := rules.Saved{Rules: national.Rules}, rules.Saved{Rules: p.Rules}
	if d := rules.Compare(a, a); len(d) != 0 {
		t.Error(d)
	}
	d := rules.Compare(a, b)
	if len(d) != 2 || d[0].What != "added" || d[1].What != "changed" || !strings.Contains(d[1].Detail, "from flag to reject") {
		t.Error(d)
	}
	if d := rules.Compare(b, a); d[0].What != "removed" {
		t.Error(d)
	}
}
