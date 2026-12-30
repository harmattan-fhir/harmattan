// Package patients invents Nigerian patients. Nobody here is real.
package patients

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/privacy"
)

type m = map[string]any

const (
	idSystem  = "https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs"
	vaxSystem = "https://nphcda.gov.ng/ig/CodeSystem/ng-vaccine-local"
)

// Situation is one real-life case that health software must handle.
type Situation struct {
	Code    string   `json:"code"`
	Title   string   `json:"title"`
	Expect  string   `json:"expect"` // accept, flag, reject or not_checked
	Rules   []string `json:"rules"`  // the rules that should speak, across all its records
	Records []m      `json:"records"`
}

// Area says what a situation is about: patients, vaccines, medicines, insurance or codes.
func (s Situation) Area() string {
	area := "patients"
	for _, r := range s.Records {
		switch r["resourceType"] {
		case "Coverage", "Claim":
			return "insurance"
		case "Medication", "MedicationRequest", "MedicationDispense":
			return "medicines"
		case "Condition", "Observation", "DiagnosticReport":
			return "codes"
		case "Immunization":
			area = "vaccines"
		}
	}
	return area
}

// Document is the situation as one valid FHIR document: the record itself, or a bundle of them.
func (s Situation) Document() any {
	if len(s.Records) == 1 {
		return s.Records[0]
	}
	return bundle(s.Records)
}

// Text is the document as people read it: what it is first, and the technical labels last.
func (s Situation) Text() []byte { return Text(s.Document()) }

// Text writes any record that way.
func Text(v any) []byte {
	var b bytes.Buffer
	put(&b, v)
	var out bytes.Buffer
	if err := json.Indent(&out, b.Bytes(), "", "  "); err != nil {
		panic(err) // built-in cases are always plain JSON
	}
	return out.Bytes()
}

func put(b *bytes.Buffer, v any) {
	switch v := v.(type) {
	case m:
		rank := func(k string) int { return map[string]int{"resourceType": -1, "meta": 1}[k] }
		b.WriteByte('{')
		for i, k := range slices.SortedFunc(maps.Keys(v), func(x, y string) int { return cmp.Or(rank(x)-rank(y), cmp.Compare(x, y)) }) {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(b, "%q:", k)
			put(b, v[k])
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, x := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			put(b, x)
		}
		b.WriteByte(']')
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			panic(err) // built-in cases are always plain JSON
		}
		b.Write(raw)
	}
}

func bundle(records []m) m {
	entries := make([]any, len(records))
	for i, x := range records {
		entries[i] = m{"fullUrl": fmt.Sprintf("https://example.org/%s/%s", x["resourceType"], x["id"]), "resource": x}
	}
	return m{"resourceType": "Bundle", "type": "collection", "entry": entries}
}

func meta(profile string) m {
	return m{"lastUpdated": "2026-12-28T09:00:00+01:00", "profile": []any{"https://nphcda.gov.ng/ig/StructureDefinition/" + profile}, "tag": []any{m{"system": "https://github.com/harmattan-fhir/harmattan/tags", "code": privacy.InventedTag}}}
}

func id(kind, value string) m {
	return m{"type": m{"coding": []any{m{"system": idSystem, "code": kind}}}, "system": idSystem, "value": value}
}

func name(family string, given ...string) []any {
	n := m{}
	if family != "" {
		n["family"] = family
	}
	if len(given) > 0 {
		g := make([]any, len(given))
		for i, x := range given {
			g[i] = x
		}
		n["given"] = g
	}
	return []any{n}
}

func patient(key, born string, names []any, ids ...any) m {
	p := m{"resourceType": "Patient", "id": key, "meta": meta("NgImmPatient"), "active": true, "gender": "female", "birthDate": born, "address": []any{m{"district": "en-aninri", "state": "EN"}}}
	if names != nil {
		p["name"] = names
	}
	if len(ids) > 0 {
		p["identifier"] = ids
	}
	return p
}

