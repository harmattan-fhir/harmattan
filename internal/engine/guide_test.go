package engine

import (
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// NPHCDA's own guide came first, and its content moved into Nigeria Core. The records we invent follow the newer one.
func TestInventedRecordsFollowNigeriaCore(t *testing.T) {
	made := map[string]any{"facilities": patients.Facilities()}
	for _, s := range patients.Situations() {
		made[s.Code] = s.Records
	}
	r := rand.New(rand.NewPCG(1, 2))
	made["child"], made["dose"], made["phone"] = patients.Child(r, "H-1"), patients.Dose("Patient/1", "2026-03-15", "D-1"), patients.Phone(r)
	many, err := patients.Bundle(5, 7)
	if err != nil {
		t.Fatal(err)
	}
	made["bundle"] = json.RawMessage(many)
	for name, x := range made {
		raw, err := json.Marshal(x)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "nphcda.gov.ng") {
			t.Errorf("%s still names the older immunisation guide", name)
		}
	}
}

func TestInventedFacilitiesPass(t *testing.T) {
	for _, r := range patients.Facilities() {
		for _, x := range check(t, one(r)) {
			for _, f := range x.Findings {
				if strings.HasPrefix(f.Code, "FHIR-") {
					t.Errorf("%s %s: %s %s %s", r["resourceType"], r["id"], f.Code, f.Where, f.Detail)
				}
			}
		}
	}
}

// Software built on the older guide keeps the answers it had.
func TestTheOlderGuideStillWorks(t *testing.T) {
	const now, before = "https://fhir-ig.digitalhealth.gov.ng/", "https://nphcda.gov.ng/ig/"
	const ids = before + "ValueSet/patient-identifier-cs"
	older := strings.NewReplacer(
		now+"StructureDefinition/ng-patient", before+"StructureDefinition/NgImmPatient",
		now+"StructureDefinition/ng-immunization", before+"StructureDefinition/NgImmImmunization",
		now+"StructureDefinition/ng-administrative-ward", before+"StructureDefinition/nigeria-administrative-ward",
		now+"CodeSystem/ng-patient-identifier-type-cs", ids, now+"identifier/nin", ids, now+"identifier/mobile", ids,
		now+"CodeSystem/ng-vaccine-local-cs", before+"CodeSystem/ng-vaccine-local")
	seen := 0
	for _, s := range patients.Situations() {
		if !patients.Basic(s) {
			continue
		}
		raw, _ := json.Marshal(s.Document())
		if !strings.Contains(string(raw), now) {
			continue // it names no guide
		}
		old := older.Replace(string(raw))
		if strings.Contains(old, now) || !strings.Contains(old, before) {
			t.Fatalf("%s: the older record was not written well", s.Code)
		}
		seen++
		res := check(t, old)
		if got := string(worst(res)); got != s.Expect {
			t.Errorf("%s: %s, not %s", s.Code, got, s.Expect)
		}
		for _, code := range s.Rules {
			if !slices.ContainsFunc(res, func(r rules.Result) bool {
				return slices.ContainsFunc(r.Findings, func(f rules.Finding) bool { return f.Code == code })
			}) {
				t.Errorf("%s: %s did not speak", s.Code, code)
			}
		}
	}
	if seen < 15 {
		t.Fatalf("only %d situations", seen)
	}
}

// The national list also holds the day a mosquito net was given. It is not a vaccine, so it has no lot or expiry.
func TestTheNetOnTheVaccineListIsAccepted(t *testing.T) {
	net := coreDose()
	delete(net, "lotNumber")
	delete(net, "expirationDate")
	net["vaccineCode"] = obj{"coding": []any{obj{"system": "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local-cs", "code": "IMMZ.Z.DE30"}}}
	res := check(t, inBundle(corePatient(), net))
	if worst(res) != rules.Accept {
		t.Errorf("a net from the national list: %+v", res)
	}
	net["vaccineCode"].(obj)["coding"].([]any)[0].(obj)["code"] = "IMMZ.Z.DE31"
	if worst(check(t, inBundle(corePatient(), net))) != rules.Reject {
		t.Error("a code that is not on the list was not rejected")
	}
}

// Beside a real vaccine, the net code must not hide the checks that vaccine needs, whichever comes first.
func TestTheNetDoesNotHideAVaccine(t *testing.T) {
	const list = "https://fhir-ig.digitalhealth.gov.ng/CodeSystem/ng-vaccine-local-cs"
	for _, order := range [][]any{{"IMMZ.Z.DE30", "IMMZ.Z.DE11"}, {"IMMZ.Z.DE11", "IMMZ.Z.DE30"}} {
		d := coreDose()
		delete(d, "lotNumber")
		d["vaccineCode"] = obj{"coding": []any{obj{"system": list, "code": order[0]}, obj{"system": list, "code": order[1]}}}
		res := check(t, inBundle(corePatient(), d))
		for _, want := range []string{"NG-VAX-005", "NG-VAX-006"} { // no lot number, and a second dose with no first
			if !slices.ContainsFunc(res, func(r rules.Result) bool {
				return slices.ContainsFunc(r.Findings, func(f rules.Finding) bool { return f.Code == want })
			}) {
				t.Errorf("%v: %s did not speak", order, want)
			}
		}
	}
}
