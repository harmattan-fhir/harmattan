package rules_test

import (
	"slices"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/patients"
)

type rec = map[string]any

func concept(pairs ...string) rec {
	var list []any
	for i := 0; i < len(pairs); i += 2 {
		list = append(list, rec{"system": pairs[i], "code": pairs[i+1]})
	}
	return rec{"coding": list, "text": "Invented"}
}

func TestCodeLists(t *testing.T) {
	const snomed, loinc, icd11, own = "http://snomed.info/sct", "http://loinc.org", "http://id.who.int/icd/release/11/mms", "https://example.org/own"
	p := load(t)
	lab := []any{concept("http://terminology.hl7.org/CodeSystem/observation-category", "laboratory")}
	vital := []any{concept("http://terminology.hl7.org/CodeSystem/observation-category", "vital-signs")}
	for _, c := range []struct {
		name string
		in   rec
		want []string
	}{
		{"a diagnosis in SNOMED CT", rec{"resourceType": "Condition", "code": concept(snomed, "61462000")}, nil},
		{"a diagnosis in ICD-11", rec{"resourceType": "Condition", "code": concept(icd11, "1F40")}, nil},
		{"a diagnosis in one yearly edition of ICD-11", rec{"resourceType": "Condition", "code": concept("http://id.who.int/icd/release/11/2026-01/mms", "1F40")}, nil},
		{"both its own code and a national one", rec{"resourceType": "Condition", "code": concept(own, "M1", icd11, "1F40")}, nil},
		{"a diagnosis in ICD-10", rec{"resourceType": "Condition", "code": concept("http://hl7.org/fhir/sid/icd-10", "B50")}, []string{"NG-DIAG-001"}},
		{"a diagnosis in words only", rec{"resourceType": "Condition", "code": rec{"text": "Malaria"}}, []string{"NG-DIAG-001"}},
		{"no diagnosis at all", rec{"resourceType": "Condition"}, []string{"NG-DIAG-001"}},
		{"a national list named with no code", rec{"resourceType": "Condition", "code": rec{"coding": []any{rec{"system": snomed}}}}, []string{"NG-DIAG-001"}},
		{"a diagnosis entered by mistake", rec{"resourceType": "Condition", "code": concept(own, "M1"), "verificationStatus": concept("http://terminology.hl7.org/CodeSystem/condition-ver-status", "entered-in-error")}, nil},

		{"a lab result in LOINC", rec{"resourceType": "Observation", "category": lab, "code": concept(loinc, "718-7")}, nil},
		{"a lab result in SNOMED CT", rec{"resourceType": "Observation", "category": lab, "code": concept(snomed, "38082009")}, nil},
		{"a lab result under its own code", rec{"resourceType": "Observation", "category": lab, "code": concept(own, "HB")}, []string{"NG-LAB-001"}},
		{"a vital sign under its own code", rec{"resourceType": "Observation", "category": vital, "code": concept(own, "BP")}, nil},
		{"no category", rec{"resourceType": "Observation", "code": concept(own, "BP")}, nil},
		{"a lab result entered by mistake", rec{"resourceType": "Observation", "status": "entered-in-error", "category": lab, "code": concept(own, "HB")}, nil},

		{"a LOINC number with two digits swapped", rec{"resourceType": "Observation", "category": lab, "code": concept(loinc, "781-7")}, []string{"NG-LAB-002"}},
		{"a wrong one on a vital sign", rec{"resourceType": "Observation", "category": vital, "code": concept(loinc, "8480-7")}, []string{"NG-LAB-002"}},
		{"a wrong one in a part of the result", rec{"resourceType": "Observation", "code": concept(loinc, "85354-9"), "component": []any{rec{"code": concept(loinc, "8480-6")}, rec{"code": concept(loinc, "8462-5")}}}, []string{"NG-LAB-002"}},
		{"a wrong one on a report", rec{"resourceType": "DiagnosticReport", "code": concept(loinc, "58410-3")}, []string{"NG-LAB-002"}},
		{"the example in LOINC's guide", rec{"resourceType": "DiagnosticReport", "code": concept(loinc, "12345-5")}, nil},
		{"a retired number LOINC itself got wrong", rec{"resourceType": "DiagnosticReport", "code": concept(loinc, "11491-6")}, nil},
		{"no check digit", rec{"resourceType": "DiagnosticReport", "code": concept(loinc, "58410")}, []string{"NG-LAB-002"}},
		{"letters", rec{"resourceType": "DiagnosticReport", "code": concept(loinc, "5841O-2")}, []string{"NG-LAB-002"}},
		{"another list's number", rec{"resourceType": "DiagnosticReport", "code": concept(own, "58410-3")}, nil},
	} {
		got := slices.DeleteFunc(codes(p.Check(read(t, c.in), patients.AsOf)), func(s string) bool { return s == "NG-KIND-001" })
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// None of these rules may make an unknown kind look checked.
	if got := codes(p.Check(read(t, rec{"resourceType": "Condition", "code": concept(snomed, "61462000")}), patients.AsOf)); !slices.Equal(got, []string{"NG-KIND-001"}) {
		t.Errorf("a diagnosis that names no guide: %v", got)
	}
}