func dose(key, who, code, day string) m {
	return m{"resourceType": "Immunization", "id": key, "meta": meta("NgImmImmunization"), "status": "completed",
		"vaccineCode": m{"coding": []any{m{"system": vaxSystem, "code": code}}}, "patient": m{"reference": "Patient/" + who},
		"occurrenceDateTime": day, "lotNumber": "INVENTED-1", "expirationDate": "2027-12-31",
		"doseQuantity": m{"value": 0.5, "unit": "mL", "system": "http://unitsofmeasure.org", "code": "mL"}}
}

// invented marks a record as made up, for kinds that no national guide in use describes.
func invented() m { return m{"tag": meta("")["tag"]} }

// national marks a record as made up and names its Nigeria Core profile, for kinds only that guide covers.
func national(profile string) m {
	return with(meta(""), "profile", []any{"https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/" + profile})
}

func to(link string) m { return m{"reference": link} }

func coded(system, code, words string) m {
	return m{"coding": []any{m{"system": system, "code": code}}, "text": words}
}

// barcode is made up: GS1 keeps numbers that start with 952 for examples.
const barcode = "09520000000004"

func medicine(key string) m {
	return m{"resourceType": "Medication", "id": key, "meta": invented(), "code": m{"text": "Paracetamol 500 mg tablet"},
		"identifier": []any{m{"system": "https://www.gs1.org/gtin", "value": barcode}},
		"batch":      m{"lotNumber": "INVENTED-7", "expirationDate": "2028-06-30"}}
}

func prescription(key, who, what, day string) m {
	return m{"resourceType": "MedicationRequest", "id": key, "meta": invented(), "status": "active", "intent": "order",
		"medicationReference": to("Medication/" + what), "subject": to("Patient/" + who), "authoredOn": day,
		"dosageInstruction": []any{m{"text": "One tablet, three times a day, for 3 days"}}}
}

func handover(key, who, what, order, day string) m {
	return m{"resourceType": "MedicationDispense", "id": key, "meta": invented(), "status": "completed",
		"medicationReference": to("Medication/" + what), "subject": to("Patient/" + who), "whenHandedOver": day,
		"authorizingPrescription": []any{to("MedicationRequest/" + order)}, "quantity": m{"value": 9, "unit": "tablet"}}
}

func cover(key, who string) m {
	return m{"resourceType": "Coverage", "id": key, "meta": invented(), "status": "active", "beneficiary": to("Patient/" + who),
		"payor": []any{m{"display": "Invented HMO"}}, "period": m{"start": "2026-01-01", "end": "2026-12-31"}}
}

func naira(n float64) m { return m{"value": n, "currency": "NGN"} }

func claim(key, who, by, day string) m {
	const lists = "http://terminology.hl7.org/CodeSystem/"
	line := func(n int, words string, many, each float64) m {
		return m{"sequence": n, "diagnosisSequence": []any{1}, "productOrService": m{"text": words}, "servicedDate": day,
			"quantity": m{"value": many}, "unitPrice": naira(each), "net": naira(many * each)}
	}
	return m{"resourceType": "Claim", "id": key, "meta": invented(), "status": "active", "use": "claim",
		"type": coded(lists+"claim-type", "professional", "Clinic visit"), "patient": to("Patient/" + who), "created": "2026-12-27",
		"provider": m{"display": "Invented Clinic"}, "priority": coded(lists+"processpriority", "normal", "Normal"),
		"diagnosis": []any{m{"sequence": 1, "diagnosisCodeableConcept": m{"text": "Malaria"}}},
		"insurance": []any{m{"sequence": 1, "focal": true, "coverage": to("Coverage/" + by)}},
		"item":      []any{line(1, "Consultation", 1, 5000), line(2, "Malaria test", 1, 2500), line(3, "Paracetamol 500 mg tablet", 9, 50)}, "total": naira(7950)}
}

