package files

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/patients"
)

// asXML writes a FHIR JSON record as FHIR XML, without help from the code under test.
func asXML(b *strings.Builder, r map[string]any) {
	fmt.Fprintf(b, "<%s xmlns=%q>", r["resourceType"], fhirSpace)
	fieldsXML(b, r, false)
	fmt.Fprintf(b, "</%s>", r["resourceType"])
}

func fieldsXML(b *strings.Builder, o map[string]any, inside bool) {
	names := map[string]bool{}
	for k := range o {
		names[strings.TrimPrefix(k, "_")] = true
	}
	for name := range names {
		if name == "resourceType" || inside && (name == "id" || name == "url" && isExtension(o)) {
			continue // the element's name, or an attribute already written
		}
		all, more := list(o[name]), list(o["_"+name])
		for i := range max(len(all), len(more)) {
			var v any
			var extra map[string]any
			if i < len(all) {
				v = all[i]
			}
			if i < len(more) {
				extra, _ = more[i].(map[string]any)
			}
			switch x := v.(type) {
			case map[string]any:
				if x["resourceType"] != nil {
					fmt.Fprintf(b, "<%s>", name)
					asXML(b, x)
				} else {
					start(b, name, x, nil)
					fieldsXML(b, x, true)
				}
				fmt.Fprintf(b, "</%s>\n", name)
			default:
				if name == "div" {
					b.WriteString(v.(string))
					continue
				}
				start(b, name, extra, v)
				fieldsXML(b, extra, true)
				fmt.Fprintf(b, "</%s>\n", name)
			}
		}
	}
}

func isExtension(o map[string]any) bool {
	if o["extension"] != nil {
		return true
	}
	for k := range o {
		if strings.HasPrefix(k, "value") || strings.HasPrefix(k, "_value") {
			return true
		}
	}
	return false
}

func start(b *strings.Builder, name string, o map[string]any, v any) {
	fmt.Fprintf(b, "<%s", name)
	if id, ok := o["id"].(string); ok {
		fmt.Fprintf(b, ` id="%s"`, html.EscapeString(id))
	}
	if u, ok := o["url"].(string); ok && isExtension(o) {
		fmt.Fprintf(b, ` url="%s"`, html.EscapeString(u))
	}
	if v != nil {
		fmt.Fprintf(b, ` value="%s"`, html.EscapeString(fmt.Sprint(v)))
	}
	b.WriteString(">")
}

func list(v any) []any {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		return v
	}
	return []any{v}
}

