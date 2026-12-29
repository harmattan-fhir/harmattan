package rules_test

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

type obj = map[string]any

func person(id, born, sex, names string, more ...obj) obj {
	family, given, _ := strings.Cut(names, " ")
	var g []any
	for _, x := range strings.Fields(given) {
		g = append(g, x)
	}
	p := obj{"resourceType": "Patient", "id": id, "birthDate": born, "gender": sex, "name": []any{obj{"family": family, "given": g}}, "identifier": []any{obj{"value": id}}}
	for _, m := range more {
		for k, v := range m {
			p[k] = v
		}
	}
	return p
}

func nin(v string) obj {
	return obj{"identifier": []any{obj{"type": obj{"coding": []any{obj{"code": "NIN"}}}, "value": v}}}
}

func TestSamePerson(t *testing.T) {
	p := load(t)
	const day = "1988-05-02"
	line := obj{"telecom": []any{obj{"system": "phone", "value": "08000000101"}}}
	for _, c := range []struct {
		name string
		a, b obj
		want bool
	}{
		{"names swapped", person("a", day, "female", "Bello Aishatu"), person("b", day, "female", "Aishatu Bello"), true},
		{"middle name left out", person("a", day, "male", "Okafor Chinedu Paul"), person("b", day, "male", "Okafor Chinedu"), true},
		{"initial for a middle name", person("a", day, "male", "Okafor Chinedu P."), person("b", day, "male", "Okafor Chinedu"), true},
		{"Mohammed and Muhammad", person("a", day, "male", "Musa Mohammed"), person("b", day, "male", "Musa Muhammad"), true},
		{"accents, dots and a hyphen", person("a", day, "male", "Adébáyọ̀ Olúwa-ṣeun"), person("b", day, "male", "Adebayo Oluwaseun"), true},
		{"Hausa hooked letters", person("a", day, "male", "Ɗanjuma Ƙabiru"), person("b", day, "male", "Danjuma Kabiru"), true},
		{"sex left out on one", person("a", day, "", "Bello Aishatu"), person("b", day, "female", "Bello Aishatu"), true},
		{"one has no national ID", person("a", day, "male", "Musa Ibrahim", nin("00001234567")), person("b", day, "male", "Musa Ibrahim"), true},
		{"name as one line of text", person("a", day, "male", "x", obj{"name": []any{obj{"text": "Ibrahim Musa"}}}), person("b", day, "male", "Musa Ibrahim"), true},
		{"guessed birthday, same phone", person("a", "1960-01-01", "male", "Musa Ibrahim", line), person("b", "1960-01-01", "male", "Musa Ibrahim", line), true},

		{"guessed birthday, nothing else shared", person("a", "1960-01-01", "male", "Musa Ibrahim"), person("b", "1960-01-01", "male", "Musa Ibrahim"), false},
		{"different national IDs", person("a", day, "male", "Musa Ibrahim", nin("00001234567")), person("b", day, "male", "Musa Ibrahim", nin("00001234568")), false},
		{"another birth date", person("a", day, "male", "Musa Ibrahim"), person("b", "1988-05-03", "male", "Musa Ibrahim"), false},
		{"birth year only", person("a", "1988", "male", "Musa Ibrahim"), person("b", "1988", "male", "Musa Ibrahim"), false},
		{"the same record read twice", person("a", day, "male", "Musa Ibrahim"), person("a", day, "male", "Musa Ibrahim"), false},
		{"twins Taiwo and Kehinde", person("a", day, "male", "Adeyemi Taiwo"), person("b", day, "male", "Adeyemi Kehinde"), false},
		{"twins Hassan and Hussaini", person("a", day, "male", "Bello Hassan"), person("b", day, "male", "Bello Hussaini"), false},
		{"twins Hassana and Hussaina", person("a", day, "female", "Bello Hassana"), person("b", day, "female", "Bello Hussaina"), false},
		{"twins Hasana and Husaina, spelt short", person("a", day, "female", "Bello Hasana"), person("b", day, "female", "Bello Husaina"), false},
		{"twins Oluwaseun and Oluwaseyi", person("a", day, "male", "Ojo Oluwaseun"), person("b", day, "male", "Ojo Oluwaseyi"), false},
		{"twins Damilola and Damilare", person("a", day, "male", "Ojo Oluwadamilola"), person("b", day, "male", "Ojo Oluwadamilare"), false},
		{"boy and girl twins", person("a", day, "male", "Eze Chiemeka"), person("b", day, "female", "Eze Chiamaka"), false},
		{"unnamed twins", person("a", day, "male", "Eze Baby"), person("b", day, "male", "Eze Baby"), false},
		{"twins by birth order", person("a", day, "female", "Ojo Adeola", obj{"multipleBirthInteger": 1}), person("b", day, "female", "Ojo Adeolu", obj{"multipleBirthInteger": 2}), false},
		{"short names one letter apart", person("a", day, "female", "Okafor Ada"), person("b", day, "female", "Okafor Ade"), false},
		{"only one name", person("a", day, "female", "Ladidi"), person("b", day, "female", "Ladidi"), false},
	} {
		res := p.Check(read(t, c.a, c.b), patients.AsOf)
		for i, r := range res {
			got := slices.ContainsFunc(r.Findings, func(f rules.Finding) bool { return f.Code == "NG-NAME-004" })
			if got != c.want {
				t.Errorf("%s: record %d flagged %v, want %v", c.name, i+1, got, c.want)
			}
		}
	}
}