func diagnosis(code m) m {
	return m{"resourceType": "Condition", "id": "a", "meta": national("ng-condition"), "code": code, "subject": to("Patient/p"),
		"clinicalStatus": m{"coding": []any{m{"system": "http://terminology.hl7.org/CodeSystem/condition-clinical", "code": "active"}}}}
}

func result(code m) m {
	return m{"resourceType": "Observation", "id": "a", "meta": national("ng-observation-results-laboratory-pathology"), "status": "final",
		"category": []any{m{"coding": []any{m{"system": "http://terminology.hl7.org/CodeSystem/observation-category", "code": "laboratory", "display": "Laboratory"}}}},
		"code":     code, "subject": to("Patient/p"), "effectiveDateTime": "2026-12-20", "performer": []any{to("Practitioner/q")},
		"valueQuantity": m{"value": 11.2, "unit": "g/dL", "system": "http://unitsofmeasure.org", "code": "g/dL"}}
}

// line gives one line of a claim, to change it.
func line(c m, n int) m { return c["item"].([]any)[n].(m) }

func ward(name string) m {
	return m{"url": "https://nphcda.gov.ng/ig/StructureDefinition/nigeria-administrative-ward", "valueCodeableConcept": m{"text": name}}
}

func with(r m, key string, value any) m {
	if value == nil {
		delete(r, key)
	} else {
		r[key] = value
	}
	return r
}

// Made-up numbers: 0000 at the start, and 0800, which is a toll-free range and not a person's phone.
const nin, phone = "00001234567", "08000000101"

// AsOf is the day the situations are set on, so they never go stale.
var AsOf = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

