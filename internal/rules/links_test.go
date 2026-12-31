package rules_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Many patients behind one link must not make every dose slow.
func TestManyPatientsWithOneNumberStayQuick(t *testing.T) {
	const many = 4000
	p, in := load(t), []rules.Record{}
	for i := range many {
		in = append(in, rules.Record{Name: fmt.Sprint("p", i), Doc: i, Data: map[string]any{"resourceType": "Patient", "id": "1", "birthDate": "2026-01-01", "name": []any{map[string]any{"family": "Okafor"}}}})
	}
	for i := range many {
		in = append(in, rules.Record{Name: fmt.Sprint("d", i), Doc: many + i, Data: map[string]any{"resourceType": "Immunization", "patient": map[string]any{"reference": "Patient/1"}, "occurrenceDateTime": "2026-02-01"}})
	}
	from := time.Now()
	p.Check(in, from)
	if took := time.Since(from); took > 5*time.Second {
		t.Errorf("%d patients and %d doses took %s", many, many, took)
	}
}

// Two files each hold a patient and the same dose. The dose repeats only when they are one child.
func TestWhenTwoPatientsAreOneChild(t *testing.T) {
	name := func(v string) []any { return []any{map[string]any{"family": v}} }
	id := func(v string) []any {
		return []any{map[string]any{"system": "https://clinic.example/numbers", "value": v}}
	}
	a, b := "https://a.example/fhir/Patient/1", "https://b.example/fhir/Patient/1"
	type patient struct {
		url       string
		name, ids []any
	}
	for _, c := range []struct {
		what string
		in   []patient
		want int
	}{
		{"same name", []patient{{"", name("Okafor"), nil}, {"", name("Okafor"), nil}}, 2},
		{"same ID, new name", []patient{{"", name("Okafor"), id("7")}, {"", name("Bello"), id("7")}}, 2},
		{"empty ID list, other name", []patient{{"", name("Okafor"), []any{}}, {"", name("Bello"), []any{}}}, 0},
		{"blank ID, other name", []patient{{"", name("Okafor"), id(" ")}, {"", name("Bello"), id(" ")}}, 0},
		{"blank ID, same name", []patient{{"", name("Okafor"), id("")}, {"", name("Okafor"), id("")}}, 2},
		{"empty name list", []patient{{"", []any{}, nil}, {"", []any{}, nil}}, 0},
		{"blank name", []patient{{"", name(" "), nil}, {"", name(" "), nil}}, 0},
		{"no name yet", []patient{{"", []any{map[string]any{"use": "temp"}}, nil}, {"", []any{map[string]any{"use": "temp"}}, nil}}, 0},
		{"no name yet, same ID", []patient{{"", []any{map[string]any{"use": "temp"}}, id("7")}, {"", name("Okafor"), id("7")}}, 2},
		{"given name only", []patient{{"", []any{map[string]any{"given": []any{"Ada"}}}, nil}, {"", []any{map[string]any{"given": []any{"Ada"}}}, nil}}, 2},
		{"whole name as text", []patient{{"", []any{map[string]any{"text": "Baby of Ada"}}, nil}, {"", []any{map[string]any{"text": "Baby of Ada"}}, nil}}, 2},
		{"one address", []patient{{a, name("Okafor"), nil}, {"", name("Okafor"), nil}}, 2},
		{"two addresses", []patient{{a, name("Okafor"), nil}, {b, name("Okafor"), nil}}, 0},
		{"two addresses, same ID", []patient{{a, name("Okafor"), id("7")}, {b, name("Okafor"), id("7")}}, 0},
		{"no address between two", []patient{{"", name("Okafor"), nil}, {a, name("Okafor"), nil}, {b, name("Okafor"), nil}}, 2},
		{"two temporary addresses", []patient{{"urn:uuid:1", name("Okafor"), nil}, {"urn:uuid:2", name("Okafor"), nil}}, 2},
	} {
		in := []rules.Record{}
		for i, p := range c.in {
			data := map[string]any{"resourceType": "Patient", "id": "1", "birthDate": "2026-01-01", "name": p.name}
			if p.ids != nil {
				data["identifier"] = p.ids
			}
			in = append(in, rules.Record{Name: fmt.Sprint("p", i), Doc: i, URL: p.url, Data: data},
				rules.Record{Name: fmt.Sprint("d", i), Doc: i, Data: map[string]any{
					"resourceType": "Immunization", "status": "completed", "patient": map[string]any{"reference": "Patient/1"}, "occurrenceDateTime": "2026-02-01",
					"vaccineCode": map[string]any{"coding": []any{map[string]any{"system": "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local-cs", "code": "IMMZ.Z.DE4"}}},
				}})
		}
		got := 0
		for _, r := range load(t).Check(in, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)) {
			for _, f := range r.Findings {
				if f.Code == "NG-VAX-007" {
					got++
				}
			}
		}
		if got != c.want {
			t.Errorf("%s: %d doses called repeats, want %d", c.what, got, c.want)
		}
	}
}