//go:embed testdata/inec-wards.csv
var inec string

// Real wards from the electoral commission, a separate list. None of them is wrong, so each flag is a false alarm.
func TestRealWards(t *testing.T) {
	p := load(t)
	at := func(area, ward string) obj {
		return person("a", "1988-05-02", "female", "Bello Aishatu", obj{"address": []any{obj{"district": area,
			"extension": []any{obj{"url": "https://nphcda.gov.ng/ig/StructureDefinition/nigeria-administrative-ward", "valueCodeableConcept": obj{"text": ward}}}}}})
	}
	lines, err := csv.NewReader(strings.NewReader(inec)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	lines = lines[1:]
	areas := map[string][]string{} // by state
	var right, wrong []any
	for _, l := range lines {
		if a := l[0]; !slices.Contains(areas[a[:2]], a) {
			areas[a[:2]] = append(areas[a[:2]], a)
		}
	}
	for i, l := range lines {
		area, ward := l[0], l[1]
		same := areas[area[:2]]
		right = append(right, at(area, ward))
		if len(same) < 2 {
			continue // Sanga: the guide gives it another state's letters
		}
		wrong = append(wrong, at(same[(slices.Index(same, area)+1+i%(len(same)-1))%len(same)], ward))
	}
	count := func(in []any) (n int) {
		for _, r := range p.Check(read(t, in...), patients.AsOf) {
			if slices.ContainsFunc(r.Findings, func(f rules.Finding) bool { return f.Code == "NG-PLACE-004" }) {
				n++
			}
		}
		return n
	}
	alarms, caught := count(right), count(wrong)
	t.Logf("%d real wards: %d false alarms; %d of %d caught when moved to another area of the state", len(right), alarms, caught, len(wrong))
	if alarms > 3 || caught*100 < 80*len(wrong) {
		t.Fatal("the ward check became less reliable")
	}
}

func TestWardEdges(t *testing.T) {
	p := load(t)
	ext := func(name string) []any {
		return []any{obj{"url": "https://nphcda.gov.ng/ig/StructureDefinition/nigeria-administrative-ward", "valueCodeableConcept": obj{"coding": []any{obj{"display": name}}}}}
	}
	for _, c := range []struct {
		name string
		more obj
		want []string
	}{
		{"right ward", obj{"address": []any{obj{"district": "fc-abaji", "state": "FC", "extension": ext("GURDI WARD")}}}, nil},
		{"wrong ward, named the Nigeria Core way", obj{"address": []any{obj{"district": "la-surulere", "state": "LA", "extension": []any{
			obj{"url": "https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/ng-administrative-ward", "valueCodeableConcept": obj{"text": "Gurdi"}}}}}}, []string{"NG-PLACE-004"}},
		{"unknown ward says nothing", obj{"address": []any{obj{"district": "fc-abaji", "state": "FC", "extension": ext("Zzyzx")}}}, nil},
		{"no area to compare with", obj{"address": []any{obj{"state": "LA", "extension": ext("Gurdi")}}}, nil},
		{"wrong ward for the next of kin", obj{"contact": []any{obj{"address": obj{"district": "la-surulere", "state": "LA", "extension": ext("Gurdi")}}}}, []string{"NG-PLACE-004"}},
		{"a wrong state is said once", obj{"address": []any{obj{"district": "la-surulere", "state": "FC", "extension": ext("Gurdi")}}}, []string{"NG-PLACE-002"}},
		{"a very long ward name", obj{"address": []any{obj{"district": "la-surulere", "extension": ext(strings.Repeat("Gurdi", 9000))}}}, nil},
	} {
		if got := codes(p.Check(read(t, person("a", "1988-05-02", "female", "Bello Aishatu", c.more)), patients.AsOf)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// A file built to make every person look a little like every other must not tie up the computer.
func TestManyLikeNames(t *testing.T) {
	p, in := load(t), []rules.Record{}
	for i := range 100_000 {
		d := person(fmt.Sprint(i), "1988-05-02", "male", "Mohammed Ibrahim Suleiman Abdullahi Usman Danjuma", nin(fmt.Sprintf("%011d", i)))
		in = append(in, rules.Record{Name: fmt.Sprint(i), Data: d})
	}
	start := time.Now()
	p.Check(in, patients.AsOf)
	took := time.Since(start)
	t.Log(took)
	if took > time.Minute {
		t.Fatalf("took %s", took)
	}
}