// Situations returns fresh copies of every built-in case.
func Situations() []Situation {
	child := func(key string) m { return patient(key, "2026-02-01", name("Okafor", "Adaeze"), id("NIN", nin)) }
	adult := func(key, number string) m {
		return patient(key, "1988-05-02", name("Bello", "Musa"), id("MRN", number))
	}
	order := func(day string) m { return prescription("c", "a", "b", day) }
	given := func(day string) m { return handover("d", "a", "b", "c", day) }
	bill := func(change func(m)) []m {
		c := claim("c", "a", "b", "2026-12-20")
		if change != nil {
			change(c)
		}
		return []m{adult("a", "H-100"), cover("b", "a"), c}
	}
	return []Situation{
		{"ordinary", "An ordinary child with an ordinary dose", "accept", nil, []m{child("a"), dose("b", "a", "IMMZ.Z.DE4", "2026-03-15")}},
		{"unnamed-baby", "A baby who has no name yet", "flag", []string{"NG-NAME-001"}, []m{patient("a", "2026-12-24", name("Okafor"), id("MOBILE", phone))}},
		{"one-name", "An adult who uses one name", "flag", []string{"NG-NAME-002"}, []m{patient("a", "1988-05-02", name("", "Ladidi"), id("NIN", nin))}},
		{"no-name", "An unknown patient", "flag", []string{"NG-NAME-003"}, []m{patient("a", "1988-05-02", nil, id("MRN", "H-100"))}},
		{"same-person", "One woman registered twice, with her names swapped and spelt differently", "flag", []string{"NG-NAME-004"}, []m{
			patient("a", "1988-05-02", name("Bello", "Aishatu", "Mohammed"), id("MRN", "H-100")), patient("b", "1988-05-02", name("Muhammad", "Aisatu", "Bello"), id("MRN", "H-207"))}},
		{"no-id", "A patient with no ID at all", "flag", []string{"NG-ID-002"}, []m{patient("a", "1988-05-02", name("Bello", "Musa"))}},
		{"twins", "Twins who share their mother's phone", "flag", []string{"NG-PHONE-002"}, []m{
			patient("a", "2026-10-01", name("Adeyemi", "Taiwo"), id("MOBILE", phone)), patient("b", "2026-10-01", name("Adeyemi", "Kehinde"), id("MOBILE", phone))}},
		{"short-phone", "A phone number with a digit missing", "flag", []string{"NG-PHONE-001"}, []m{patient("a", "1988-05-02", name("Bello", "Musa"), id("MOBILE", "0800000010"))}},
		{"birth-year-only", "Someone who knows only their birth year", "flag", []string{"NG-DATE-003"}, []m{patient("a", "1951", name("Bello", "Musa"), id("NIN", nin))}},
		{"too-old", "A birth year typed as 1888", "flag", []string{"NG-DATE-002"}, []m{patient("a", "1888-05-02", name("Bello", "Musa"), id("NIN", nin))}},
		{"short-nin", "A national ID with 10 digits", "reject", []string{"NG-ID-001"}, []m{patient("a", "1988-05-02", name("Bello", "Musa"), id("NIN", "0000123456"))}},
		{"letter-nin", "A national ID with a letter in it", "reject", []string{"NG-ID-001"}, []m{patient("a", "1988-05-02", name("Bello", "Musa"), id("NIN", "0000123456O"))}},
		{"wrong-state", "An Enugu area placed in Kaduna", "reject", []string{"NG-PLACE-002"}, []m{with(child("a"), "address", []any{m{"district": "en-aninri", "state": "KD"}})}},
		{"made-up-state", "A state that does not exist", "reject", []string{"NG-PLACE-001"}, []m{with(child("a"), "address", []any{m{"state": "XX"}})}},
		{"made-up-area", "A local government area that does not exist", "reject", []string{"NG-PLACE-003"}, []m{with(child("a"), "address", []any{m{"district": "en-nowhere", "state": "EN"}})}},
		{"wrong-ward", "A ward from Abuja placed in Lagos", "flag", []string{"NG-PLACE-004"}, []m{with(child("a"), "address", []any{m{"extension": []any{ward("Gurdi")}, "district": "la-surulere", "state": "LA"}})}},
		{"born-in-future", "A child born in 2031", "reject", []string{"NG-DATE-001"}, []m{patient("a", "2031-02-01", name("Okafor", "Adaeze"), id("NIN", nin))}},
		{"unreadable-date", "A date written day first", "reject", []string{"NG-DATE-004"}, []m{patient("a", "01/02/2026", name("Okafor", "Adaeze"), id("NIN", nin))}},
		{"paper-card", "An old paper card with no lot number or expiry", "flag", []string{"NG-VAX-005"}, []m{child("a"), with(with(dose("b", "a", "IMMZ.Z.DE1", "2026-02-02"), "lotNumber", nil), "expirationDate", nil)}},
		{"expired-vaccine", "A vaccine given after it expired", "reject", []string{"NG-VAX-002"}, []m{child("a"), with(dose("b", "a", "IMMZ.Z.DE1", "2026-02-02"), "expirationDate", "2026-01-31")}},
		{"dose-in-future", "A dose dated 2031", "reject", []string{"NG-VAX-003"}, []m{child("a"), with(dose("b", "a", "IMMZ.Z.DE1", "2031-02-02"), "expirationDate", "2032-12-31")}},
		{"dose-before-birth", "A dose given before the child was born", "reject", []string{"NG-VAX-004"}, []m{child("a"), dose("b", "a", "IMMZ.Z.DE1", "2026-01-02")}},
		{"made-up-vaccine", "A vaccine that does not exist", "reject", []string{"NG-VAX-001"}, []m{child("a"), dose("b", "a", "IMMZ.Z.DE99", "2026-02-02")}},
		{"missing-first-dose", "A third dose with no first or second", "flag", []string{"NG-VAX-006"}, []m{child("a"), dose("b", "a", "IMMZ.Z.DE14", "2026-05-15")}},
		{"two-clinics", "One dose written down by two clinics", "flag", []string{"NG-VAX-007"}, []m{child("a"), dose("b", "a", "IMMZ.Z.DE4", "2026-03-15"), dose("c", "a", "IMMZ.Z.DE4", "2026-03-16")}},
		{"medicine-given", "A medicine prescribed and handed over the same day", "accept", nil, []m{adult("a", "H-100"), medicine("b"), order("2026-12-20"), given("2026-12-20")}},
		{"wrong-barcode", "A medicine barcode number with one digit wrong", "reject", []string{"NG-MED-001"}, []m{with(medicine("b"), "identifier", []any{m{"system": "https://www.gs1.org/gtin", "value": "09520000000014"}})}},
		{"expired-medicine", "A medicine handed over after it expired", "reject", []string{"NG-MED-002"}, []m{adult("a", "H-100"), with(medicine("b"), "batch", m{"lotNumber": "INVENTED-7", "expirationDate": "2026-11-30"}), order("2026-12-20"), given("2026-12-20")}},
		{"medicine-in-future", "A medicine marked as handed over in 2031", "reject", []string{"NG-MED-003"}, []m{adult("a", "H-100"), with(medicine("b"), "batch", m{"lotNumber": "INVENTED-7", "expirationDate": "2032-06-30"}), order("2026-12-20"), given("2031-12-20")}},
		{"spoken-order", "A medicine handed over in the night, with the prescription written next day", "flag", []string{"NG-MED-004"}, []m{adult("a", "H-100"), medicine("b"), order("2026-12-21"), given("2026-12-20")}},
		{"no-batch", "A medicine with no batch number or expiry date", "flag", []string{"NG-MED-005"}, []m{adult("a", "H-100"), with(medicine("b"), "batch", nil), order("2026-12-20"), given("2026-12-20")}},
		{"wrong-patient", "One patient's medicine recorded against another", "reject", []string{"NG-MED-006"}, []m{adult("a", "H-100"),
			patient("e", "1990-09-14", name("Eze", "Ngozi"), id("MRN", "H-101")), medicine("b"), order("2026-12-20"), handover("d", "e", "b", "c", "2026-12-20")}},
		{"no-directions", "A prescription that does not say how to take the medicine", "flag", []string{"NG-MED-007"}, []m{adult("a", "H-100"), medicine("b"), with(order("2026-12-20"), "dosageInstruction", nil)}},
		{"ordinary-claim", "An ordinary clinic visit claimed from an HMO", "accept", nil, bill(nil)},
		{"someone-elses-cover", "A claim made on another person's insurance", "reject", []string{"NG-INS-001"}, []m{adult("a", "H-100"),
			patient("e", "1990-09-14", name("Eze", "Ngozi"), id("MRN", "H-101")), cover("b", "e"), claim("c", "a", "b", "2026-12-20")}},
		{"cover-ended", "Treatment after the insurance ended", "flag", []string{"NG-INS-002"}, []m{adult("a", "H-100"), with(cover("b", "a"), "period", m{"start": "2025-12-01", "end": "2026-11-30"}), claim("c", "a", "b", "2026-12-20")}},
		{"wrong-line", "Nine tablets at 50 naira, claimed as 540", "flag", []string{"NG-INS-003"}, bill(func(c m) { line(c, 2)["net"] = naira(540); c["total"] = naira(8040) })},
		{"wrong-total", "A claim total with two digits swapped", "flag", []string{"NG-INS-004"}, bill(func(c m) { c["total"] = naira(9750) })},
		{"claim-in-dollars", "A claim written in dollars", "flag", []string{"NG-INS-005"}, bill(func(c m) {
			for n := range 3 {
				for _, part := range []string{"unitPrice", "net"} {
					line(c, n)[part].(m)["currency"] = "USD"
				}
			}
			c["total"].(m)["currency"] = "USD"
		})},
		{"lost-diagnosis", "A claim line that points to a diagnosis nobody added", "flag", []string{"NG-INS-006"}, bill(func(c m) { line(c, 1)["diagnosisSequence"] = []any{2} })},
		{"no-diagnosis", "A claim that does not say what was wrong", "flag", []string{"NG-INS-007"}, bill(func(c m) {
			delete(c, "diagnosis")
			for n := range 3 {
				delete(line(c, n), "diagnosisSequence")
			}
		})},
		{"claim-in-future", "A claim for treatment planned for 2031", "reject", []string{"NG-INS-008"}, []m{adult("a", "H-100"), with(cover("b", "a"), "period", m{"start": "2026-01-01"}), claim("c", "a", "b", "2031-12-20")}},
		{"diagnosis-in-words", "A diagnosis written only in words", "flag", []string{"NG-DIAG-001"}, []m{diagnosis(m{"text": "Malaria"})}},
		{"lab-test-in-words", "A blood test named only in words", "flag", []string{"NG-LAB-001"}, []m{result(m{"text": "Haemoglobin"})}},
		{"mistyped-lab-code", "A blood test whose LOINC number has two digits swapped", "flag", []string{"NG-LAB-002"}, []m{result(coded("http://loinc.org", "781-7", "Haemoglobin"))}},
		{"no-rules-yet", "A record Harmattan has no Nigerian rules for", "not_checked", []string{"NG-KIND-001"}, []m{
			{"resourceType": "Basic", "id": "a", "meta": m{"tag": meta("")["tag"]}, "code": m{"text": "Invented"}}}},
	}
}

