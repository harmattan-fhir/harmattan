package privacy_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/privacy"
)

func read(t *testing.T, text string) intake.Batch {
	t.Helper()
	b := intake.Batch{Invented: true}
	if err := b.Add("r", []byte(text)); err != nil {
		t.Fatal(err)
	}
	return b
}

// person builds an unmarked patient. The details are made up, but have the form of real ones.
func person(extra string) string {
	return `{"resourceType":"Patient","name":[{"family":"ZZOkoro","given":["ZZNgozi"]}],"birthDate":"1988-05-02"` + extra + `}`
}

func TestWarns(t *testing.T) {
	const mobile = `,"telecom":[{"system":"phone","value":"+234 803 592 7461"}]`
	for _, c := range []struct {
		name, text string
		want       bool
	}{
		{"name, birth date and phone", person(mobile), true},
		{"phone kept as an identifier", person(`,"identifier":[{"value":"08035927461"}]`), true},
		{"name, birth date and national ID", person(`,"identifier":[{"type":{"coding":[{"code":"NIN"}]},"value":"73920586143"}]`), true},
		{"name, birth date and street", person(`,"address":[{"line":["4 ZZ Street"]}]`), true},
		{"name, birth date and email", person(`,"telecom":[{"value":"zz@clinic.ng"}]`), true},
		{"name and birth date only", person(""), false},
		{"a birth year only", strings.Replace(person(mobile), "1988-05-02", "1988", 1), false},
		{"an example email", person(`,"telecom":[{"value":"zz@example.org"}]`), false},
		{"a toll-free number", person(`,"telecom":[{"value":"08000000101"}]`), false},
		{"a typed-in number", person(`,"telecom":[{"value":"08012345678"}]`), false},
		{"a pretend name", strings.Replace(person(mobile), "ZZNgozi", "Test", 1), false},
		{"HL7's test label", person(mobile + `,"meta":{"security":[{"code":"HTEST"}]}`), false},
		{"our own mark", person(mobile + `,"meta":{"tag":[{"code":"invented-by-harmattan"}]}`), false},
		{"inside another record", `{"resourceType":"Immunization","contained":[` + person(mobile) + `]}`, true},
		{"odd shapes", `{"resourceType":"Patient","name":"x","telecom":[1,null],"address":{},"identifier":[{"value":7}],"meta":[]}`, false},
	} {
		w := privacy.Check(read(t, c.text).Records).Warning()
		if (w != "") != c.want {
			t.Errorf("%s: %q", c.name, w)
		}
		for _, no := range []string{"ZZ", "803", "7461", "73920586143", "1988"} {
			if strings.Contains(w, no) {
				t.Errorf("%s: the warning repeats the record: %q", c.name, w)
			}
		}
	}
}

func TestACrowdLooksLikeAnExport(t *testing.T) {
	for n, want := range map[int]bool{privacy.Crowd - 1: false, privacy.Crowd: true} {
		var lines []string
		for i := range n {
			lines = append(lines, strings.Replace(person(""), "ZZOkoro", fmt.Sprint("ZZ", string(rune('a'+i))), 1))
		}
		if got := privacy.Check(read(t, strings.Join(lines, "\n")).Records).Found(); got != want {
			t.Errorf("%d people: %v", n, got)
		}
	}
}

// Everything Harmattan invents must pass even when its mark is ignored, or nobody could share it.
func TestInventedPatientsNeverLookReal(t *testing.T) {
	for _, s := range patients.Situations() {
		raw, err := json.Marshal(s.Document())
		if err != nil {
			t.Fatal(err)
		}
		if b := read(t, string(raw)); privacy.Strict(b.Records).Real > 0 || privacy.Text(string(raw)) {
			t.Errorf("%s looks real", s.Code)
		}
	}
	raw, err := patients.Bundle(300, 7)
	if err != nil {
		t.Fatal(err)
	}
	b := read(t, string(raw))
	if privacy.Check(b.Records).Found() || privacy.Strict(b.Records).Real > 0 {
		t.Error("invented patients look real")
	}
}

func TestText(t *testing.T) {
	for s, want := range map[string]bool{
		"call 0803 592 7461 please": true, "his NIN is 73920586143": true, "write to zz@clinic.ng.": true,
		"use 08000000101": false, "NIN 00001234567": false, "zz@example.org": false, "born 1988-05-02, checked 2026-12-28": false, "": false,
	} {
		if privacy.Text(s) != want {
			t.Errorf("%q: want %v", s, want)
		}
	}
}
