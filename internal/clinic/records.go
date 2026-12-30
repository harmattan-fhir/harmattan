package clinic

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type m = map[string]any

const (
	core          = "https://fhir-ig.digitalhealth.gov.ng/"
	vaccineCodes  = "https://nphcda.gov.ng/ig/CodeSystem/ng-vaccine-local"
	clinicNumbers = "https://clinic.example.org/numbers"
)

// Form is what someone types about a patient. An empty part is left out of the record.
type Form struct {
	Given     string `json:"given"`
	Family    string `json:"family"`
	BirthDate string `json:"birthDate"`
	Gender    string `json:"gender"`
	State     string `json:"state"`
	LGA       string `json:"lga"`
	NIN       string `json:"nin"`
	Phone     string `json:"phone"`
	Lot       string `json:"lot"`
	Expiry    string `json:"expiry"`

	barcode, loinc string
	team           []Form // the children of an outreach upload
}

// usual is an ordinary patient, for when nobody else is asked for.
func usual() Form {
	return Form{Given: "Adaeze", Family: "Okafor", BirthDate: day(-300), Gender: "female", State: "EN", LGA: "en-aninri", NIN: "00001234567"}
}

func (f Form) usable() bool {
	for _, v := range []string{f.Given, f.Family, f.BirthDate, f.Gender, f.State, f.LGA, f.NIN, f.Phone, f.Lot, f.Expiry} {
		if utf8.RuneCountInString(v) > 80 || strings.ContainsFunc(v, unicode.IsControl) {
			return false
		}
	}
	return true
}

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// put sets a value unless it is empty, as FHIR leaves out what is not known.
func put(r m, key, v string) {
	if v != "" {
		r[key] = v
	}
}

func ref(r m) m                      { return m{"reference": "urn:uuid:" + r["id"].(string)} }
func coding(system, code string) []m { return []m{{"system": system, "code": code}} }
func made(kind string, r m) m        { r["resourceType"], r["id"] = kind, uuid(); return r }

// maker writes the records of one visit, with the mistakes that hold for it.
type maker map[string]bool

func (b maker) patient(f Form) m {
	ids := []m{{"system": clinicNumbers, "value": "C-" + uuid()}}
	if nin := f.NIN; nin != "" {
		if b["id-as-number"] {
			nin = strings.TrimLeft(nin, "0")
		}
		ids = append(ids, m{"system": core + "identifier/nin", "value": nin, "type": m{"coding": coding(core+"CodeSystem/ng-patient-identifier-type-cs", "NIN")}})
	}
	place, born := m{}, f.BirthDate
	put(place, "state", f.State)
	put(place, "district", f.LGA)
	if b["wrong-state"] {
		place["state"] = map[bool]string{true: "EN", false: "KD"}[f.State == "KD"]
	}
	if parts := strings.Split(born, "-"); b["day-first"] {
		slices.Reverse(parts)
		born = strings.Join(parts, "/")
	}
	r := made("Patient", m{"active": true, "identifier": ids, "meta": m{"lastUpdated": time.Now().UTC().Format("2006-01-02T15:04:05Z")}})
	put(r, "birthDate", born)
	put(r, "gender", f.Gender)
	if len(place) > 0 {
		r["address"] = []m{place}
	}
	if name := (m{}); f.Given+f.Family != "" {
		put(name, "family", f.Family)
		if f.Given != "" {
			name["given"] = []string{f.Given}
		}
		r["name"] = []m{name}
	}
	if f.Phone != "" {
		r["telecom"] = []m{{"system": "phone", "value": f.Phone}}
	}
	return r
}

// kinds is the work this clinic does, and what each adds beside the patient.
var kinds = map[string]func(b maker, p m, f Form) []m{
	"registration": func(maker, m, Form) []m { return nil },
	"lookup":       func(maker, m, Form) []m { return nil }, // registers, then asks the exchange who has this national ID
	"twice": func(b maker, _ m, f Form) []m {
		f.Given, f.Family, f.NIN = f.Family, f.Given, ""
		return []m{b.patient(f)}
	},
	"vaccine": maker.vaccine,
	"outreach": func(b maker, _ m, f Form) (all []m) {
		for _, child := range f.team {
			p := b.patient(child)
			stock(&child)
			all = append(append(all, p), b.vaccine(p, child)...)
		}
		return all
	},
	"medicine": maker.medicine,
	"claim":    maker.claim,
	"lab": func(_ maker, p m, f Form) []m {
		code := f.loinc
		if code == "" {
			code = "718-7"
		}
		return []m{made("Observation", m{
			"meta": m{"profile": []string{core + "StructureDefinition/ng-observation-results-laboratory-pathology"}}, "status": "final", "subject": ref(p),
			"performer": []m{{"display": "Invented Laboratory"}}, "effectiveDateTime": day(0),
			"category":      []m{{"coding": []m{{"system": "http://terminology.hl7.org/CodeSystem/observation-category", "code": "laboratory", "display": "Laboratory"}}}},
			"code":          m{"text": "Haemoglobin", "coding": coding("http://loinc.org", code)},
			"valueQuantity": m{"value": 11.2, "unit": "g/dL", "system": "http://unitsofmeasure.org", "code": "g/dL"},
		})}
	},
	"referral": func(_ maker, p m, _ Form) []m {
		return []m{made("ServiceRequest", m{
			"meta": m{"profile": []string{core + "StructureDefinition/ng-service-request"}}, "status": "active", "intent": "order", "priority": "urgent",
			"subject": ref(p), "authoredOn": day(0), "code": m{"text": "Referral to a children's specialist"}, "reasonCode": []m{{"text": "Fever for five days"}},
			"requester": m{"display": "Invented Nurse"}, "performer": []m{{"display": "Invented General Hospital"}},
		})}
	},
}