func parse(t *testing.T, raw []byte) (v map[string]any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestXMLSaysTheSameAsJSON(t *testing.T) {
	all := map[string][]byte{"parts": []byte(`{"resourceType":"Patient","id":"a","active":false,"birthDate":"2026-02-01","_birthDate":{"id":"b","extension":[{"url":"http://a.example","valueDateTime":"2026-02-01T10:00:00Z"}]},
		"contained":[{"resourceType":"Organization","id":"o","name":"A & B <x> \"y\""}],"name":[{"given":["Ada","Obi",null],"_given":[null,null,{"extension":[{"url":"http://a.example","valueCode":"unknown"}]}]}],
		"text":{"status":"generated","div":"<div xmlns=\"http://www.w3.org/1999/xhtml\">Hi <b>you</b> &amp; me<br/></div>"},"multipleBirthInteger":2}`)}
	for _, s := range patients.Situations() {
		all[s.Code] = s.Text()
	}
	cases, err := filepath.Glob("../../docs/research/reality-check/cases/*.json")
	if err != nil || len(cases) < 15 {
		t.Fatal(err, len(cases))
	}
	for _, c := range cases {
		if raw, err := os.ReadFile(c); err != nil {
			t.Fatal(err)
		} else if filepath.Base(c) != "cases.json" {
			all[c] = raw
		}
	}
	for name, raw := range all {
		want := parse(t, raw)
		var b strings.Builder
		asXML(&b, want)
		f, err := Read("", []byte(b.String()))
		if err != nil {
			t.Error(name, err)
			continue
		}
		if got := parse(t, f.Docs[0].Raw); !reflect.DeepEqual(got, want) {
			t.Errorf("%s changed:\n%s\n%s", name, f.Docs[0].Raw, raw)
		}
	}
}

func TestMistakesInXMLReachTheCheck(t *testing.T) {
	for in, want := range map[string]string{
		`<gender value="a"/><gender value="b"/>`: `"gender": [`,
		`<colour value="red"/>`:                  `"colour": "red"`,
		`<active value="yes"/>`:                  `"active": "yes"`,
		`<name use="x"/>`:                        `"use": "x"`,
		`<birthDate/>`:                           `"birthDate": ""`,
	} {
		f, err := Read("", []byte(`<Patient xmlns="http://hl7.org/fhir">`+in+`</Patient>`))
		if err != nil || !strings.Contains(string(f.Docs[0].Raw), want) {
			t.Error(in, err, f)
		}
	}
}

func TestLinesInXML(t *testing.T) {
	f, err := Read("", []byte("<Patient xmlns=\"http://hl7.org/fhir\">\n<name>\n<family value=\"x\"/>\n</name>\n<name><given value=\"a\"/>\n<given value=\"b\"/></name>\n</Patient>"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	f.Docs[0].Lines(func(p string, n int) { got[p] = n })
	if want := map[string]int{"": 1, "name[0]": 2, "name[0].family": 3, "name[1]": 5, "name[1].given[0]": 5, "name[1].given[1]": 6}; !reflect.DeepEqual(got, want) {
		t.Error(got)
	}
}

func TestFilesThatAreRefusedSayWhy(t *testing.T) {
	const secret = "Zikora"
	deep := strings.Repeat("<a>", 70) + strings.Repeat("</a>", 70)
	fhir := func(s string) string { return `<Patient xmlns="http://hl7.org/fhir">` + s + `</Patient>` }
	for in, want := range map[string]string{
		"%PDF-1.7 " + secret:                         "a PDF",
		"\x89PNG\r\n" + secret:                       "a picture",
		"\xd0\xcf\x11\xe0" + secret:                  "an older or locked Excel",
		"PK\x03\x04" + secret:                        "not a whole Excel",
		"\x1f\x8b" + secret:                          "compressed",
		"MSH|^~\\&|" + secret:                        "HL7 version 2",
		"@prefix fhir: " + secret:                    "Turtle",
		"\xff\xfeN\x00":                              "UTF-8",
		"name,surname\nZikora\xe9,b":                 "UTF-8",
		"what,ever\n" + secret + ",b":                "no headings",
		"Surname,Sex\n":                              "no rows",
		`<ClinicalDocument xmlns="urn:hl7-org:v3"/>`: "CDA",
		`<project>` + secret + `</project>`:          "not a FHIR record",
		fhir(secret):                                 "text where a value should be",
		fhir(`<name>`) + secret:                      "not valid XML",
		fhir(deep):                                   "nested too deeply",
		fhir(`<x xmlns="urn:Zikora"/>`):              "another standard",
		fhir(`<contained/>`):                         "has none",
		fhir(``) + fhir(``):                          "",
		`<!DOCTYPE p [<!ENTITY e "Zikora">]>` + fhir(`<id value="&e;"/>`): "document type",
		`<?xml version="1.0" encoding="latin1"?>` + fhir(``):              "not valid XML",
	} {
		_, err := Read("", []byte(in))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), secret) {
			t.Errorf("%.40q: %v", in, err)
		}
	}
	for _, in := range []string{"", "  ", `{"a":1}`, "[1]", "hello"} { // left to the JSON reader
		if f, err := Read("", []byte(in)); err != nil || !f.JSON {
			t.Error(in, err)
		}
	}
}

func TestRegister(t *testing.T) {
	raw, err := os.ReadFile("testdata/register.csv")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read("register.csv", raw)
	if err != nil || len(f.Docs) != 3 {
		t.Fatal(err, len(f.Docs))
	}
	for _, want := range []string{"4 rows", "column M.", "day first"} {
		if !strings.Contains(f.Note, want) {
			t.Error(want, "is not in", f.Note)
		}
	}
	first := string(f.Docs[0].Raw)
	for _, want := range []string{`"birthDate": "2026-02-01"`, `"gender": "female"`, `"state": "EN"`, `"district": "en-aninri"`, "IMMZ.Z.DE4", "IMMZ.Z.DE11", `"lotNumber": "INV-2"`} {
		if !strings.Contains(first, want) {
			t.Error(want, "is not in", first)
		}
	}
	if strings.Count(first, `"Patient"`) != 1 {
		t.Error("two doses made two people")
	}
	third := string(f.Docs[2].Raw) // what cannot be read stays as it was, for the check to find
	for _, want := range []string{`"31/02/2026"`, `"gender": "x"`, "la-surulere", "IMMZ.Z.DE1"} {
		if !strings.Contains(third, want) {
			t.Error(want, "is not in", third)
		}
	}
	var lines []int
	f.Docs[0].Lines(func(_ string, n int) { lines = append(lines, n) })
	if !slices.Equal(lines, []int{3, 3, 3, 4}) {
		t.Error(lines)
	}
}

func TestRegisterReadsWhatPeopleWrite(t *testing.T) {
	one := func(head, row string) string {
		t.Helper()
		f, err := Read("", []byte(head+"\n"+row+"\n"))
		if err != nil {
			t.Fatal(head, err)
		}
		return string(f.Docs[0].Raw) + f.Note
	}
	for _, x := range [][4]string{
		{"Name of child;Sex;BCG;OPV 0 date;Penta 1", "Ada Obi;boy;2 Feb 2026;-;no", "IMMZ.Z.DE1\"", "IMMZ.Z.DE3"},
		{"Surname,LGA,Ward", "Obi,Obi,Adudu", `"text": "Obi, Adudu"`, "district"}, // two states have an Obi
		{"Surname,State,LGA", "Obi,FCT,Nowhere", `"district": "Nowhere"`, "column"},
		{"Surname\tSex", "Obi\tF", `"gender": "female"`, "column"},
		{"Surname,Sex,Batch", "Obi,F,INV-1", "column C.", "lotNumber"}, // nothing says which dose
		{"Surname,Sex,Surname", "Obi,F,Eze", "column C.", "Eze"},
		{"Surname,Sex", "Obi,F,extra", "column C onwards.", "extra"},
		{"Surname,Vaccine,Dose", "Obi,OPV,2", "IMMZ.Z.DE9", "column"},
		{"Surname,Vaccine", "Obi,OPV", `"text": "OPV"`, "IMMZ"},
		{"Surname,DOB", "Obi,02/13/2026", "02/13/2026", "day first"},
	} {
		if got := one(x[0], x[1]); !strings.Contains(got, x[2]) || strings.Contains(got, x[3]) {
			t.Errorf("%q gave %s", x[:2], got)
		}
	}
}

func TestPeopleAreNotJoinedByGuessing(t *testing.T) {
	for in, want := range map[string]int{
		"Surname,DOB,Vaccine\nObi,2026-02-01,BCG\nObi,2026-02-01,OPV 0\n":                          2, // twins with no names yet
		"Card No,Surname\nC-1,Obi\nC-1,Obi\n":                                                      2, // registered twice
		"Surname,First name,DOB,Vaccine\nObi,Ada,2026-02-01,BCG\nObi,Ada,2026-02-01,OPV 0\n":       1,
		"Surname,First name,DOB,Sex,Vaccine\nObi,Ada,2026-02-01,F,BCG\nObi,Ada,2026-02-01,M,BCG\n": 2,
	} {
		if f, err := Read("", []byte(in)); err != nil || len(f.Docs) != want {
			t.Error(in, err, len(f.Docs))
		}
	}
}

func TestExcel(t *testing.T) {
	raw, err := os.ReadFile("testdata/register.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Read("register.xlsx", raw)
	if err != nil || len(f.Docs) != 2 || f.Docs[0].Label != "row 3" || !strings.Contains(f.Note, "Only the first sheet") {
		t.Fatal(err, f)
	}
	for _, want := range []string{`"birthDate": "2026-02-01"`, `"value": "8000000101"`, `"value": "12345678901"`, `"district": "en-aninri"`} {
		if !strings.Contains(string(f.Docs[0].Raw), want) {
			t.Error(want, "is not in", string(f.Docs[0].Raw))
		}
	}
	if _, err := Read("", raw[:len(raw)/2]); err == nil {
		t.Error("half a file was read")
	}
}

func packed(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range parts {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestHostileExcel(t *testing.T) {
	book := map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="r"><sheets><sheet name="a" sheetId="1" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/s.xml"/></Relationships>`,
	}
	sheet := func(s string) []byte { book["xl/worksheets/s.xml"] = s; return packed(t, book) }
	for name, x := range map[string]struct {
		raw  []byte
		want string
	}{
		"a bomb":         {sheet("<a>" + strings.Repeat(" ", maxUnpacked+10) + "</a>"), "200 MB"},
		"a far column":   {sheet(`<worksheet><row r="1"><c r="XFD1" t="str"><v>x</v></c></row></worksheet>`), "500 columns"},
		"a missing word": {sheet(`<worksheet><row r="1"><c r="A1" t="s"><v>99</v></c></row></worksheet>`), "nothing in it"},
		"another zip":    {packed(t, map[string]string{"a.txt": "x"}), "not an Excel one"},
	} {
		if _, err := Read("", x.raw); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Error(name, err)
		}
	}
	book["xl/_rels/workbook.xml.rels"] = `<Relationships><Relationship Id="r1" Target="../../etc/passwd"/></Relationships>`
	if _, err := Read("", packed(t, book)); !errors.Is(err, ErrOther) {
		t.Error(err)
	}
}

func FuzzRead(f *testing.F) {
	for _, n := range []string{"testdata/register.csv", "testdata/register.xlsx"} {
		raw, err := os.ReadFile(n)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(raw)
	}
	f.Add([]byte(`<Patient xmlns="http://hl7.org/fhir"><name id="a"><given value="b"><extension url="c"/></given></name></Patient>`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		got, err := Read("", raw)
		if err != nil {
			return
		}
		for _, d := range got.Docs {
			if !json.Valid(d.Raw) {
				t.Fatal("made JSON that is not valid")
			}
			d.Lines(func(string, int) {})
		}
	})
}
