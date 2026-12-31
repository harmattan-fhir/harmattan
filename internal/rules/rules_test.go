package rules_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/packs"
)

func load(t testing.TB) *rules.Pack {
	t.Helper()
	p, err := rules.Load(packs.NGReference, packs.NGWards, packs.NGRules, packs.Immunisation, packs.Medicines, packs.Insurance, packs.Codes)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t testing.TB, v ...any) []rules.Record {
	t.Helper()
	b := intake.Batch{Invented: true}
	for _, x := range v {
		raw, err := json.Marshal(x)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Add("test.json", raw); err != nil {
			t.Fatal(err)
		}
	}
	return b.Records
}

func codes(res []rules.Result) []string {
	var out []string
	for _, r := range res {
		for _, f := range r.Findings {
			if !slices.Contains(out, f.Code) {
				out = append(out, f.Code)
			}
		}
	}
	slices.Sort(out)
	return out
}

func TestSituations(t *testing.T) {
	p, spoke := load(t), map[string]bool{}
	for _, s := range patients.Situations() {
		t.Run(s.Code, func(t *testing.T) {
			var in []any
			for _, r := range s.Records {
				in = append(in, r)
			}
			res := p.Check(read(t, in...), patients.AsOf)
			if s.Area() == "codes" { // the guide these records name is their Nigerian rule; the engine knows that
				for i := range res {
					res[i].Drop("NG-KIND-001")
				}
			}
			if got := codes(res); !slices.Equal(got, s.Rules) {
				t.Fatalf("rules that spoke: %v, want %v", got, s.Rules)
			}
			worst := rules.Accept
			for _, r := range res {
				if r.Answer == rules.Reject || worst == rules.Accept {
					worst = r.Answer
				}
			}
			if string(worst) != s.Expect {
				t.Fatalf("answer %s, want %s", worst, s.Expect)
			}
		})
		for _, c := range s.Rules {
			spoke[c] = true
		}
	}
	for _, r := range p.Rules {
		if !spoke[r.Code] {
			t.Errorf("no situation shows rule %s at work", r.Code)
		}
	}
}