var (
	families = []string{"Okafor", "Adeyemi", "Bello", "Eze", "Balogun", "Danjuma", "Etim", "Osagie", "Tiv", "Abubakar", "Nwosu", "Lawal"}
	givens   = []string{"Adaeze", "Tunde", "Aisha", "Emeka", "Halima", "Ngozi", "Ibrahim", "Folake", "Uduak", "Efe", "Zainab", "Kelechi"}
	places   = [][2]string{{"en-aninri", "EN"}, {"kd-zaria", "KD"}, {"la-ikeja", "LA"}, {"ab-aba-north", "AB"}, {"fc-bwari", "FC"}}
)

// Bundle invents n ordinary children, each with a first dose. The same seed gives the same bundle.
func Bundle(n int, seed uint64) ([]byte, error) {
	r := rand.New(rand.NewPCG(seed, 0x68617221))
	records := make([]m, 0, n*2)
	for i := range n {
		born := AsOf.AddDate(0, 0, -70-r.IntN(300))
		key := fmt.Sprintf("child-%d-%d", seed, i+1)
		p := patient(key, born.Format("2006-01-02"), name(families[r.IntN(len(families))], givens[r.IntN(len(givens))]),
			id("NIN", fmt.Sprintf("0000%07d", r.IntN(10_000_000))))
		at := places[r.IntN(len(places))]
		p["address"] = []any{m{"district": at[0], "state": at[1]}}
		p["gender"] = []string{"female", "male"}[r.IntN(2)]
		d := dose("dose-"+key, key, "IMMZ.Z.DE4", born.AddDate(0, 0, 42+r.IntN(20)).Format("2006-01-02"))
		records = append(records, p, d)
	}
	return json.MarshalIndent(bundle(records), "", "  ")
}

