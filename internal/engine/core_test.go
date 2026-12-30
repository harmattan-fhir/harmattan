package engine

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

type obj = map[string]any

const core = "https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/"

func coreFlag() obj {
	return obj{"resourceType": "Flag", "id": "f", "meta": obj{"profile": []any{core + "ng-flag"}}, "status": "active",
		"category": []any{obj{"text": "Immunization alert"}}, "code": obj{"text": "Third dose is overdue"},
		"subject": obj{"reference": "Patient/p"}, "author": obj{"reference": "Practitioner/a"}}
}

func corePatient() obj {
	return obj{"resourceType": "Patient", "id": "p", "active": true, "gender": "female", "birthDate": "2025-05-01",
		"meta": obj{"profile": []any{core + "ng-patient"}, "lastUpdated": "2025-12-01T09:00:00+01:00"},
		"name": []any{obj{"family": "Invented", "given": []any{"Ada"}}},
		"identifier": []any{obj{"system": "https://fhir-ig.digitalhealth.gov.ng/identifier/nin", "value": "00000000001",
			"type": obj{"coding": []any{obj{"system": "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-patient-identifier-type-cs", "code": "NIN"}}}}},
		"address": []any{obj{"district": "la-ikeja", "state": "LA"}}}
}

func coreDose() obj {
	return obj{"resourceType": "Immunization", "id": "d", "meta": obj{"profile": []any{core + "ng-immunization"}}, "status": "completed",
		"vaccineCode":        obj{"coding": []any{obj{"system": "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local-cs", "code": "IMMZ.Z.DE4", "display": "Pentavalent 1"}}},
		"patient":            obj{"reference": "Patient/p"},
		"occurrenceDateTime": "2025-07-01", "lotNumber": "INVENTED-1", "expirationDate": "2027-01-01",
		"doseQuantity": obj{"value": 0.5, "unit": "mL", "system": "http://unitsofmeasure.org", "code": "mL"}}
}

func inBundle(records ...obj) string {
	var entries []any
	for _, r := range records {
		entries = append(entries, obj{"fullUrl": "https://example.org/" + r["resourceType"].(string) + "/" + r["id"].(string), "resource": r})
	}
	raw, _ := json.Marshal(obj{"resourceType": "Bundle", "type": "collection", "entry": entries})
	return string(raw)
}

func one(r obj) string { raw, _ := json.Marshal(r); return string(raw) }

func worst(res []rules.Result) rules.Answer {
	for _, a := range []rules.Answer{rules.Reject, rules.NotChecked, rules.Flag} {
		if slices.ContainsFunc(res, func(r rules.Result) bool { return r.Answer == a }) {
			return a
		}
	}
	return rules.Accept
}