func (b maker) vaccine(p m, f Form) []m {
	given := day(0)
	if b["two-days-early"] {
		if born, err := time.Parse(time.DateOnly, f.BirthDate); err == nil {
			given = born.AddDate(0, 0, -2).Format(time.DateOnly)
		}
	}
	r := made("Immunization", m{"status": "completed", "patient": ref(p), "occurrenceDateTime": given, "vaccineCode": m{"coding": coding(vaccineCodes, "IMMZ.Z.DE4")}})
	put(r, "lotNumber", f.Lot)
	put(r, "expirationDate", f.Expiry)
	return []m{r}
}

func (b maker) medicine(p m, f Form) []m {
	code := f.barcode
	if code == "" {
		code = "09520000000004"
	}
	med := made("Medication", m{"code": m{"text": "Paracetamol 500 mg tablet"}, "identifier": []m{{"system": "https://www.gs1.org/gtin", "value": code}}})
	batch := m{}
	put(batch, "lotNumber", f.Lot)
	put(batch, "expirationDate", f.Expiry)
	if len(batch) > 0 {
		med["batch"] = batch
	}
	order := made("MedicationRequest", m{"status": "active", "intent": "order", "subject": ref(p), "authoredOn": day(0), "medicationReference": ref(med), "dosageInstruction": []m{{"text": "One tablet, three times a day, for 3 days"}}})
	who, all := p, []m{}
	if b["mixed-patients"] {
		other := usual()
		other.Given, other.Family, other.NIN = "Chidi", "Balogun", "00007654321"
		who = b.patient(other)
		all = append(all, who)
	}
	return append(all, med, order, made("MedicationDispense", m{"status": "completed", "subject": ref(who), "whenHandedOver": day(0), "medicationReference": ref(med), "authorizingPrescription": []m{ref(order)}, "quantity": m{"value": 9, "unit": "tablet"}}))
}

func (b maker) claim(p m, _ Form) []m {
	naira := func(n int) m { return m{"value": n, "currency": "NGN"} }
	cover := made("Coverage", m{"status": "active", "beneficiary": ref(p), "payor": []m{{"display": "Invented HMO"}}, "period": m{"start": day(-100), "end": day(200)}})
	total, items := 0, []m{}
	for i, l := range []struct {
		what     string
		n, price int
	}{{"Consultation", 1, 5000}, {"Malaria test", 1, 2500}, {"Paracetamol 500 mg tablet", 9, 50}} {
		total += l.n * l.price
		items = append(items, m{"sequence": i + 1, "diagnosisSequence": []int{1}, "productOrService": m{"text": l.what}, "servicedDate": day(0), "quantity": m{"value": l.n}, "unitPrice": naira(l.price), "net": naira(l.n * l.price)})
	}
	if b["wrong-sum"] {
		total += 90
	}
	return []m{cover, made("Claim", m{
		"status": "active", "use": "claim", "patient": ref(p), "created": day(0),
		"type":     m{"coding": coding("http://terminology.hl7.org/CodeSystem/claim-type", "professional")},
		"priority": m{"coding": coding("http://terminology.hl7.org/CodeSystem/processpriority", "normal")},
		"provider": m{"display": "Invented Clinic"}, "insurance": []m{{"sequence": 1, "focal": true, "coverage": ref(cover)}},
		"diagnosis": []m{{"sequence": 1, "diagnosisCodeableConcept": m{"text": "Malaria"}}}, "item": items, "total": naira(total),
	})}
}

// visit makes one transaction: the exchange keeps all of it or none of it.
func (b maker) visit(kind string, f Form) m {
	var all []m
	var p m
	if kind != "outreach" {
		p = b.patient(f)
		all = append(all, p)
	}
	entries := []m{}
	for _, r := range append(all, kinds[kind](b, p, f)...) {
		about, _ := r["meta"].(m)
		if about == nil {
			about = m{}
		}
		about["tag"] = coding("https://github.com/harmattan-fhir/harmattan/tags", "invented-by-harmattan")
		r["meta"] = about
		ids, _ := r["identifier"].([]m)
		if r["resourceType"] != "Patient" {
			ids = append(ids, m{"system": clinicNumbers, "value": r["id"]})
			r["identifier"] = ids
		}
		request := m{"method": "POST", "url": r["resourceType"]}
		if own := ids[slices.IndexFunc(ids, func(v m) bool { return v["system"] == clinicNumbers })]; !b["no-guard"] {
			request["ifNoneExist"] = fmt.Sprintf("identifier=%s|%s", own["system"], own["value"])
		}
		entries = append(entries, m{"fullUrl": "urn:uuid:" + r["id"].(string), "resource": r, "request": request})
	}
	return m{"resourceType": "Bundle", "type": "transaction", "entry": entries}
}