func TestEdges(t *testing.T) {
	p := load(t)
	dose := func(day, exp string) map[string]any {
		return map[string]any{"resourceType": "Immunization", "status": "completed", "vaccineCode": map[string]any{"coding": []any{map[string]any{"code": "IMMZ.Z.DE1"}}}, "occurrenceDateTime": day, "expirationDate": exp, "lotNumber": "x"}
	}
	person := func(key, value string) map[string]any {
		return map[string]any{"resourceType": "Patient", "birthDate": "1990-01-01", "name": []any{map[string]any{"family": "A", "given": []any{"B"}}}, "identifier": []any{map[string]any{"type": map[string]any{"coding": []any{map[string]any{"code": key}}}, "value": value}}}
	}
	born := func(d string) map[string]any { x := person("MRN", "1"); x["birthDate"] = d; return x }
	at := func(state, lga string) map[string]any {
		x := person("MRN", "1")
		x["address"] = []any{map[string]any{"state": state, "district": lga}}
		return x
	}
	for _, c := range []struct {
		name string
		in   map[string]any
		want []string
	}{
		{"given on the last good day", dose("2026-03-31T23:30:00+01:00", "2026-03-31"), nil},
		{"given the day after expiry", dose("2026-04-01T00:10:00+01:00", "2026-03-31"), []string{"NG-VAX-002"}},
		{"expiry shows month only, given that month", dose("2026-03-31", "2026-03"), nil},
		{"expiry shows month only, given next month", dose("2026-04-01", "2026-03"), []string{"NG-VAX-002"}},
		{"dose shows month only, after the expiry", dose("2026-04", "2026-03-31"), []string{"NG-VAX-002"}},
		{"dose shows year only, after the expiry", dose("2026", "2025-12"), []string{"NG-VAX-002"}},
		{"dose shows month only, in the expiry month", dose("2026-03", "2026-03-10"), nil},
		{"dose shows year only, in the expiry year", dose("2026", "2026-03-10"), nil},
		{"late evening in UTC is already tomorrow in Lagos", dose("2026-03-31T23:30:00Z", "2026-03-31"), []string{"NG-VAX-002"}},
		{"given a minute ago", dose("2026-12-28T12:59:00+01:00", "2027-01-01"), nil},
		{"given in a minute", dose("2026-12-28T13:01:00+01:00", "2027-01-01"), []string{"NG-VAX-003"}},
		{"30 February", dose("2026-02-30", "2027-01-01"), []string{"NG-DATE-004"}},
		{"born today", born("2026-12-28"), nil},
		{"born tomorrow", born("2026-12-29"), []string{"NG-DATE-001"}},
		{"turns 120 today", born("1906-12-28"), nil},
		{"over 120 by a day", born("1906-12-27"), []string{"NG-DATE-002"}},
		{"NIN with other digits", person("NIN", "١٢٣٤٥٦٧٨٩٠١"), []string{"NG-ID-001"}},
		{"phone with spaces and +234", person("MOBILE", "+234 803 000 0000"), nil},
		{"phone with 0 after +234", person("MOBILE", "+2340803000000"), []string{"NG-PHONE-001"}},
		{"state in small letters", at("en", "EN-ANINRI"), nil},
		{"Sanga, despite the guide's code", at("KD", "ka-sanga"), nil},
	} {
		if got := codes(p.Check(read(t, c.in), patients.AsOf)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestUncheckedIsNeverAPass(t *testing.T) {
	p := load(t)
	for _, in := range []map[string]any{{"resourceType": "Observation"}, {}, {"resourceType": 7}} {
		if a := p.Check(read(t, in), patients.AsOf)[0].Answer; a != rules.NotChecked {
			t.Errorf("%v came back as %s", in, a)
		}
	}
}

func TestPatientsInsideOtherRecords(t *testing.T) {
	in := map[string]any{"resourceType": "Immunization", "status": "completed", "vaccineCode": map[string]any{"coding": []any{map[string]any{"code": "IMMZ.Z.DE1"}}},
		"occurrenceDateTime": "2026-01-01", "expirationDate": "2027-01-01", "lotNumber": "x", "patient": map[string]any{"reference": "#p"},
		"contained": []any{map[string]any{"resourceType": "Patient", "id": "p", "birthDate": "2026-06-01", "identifier": []any{map[string]any{"value": "1"}}, "name": []any{map[string]any{"family": "A", "given": []any{"B"}}}}}}
	if got := codes(load(t).Check(read(t, in), patients.AsOf)); !slices.Equal(got, []string{"NG-VAX-004"}) {
		t.Fatal(got)
	}
}

func TestResultsNeverRepeatTheRecord(t *testing.T) {
	const secret = "ZZSECRETZZ"
	p := load(t)
	in := map[string]any{"resourceType": "Patient", "id": secret, "birthDate": secret, "name": []any{map[string]any{"family": secret}},
		"identifier": []any{map[string]any{"type": map[string]any{"coding": []any{map[string]any{"code": "NIN"}}}, "value": secret}},
		"telecom":    []any{map[string]any{"system": "phone", "value": secret}}, "address": []any{map[string]any{"state": secret, "district": secret}}}
	vax := map[string]any{"resourceType": "Immunization", "status": "completed", "lotNumber": "", "occurrenceDateTime": secret, "expirationDate": secret, "patient": map[string]any{"reference": "Patient/" + secret}, "vaccineCode": map[string]any{"coding": []any{map[string]any{"code": secret}}}}
	out, _ := json.Marshal(p.Check(read(t, in, vax), patients.AsOf))
	if strings.Contains(string(out), secret) {
		t.Fatalf("a result repeated the record: %s", out)
	}
}

func TestSameInputSameAnswer(t *testing.T) {
	p := load(t)
	raw, err := patients.Bundle(200, 7)
	if err != nil {
		t.Fatal(err)
	}
	var b intake.Batch
	if err := b.Add("b.json", raw); err != nil {
		t.Fatal(err)
	}
	first, _ := json.Marshal(p.Check(b.Records, patients.AsOf))
	for range 5 {
		if again, _ := json.Marshal(p.Check(b.Records, patients.AsOf)); string(again) != string(first) {
			t.Fatal("the same records gave different answers")
		}
	}
	for _, r := range p.Check(b.Records, patients.AsOf) {
		if r.Answer != rules.Accept {
			t.Fatalf("an ordinary child came back as %s: %+v", r.Answer, r.Findings)
		}
	}
	if same, _ := patients.Bundle(200, 7); string(same) != string(raw) {
		t.Fatal("the same seed gave different patients")
	}
}

func FuzzCheck(f *testing.F) {
	p := load(f)
	for _, s := range patients.Situations() {
		for _, r := range s.Records {
			raw, _ := json.Marshal(r)
			f.Add(raw)
		}
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		var b intake.Batch
		if b.Add("f", raw) == nil {
			p.Check(b.Records, patients.AsOf)
		}
	})
}

func BenchmarkCheck(b *testing.B) {
	p := load(b)
	raw, _ := patients.Bundle(5000, 1)
	var in intake.Batch
	if err := in.Add("b.json", raw); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		p.Check(in.Records, time.Unix(1798460000, 0))
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(len(in.Records)), "ns/record")
}
