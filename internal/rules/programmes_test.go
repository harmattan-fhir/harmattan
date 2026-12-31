package rules_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/patients"
)

type m = map[string]any

// change copies a built-in situation and lets the test alter its records.
func change(t *testing.T, code string, by func(records []m)) []any {
	t.Helper()
	for _, s := range patients.Situations() {
		if s.Code != code {
			continue
		}
		by(s.Records)
		var out []any
		for _, r := range s.Records {
			out = append(out, r)
		}
		return out
	}
	t.Fatal("no situation called " + code)
	return nil
}

func TestBarcodes(t *testing.T) {
	p := load(t)
	for number, fine := range map[string]bool{
		"6291041500213":   true, // GS1's own worked example
		"5012345670003":   true, // GS1 UK's worked example
		"09520000000004":  true,
		"9520000000004":   true, // the same product, without the leading zero
		"96385074":        true,
		"6291041500214":   false,
		"6291041500231":   false, // last two digits swapped
		"629104150021":    false, // last digit lost
		"62910415002130":  false,
		"":                false,
		"6291041500 213":  false,
		"٦٢٩١٠٤١٥٠٠٢١٣":   false,
		"062910415002130": false,
	} {
		in := m{"resourceType": "Medication", "identifier": []any{m{"system": "https://www.gs1.org/gtin", "value": number}}}
		if got := len(codes(p.Check(read(t, in), patients.AsOf))) == 0; got != fine {
			t.Errorf("%q: fine is %v, want %v", number, got, fine)
		}
	}
	other := m{"resourceType": "Medication", "identifier": []any{m{"system": "https://example.org/shelf", "value": "12"}}}
	if got := codes(p.Check(read(t, other), patients.AsOf)); got != nil {
		t.Error("a number that is not a GTIN was judged as one:", got)
	}
}