// A record that names Nigeria Core is held to it.
func TestNigeriaCore(t *testing.T) {
	without := func(r obj, part string) obj { r = maps.Clone(r); delete(r, part); return r }
	with := func(r obj, part string, v any) obj { r = maps.Clone(r); r[part] = v; return r }
	profile := func(p ...any) obj { return obj{"profile": p, "lastUpdated": "2025-12-01T09:00:00+01:00"} }
	madeUp := coreDose()
	madeUp["vaccineCode"].(obj)["coding"].([]any)[0].(obj)["code"] = "zz-made-up"
	oldList := coreDose()
	oldList["vaccineCode"].(obj)["coding"].([]any)[0].(obj)["system"] = "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local"
	for name, x := range map[string]struct {
		raw  string
		want rules.Answer
		code string
	}{
		"a patient":                    {one(corePatient()), rules.Accept, ""},
		"a dose and its patient":       {inBundle(corePatient(), coreDose()), rules.Accept, ""},
		"a kind only the guide covers": {one(coreFlag()), rules.Accept, ""},
		"the same in a bundle":         {inBundle(corePatient(), coreFlag()), rules.Accept, ""},

		"without what the guide demands":  {one(without(coreFlag(), "category")), rules.Reject, "FHIR-002"},
		"the same fault in a bundle":      {inBundle(corePatient(), without(coreFlag(), "category")), rules.Reject, "FHIR-002"},
		"a vaccine code nobody published": {one(madeUp), rules.Reject, ""},
		"the vaccine list's old name":     {one(oldList), rules.Reject, "FHIR-005"},
		"a dose with no amount":           {one(without(coreDose(), "doseQuantity")), rules.Reject, "FHIR-002"},

		// Clinics meet these every day, so they stay flags whichever guide is named.
		"a patient with no ID":           {one(without(corePatient(), "identifier")), rules.Flag, "NG-ID-002"},
		"a dose for a patient with none": {inBundle(without(corePatient(), "identifier"), coreDose()), rules.Flag, "NG-ID-002"},

		// Nothing here was checked against Nigerian rules, so none of it may pass.
		"no guide named":                {one(without(coreFlag(), "meta")), rules.NotChecked, "NG-KIND-001"},
		"a profile the guide lacks":     {one(with(coreFlag(), "meta", profile(core+"ng-made-up"))), rules.NotChecked, "FHIR-010"},
		"a guide we do not hold":        {one(with(coreFlag(), "meta", profile("https://example.org/StructureDefinition/flag"))), rules.NotChecked, "NG-KIND-001"},
		"one we hold and one we do not": {one(with(coreFlag(), "meta", profile(core+"ng-flag", "https://example.org/StructureDefinition/flag"))), rules.NotChecked, "FHIR-010"},
		"another version of the guide":  {one(with(coreFlag(), "meta", profile(core+"ng-flag|9.9.9"))), rules.NotChecked, "NG-KIND-001"},
		"another kind's profile":        {one(with(coreFlag(), "meta", profile(core+"ng-goal"))), rules.Reject, ""},
		"only the plain standard":       {one(with(coreFlag(), "meta", profile("http://hl7.org/fhir/StructureDefinition/Flag"))), rules.NotChecked, "NG-KIND-001"},
	} {
		res := check(t, x.raw)
		if got := worst(res); got != x.want || (x.code != "" && !slices.Contains(codes(res), x.code)) {
			t.Errorf("%s: %s %v, want %s %s", name, got, codes(res), x.want, x.code)
		}
	}
}

func coreTest() obj {
	return obj{"resourceType": "Observation", "id": "o", "meta": obj{"profile": []any{core + "ng-observation-results-laboratory-pathology"}},
		"status": "final", "subject": obj{"reference": "Patient/p"}, "performer": []any{obj{"display": "Invented Laboratory"}},
		"effectiveDateTime": "2025-12-01",
		"category":          []any{obj{"coding": []any{obj{"system": "http://terminology.hl7.org/CodeSystem/observation-category", "code": "laboratory", "display": "Laboratory"}}}},
		"code":              obj{"text": "Haemoglobin", "coding": []any{obj{"system": "http://loinc.org", "code": "718-7"}}},
		"valueQuantity":     obj{"value": 11.2, "unit": "g/dL", "system": "http://unitsofmeasure.org", "code": "g/dL"}}
}

func coreMedicine() obj {
	return obj{"resourceType": "MedicationRequest", "id": "m", "meta": obj{"profile": []any{core + "ng-medication-request"}},
		"status": "active", "intent": "order", "subject": obj{"reference": "Patient/p"}, "authoredOn": "2025-12-01",
		"medicationReference": obj{"reference": "Medication/x"}, "requester": obj{"display": "Invented Nurse"},
		"dosageInstruction": []any{obj{"text": "One tablet, three times a day, for 3 days"}}}
}