// Child invents one ordinary child who is known by a clinic's own number.
func Child(r *rand.Rand, number string) map[string]any {
	born := AsOf.AddDate(0, 0, -200-r.IntN(150))
	at := places[r.IntN(len(places))]
	p := patient("", born.Format(time.DateOnly), name(families[r.IntN(len(families))], givens[r.IntN(len(givens))]), id("MRN", number))
	delete(p, "id")
	p["address"] = []any{m{"district": at[0], "state": at[1]}}
	p["gender"] = []string{"female", "male"}[r.IntN(2)]
	return p
}

// Dose invents a dose for the child at an address such as Patient/12, with the clinic's own number for it.
func Dose(child, day, number string) map[string]any {
	d := dose("", "", "IMMZ.Z.DE4", day)
	delete(d, "id")
	d["patient"], d["identifier"] = m{"reference": child}, []any{id("MRN", number)}
	return d
}

// Facilities invents a small facility list: an Organization and a Location for each place.
// The numbers copy the draft guide's own placeholder form, because no official form was found.
func Facilities() []map[string]any {
	const ig, codes = "https://nphcda.gov.ng/ig/StructureDefinition/", "https://nphcda.gov.ng/ig/CodeSystem/"
	var out []map[string]any
	for i, x := range []struct{ name, kind, town, area, state string }{
		{"Practice Health Centre Aninri", "phc-center-l2", "Ndeaboh", "en-aninri", "EN"},
		{"Practice Health Centre Zaria", "phc-center-l2", "Zaria", "kd-zaria", "KD"},
		{"Practice Health Post Ikeja", "phc-center-l1", "Ikeja", "la-ikeja", "LA"},
		{"Practice Health Centre Aba North", "phc-center-l3", "Aba", "ab-aba-north", "AB"},
		{"Practice Outreach Bwari", "outreach", "Bwari", "fc-bwari", "FC"},
		{"Practice Hospital Enugu", "hospital", "Ndeaboh", "en-aninri", "EN"},
	} {
		key := fmt.Sprintf("practice-%d", i+1)
		number := []any{m{"system": codes + "nigeria-facility-registry", "value": fmt.Sprintf("HCF-0000%d", i+1)}}
		sort := []any{m{"coding": []any{m{"system": codes + "nigeria-facility-type", "code": x.kind}}}}
		where := func() m {
			return m{"line": []any{"1 Invented Road"}, "city": x.town, "district": x.area, "state": x.state, "country": "NG"}
		}
		call := []any{m{"system": "phone", "value": fmt.Sprintf("0800000090%d", i+1)}}
		out = append(out,
			m{"resourceType": "Organization", "id": key, "meta": meta("ng-imm-organization"), "active": true, "identifier": number, "type": sort, "name": x.name, "telecom": call, "address": []any{where()}},
			m{"resourceType": "Location", "id": key, "meta": meta("nigeria-location"), "status": "active", "identifier": number, "type": sort, "name": x.name, "telecom": call, "address": where(), "managingOrganization": m{"reference": "Organization/" + key}})
	}
	return out
}