func TestMedicinesAndInsurance(t *testing.T) {
	p := load(t)
	item := func(c m, n int) m { return c["item"].([]any)[n].(m) }
	batch := func(r []m) m { return r[1]["batch"].(m) }
	for _, c := range []struct {
		name, from string
		by         func(r []m)
		want       []string
	}{
		{"good until the last day of the month", "medicine-given", func(r []m) { batch(r)["expirationDate"] = "2026-12" }, nil},
		{"handed over on the expiry day", "medicine-given", func(r []m) { batch(r)["expirationDate"] = "2026-12-20" }, nil},
		{"handed over the day after", "medicine-given", func(r []m) { batch(r)["expirationDate"] = "2026-12-19" }, []string{"NG-MED-002"}},
		{"hand-over shows month only, after the expiry", "medicine-given", func(r []m) {
			r[3]["whenHandedOver"], batch(r)["expirationDate"] = "2026-12", "2026-11-30"
		}, []string{"NG-MED-002"}},
		{"hand-over shows month only, in the expiry month", "medicine-given", func(r []m) {
			r[3]["whenHandedOver"], batch(r)["expirationDate"] = "2026-12", "2026-12-10"
		}, nil},
		{"expiry that cannot be read", "medicine-given", func(r []m) { batch(r)["expirationDate"] = "12/2028" }, []string{"NG-DATE-004"}},
		{"written up an hour later the same day", "medicine-given", func(r []m) {
			r[2]["authoredOn"], r[3]["whenHandedOver"] = "2026-12-20T10:00:00+01:00", "2026-12-20T09:00:00+01:00"
		}, nil},
		{"not handed over yet", "medicine-in-future", func(r []m) { r[3]["status"] = "preparation" }, nil},
		{"entered in error", "wrong-patient", func(r []m) { r[4]["status"] = "entered-in-error" }, nil},
		{"the prescription is not here", "wrong-patient", func(r []m) { r[3]["id"] = "elsewhere" }, nil},
		{"two prescriptions share one ID", "wrong-patient", func(r []m) {
			r[1]["resourceType"], r[1]["id"] = "MedicationRequest", "c"
			r[1]["dosageInstruction"] = []any{m{"text": "x"}}
		}, nil},
		{"the pack is not here", "no-batch", func(r []m) { r[1]["id"] = "elsewhere" }, nil},
		{"only the medicine's name", "medicine-given", func(r []m) {
			delete(r[3], "medicationReference")
			r[3]["medicationCodeableConcept"] = m{"text": "x"}
		}, []string{"NG-MED-005"}},
		{"the pack held inside, expired", "medicine-given", func(r []m) {
			r[3]["contained"] = []any{m{"resourceType": "Medication", "id": "p", "batch": m{"lotNumber": "x", "expirationDate": "2026-01-31"}}}
			r[3]["medicationReference"] = m{"reference": "#p"}
		}, []string{"NG-MED-002"}},

		{"a discount", "ordinary-claim", func(r []m) {
			item(r[2], 2)["factor"], item(r[2], 2)["net"] = 0.9, m{"value": 405, "currency": "NGN"}
			r[2]["total"] = m{"value": 7905, "currency": "NGN"}
		}, nil},
		{"one kobo of rounding", "ordinary-claim", func(r []m) { item(r[2], 2)["net"] = m{"value": 450.01, "currency": "NGN"} }, nil},
		{"two kobo out", "ordinary-claim", func(r []m) { item(r[2], 2)["net"] = m{"value": 450.02, "currency": "NGN"} }, []string{"NG-INS-003"}},
		{"no quantity means one", "ordinary-claim", func(r []m) { delete(item(r[2], 0), "quantity") }, nil},
		{"a line with no amount, so no total to add", "ordinary-claim", func(r []m) { delete(item(r[2], 0), "net") }, nil},
		{"a line that groups others", "wrong-line", func(r []m) { item(r[2], 2)["detail"] = []any{m{"sequence": 1}} }, nil},
		{"a number made to fill the memory", "ordinary-claim", func(r []m) { r[2]["total"] = m{"value": json.Number("1e999999999"), "currency": "NGN"} }, nil},
		{"approval asked before treatment", "claim-in-future", func(r []m) { r[2]["use"] = "preauthorization" }, nil},
		{"cancelled", "no-diagnosis", func(r []m) { r[2]["status"] = "cancelled" }, nil},
		{"treated on the last day of cover", "ordinary-claim", func(r []m) { r[1]["period"] = m{"end": "2026-12-20"} }, nil},
		{"cover with no dates", "cover-ended", func(r []m) { delete(r[1], "period") }, nil},
		{"left hospital after the cover ended", "ordinary-claim", func(r []m) {
			r[1]["period"] = m{"end": "2026-12-21"}
			delete(item(r[2], 0), "servicedDate")
			item(r[2], 0)["servicedPeriod"] = m{"start": "2026-12-20", "end": "2026-12-24"}
		}, []string{"NG-INS-002"}},
		{"only the billing period is known", "cover-ended", func(r []m) {
			for n := range 3 {
				delete(item(r[3-1], n), "servicedDate")
			}
			r[2]["billablePeriod"] = m{"start": "2026-12-01", "end": "2026-12-20"}
		}, []string{"NG-INS-002"}},
		{"another cover that is not used for payment", "someone-elses-cover", func(r []m) { r[3]["insurance"].([]any)[0].(m)["focal"] = false }, nil},
		{"the cover is not here", "someone-elses-cover", func(r []m) { r[2]["id"] = "elsewhere" }, nil},
		// The government's sample claim links its line to diagnosis 1 but holds no diagnosis.
		{"shaped like the government's sample", "ordinary-claim", func(r []m) { delete(r[2], "diagnosis") }, []string{"NG-INS-007"}},
	} {
		if got := codes(p.Check(read(t, change(t, c.from, c.by)...), patients.AsOf)); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// Findings about the new kinds must not repeat what a record says either.
func TestProgrammesNeverRepeatTheRecord(t *testing.T) {
	p := load(t)
	for _, s := range patients.Situations() {
		if patients.Basic(s) {
			continue
		}
		var in []any
		for _, r := range s.Records {
			in = append(in, r)
		}
		raw, _ := json.Marshal(p.Check(read(t, in...), patients.AsOf))
		for _, secret := range []string{"INVENTED-7", "09520000000014", "H-100", "Malaria", "7950", "9750", "Bello", "USD"} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("%s: the result repeats %q", s.Code, secret)
			}
		}
	}
}