// Whatever is recorded for a baby with no name, or a person with no ID or one name, is as usable as they are.
func TestCareFollowsItsPatient(t *testing.T) {
	change := func(f func(p obj)) obj {
		p := corePatient()
		f(p)
		return p
	}
	people := map[string]obj{
		"no name":     change(func(p obj) { delete(p, "name") }),
		"no ID":       change(func(p obj) { delete(p, "identifier") }),
		"one name":    change(func(p obj) { p["name"] = []any{obj{"family": "Invented"}} }),
		"no guide":    change(func(p obj) { delete(p, "name"); delete(p["meta"].(obj), "profile") }),
		"at a clinic": change(func(p obj) { delete(p, "name"); p["managingOrganization"] = obj{"reference": "Organization/x"} }),
		"one clinic, named two ways": change(func(p obj) {
			delete(p, "name")
			p["managingOrganization"] = obj{"reference": "Organization/o"}
			p["generalPractitioner"] = []any{obj{"reference": "https://clinic.example.org/Organization/o"}}
		}),
		"named doctor": change(func(p obj) { delete(p, "name"); p["generalPractitioner"] = []any{obj{"display": "Invented Doctor"}} }),
	}
	alert := coreFlag()
	alert["author"] = obj{"reference": "Patient/p"}
	for who, p := range people {
		for what, r := range map[string]obj{"a blood test": coreTest(), "a prescription": coreMedicine(), "an alert, by the patient": alert, "a dose": coreDose()} {
			res := check(t, inBundle(p, r))
			if got := worst(res); got != rules.Flag {
				t.Errorf("%s for a patient with %s: %s %+v", what, who, got, res)
			}
		}
	}

	// A patient who is wrong still stops what points to them, and the answer says where to look.
	for name, x := range map[string]struct {
		patient obj
		where   string
	}{
		"a part the guide needs": {change(func(p obj) {
			delete(p, "name")
			delete(p["meta"].(obj), "lastUpdated")
			delete(p["meta"].(obj), "profile")
		}), "Patient.meta"},
		"an ID in another guide's style": {change(func(p obj) {
			delete(p["meta"].(obj), "profile")
			p["identifier"] = []any{obj{"system": "https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs", "value": "00000000001",
				"type": obj{"coding": []any{obj{"system": "https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs", "code": "NIN"}}}}}
		}), "Patient.identifier"},
	} {
		res := check(t, inBundle(x.patient, coreTest()))
		said := slices.ContainsFunc(res[1].Findings, func(f rules.Finding) bool { return f.Code == "FHIR-007" && strings.Contains(f.Detail, x.where) })
		if res[1].Answer != rules.Reject || !said {
			t.Errorf("%s: %+v", name, res[1])
		}
	}
}

// Nigeria renamed its vaccine list in December 2026. The refusal must say so, or nobody could guess the fix.
func TestRenamedList(t *testing.T) {
	d := coreDose()
	d["vaccineCode"].(obj)["coding"].([]any)[0].(obj)["system"] = "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local"
	for name, raw := range map[string]string{"alone": one(d), "in a bundle": inBundle(corePatient(), d)} {
		told := false
		for _, r := range check(t, raw) {
			for _, f := range r.Findings {
				told = told || f.Code == "FHIR-005" && strings.HasSuffix(f.Detail, "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local-cs")
			}
		}
		if !told {
			t.Errorf("%s: nothing says where the list went", name)
		}
	}
	d["vaccineCode"].(obj)["coding"].([]any)[0].(obj)["system"] = "https://example.org/ng-vaccine-local"
	for _, r := range check(t, one(d)) {
		for _, f := range r.Findings {
			if strings.Contains(f.Detail, "renamed") {
				t.Error("another list is called renamed")
			}
		}
	}
}

// Set CORE_EXAMPLES to a folder of the example records published with Nigeria Core. None may be refused,
// except doses that still use the vaccine list's old name, and every one that names a profile must be fully checked.
// Some published doses are dated in early 2027, so they are read as of a later day.
func TestNigeriaCoreExamples(t *testing.T) {
	dir := os.Getenv("CORE_EXAMPLES")
	if dir == "" {
		t.Skip("set CORE_EXAMPLES to run")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Fatal("no examples there")
	}
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	count, renamed := map[rules.Answer]int{}, 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var b intake.Batch
		if err := b.Add(filepath.Base(f), raw); err != nil {
			t.Fatal(err)
		}
		res := e.Check(context.Background(), b, time.Date(2027, 5, 1, 12, 0, 0, 0, time.UTC))
		got := worst(res)
		count[got]++
		if strings.Contains(string(raw), `CodeSystem/ng-vaccine-local"`) && got == rules.Reject && !slices.ContainsFunc(res, func(r rules.Result) bool {
			return slices.ContainsFunc(r.Findings, func(f rules.Finding) bool { return f.Answer == rules.Reject && f.Code != "FHIR-005" })
		}) {
			renamed++
			continue
		}
		unread := false // a record that names a profile we hold must be checked in full
		for i, r := range b.Records {
			unread = unread || res[i].Answer == rules.NotChecked && e.guided(r.Data) != ""
		}
		if got == rules.Reject || unread {
			t.Errorf("%s: %s %v", filepath.Base(f), got, codes(res))
		} else if got != rules.Accept {
			t.Logf("%s: %s %v", filepath.Base(f), got, codes(res))
		}
	}
	t.Logf("%d examples: %v; %d use the vaccine list's old name", len(files), count, renamed)
}