// Phone invents a phone number, as an ID a family may share.
func Phone(r *rand.Rand) map[string]any {
	return id("MOBILE", fmt.Sprintf("0800%07d", r.IntN(10_000_000)))
}

// Basic is true for situations about patients and vaccines, the kinds that server and sender tests cover.
func Basic(s Situation) bool { return s.Area() == "patients" || s.Area() == "vaccines" }

// ToSend returns the situations a person can type into software that sends records.
// Every one has its own names and numbers, because most software refuses the same patient twice.
func ToSend() []Situation {
	skip := map[string]bool{
		"two-clinics":     true, // needs two systems
		"no-rules-yet":    true,
		"wrong-ward":      true, // the guide makes the ward optional, so much software has no place to type it
		"unreadable-date": true, // a date picker decides this, not the person
	}
	var out []Situation
	for _, s := range Situations() {
		if skip[s.Code] || !Basic(s) {
			continue
		}
		i := len(out) + 1
		for j, r := range s.Records {
			if r["resourceType"] != "Patient" || s.Code == "same-person" {
				continue
			}
			names, _ := r["name"].([]any)
			for _, x := range names {
				n := x.(m)
				if n["family"] != nil {
					n["family"] = families[i%len(families)]
				}
				if n["given"] != nil && s.Code != "twins" {
					n["given"] = []any{givens[(i*5+i/len(givens)+j)%len(givens)]}
				}
			}
			ids, _ := r["identifier"].([]any)
			for _, x := range ids {
				n := x.(m)
				n["value"] = renumber(n["value"].(string), i)
			}
		}
		out = append(out, s)
	}
	return out
}

// renumber keeps a number's length, its made-up start and any letter at its end.
func renumber(v string, i int) string {
	end := ""
	if c := v[len(v)-1]; c < '0' || c > '9' {
		v, end = v[:len(v)-1], string(c)
	}
	n := min(4, len(v)-2)
	return v[:len(v)-n] + fmt.Sprintf("%0*d", n, i) + end
}
