package rules

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var implemented = []string{
	"NG-ID-001", "NG-ID-002", "NG-PHONE-001", "NG-PHONE-002",
	"NG-NAME-001", "NG-NAME-002", "NG-NAME-003", "NG-NAME-004",
	"NG-DATE-001", "NG-DATE-002", "NG-DATE-003", "NG-DATE-004",
	"NG-PLACE-001", "NG-PLACE-002", "NG-PLACE-003", "NG-PLACE-004",
	"NG-VAX-001", "NG-VAX-002", "NG-VAX-003", "NG-VAX-004", "NG-VAX-005", "NG-VAX-006", "NG-VAX-007", "NG-KIND-001",
	"NG-MED-001", "NG-MED-002", "NG-MED-003", "NG-MED-004", "NG-MED-005", "NG-MED-006", "NG-MED-007",
	"NG-INS-001", "NG-INS-002", "NG-INS-003", "NG-INS-004", "NG-INS-005", "NG-INS-006", "NG-INS-007", "NG-INS-008",
	"NG-DIAG-001", "NG-LAB-001", "NG-LAB-002",
}

// Record is one health record. Name says where it came from; URL is its address inside a bundle.
// Parent is set when the record sits inside another one, which then points to it as "#id".
type Record struct {
	Name   string
	URL    string
	Parent string
	Doc    int // which document it came in
	Data   map[string]any
}

// Finding is one rule that spoke about one record. Detail never repeats what the record says.
type Finding struct {
	Rule
	Where  string `json:"where"`
	Detail string `json:"detail,omitempty"`
	At     string `json:"-"` // the exact part inside the record, such as identifier[1].value
	Hidden string `json:"-"` // its place in the document when Where leaves out a made-up name; for finding the line, never for showing
}

// Result is the answer for one record.
type Result struct {
	Record   string    `json:"record"`
	Kind     string    `json:"kind"`
	Answer   Answer    `json:"answer"`
	Findings []Finding `json:"findings"`
	Guide    string    `json:"guide,omitempty"`  // the national profile it names, when we hold it
	Unseen   []string  `json:"unseen,omitempty"` // rules that could not look, because what they need was not there
	Doc      int       `json:"-"`                // the document that held it, in the order they were read
	Known    int       `json:"-"`                // problems left out because they were known before
	Base     string    `json:"-"`                // its place in that document, such as entry[2].resource
}

// Add puts one finding on the record. A reject outweighs "not checked", which outweighs a flag.
func (r *Result) Add(rule Rule, where, detail string) {
	r.Findings = append(r.Findings, Finding{Rule: rule, Where: where, Detail: detail})
	if weight[rule.Answer] > weight[r.Answer] {
		r.Answer = rule.Answer
	}
}

// Drop takes one rule's findings off the record and answers again from what is left.
func (r *Result) Drop(code string) {
	r.Findings = slices.DeleteFunc(r.Findings, func(f Finding) bool { return f.Code == code })
	r.Answer = Accept
	for _, f := range r.Findings {
		if weight[f.Answer] > weight[r.Answer] {
			r.Answer = f.Answer
		}
	}
}

var weight = map[Answer]int{Accept: 0, Flag: 1, NotChecked: 2, Reject: 3}

const babyAge = 60 * 24 * time.Hour // how long a baby may reasonably be unnamed; needs a clinician

var (
	ninForm   = regexp.MustCompile(`^[0-9]{11}$`)
	phoneForm = regexp.MustCompile(`^(0|\+?234)[789][01][0-9]{8}$`)
	kindForm  = regexp.MustCompile(`^[A-Z][A-Za-z]{1,40}$`)
	yearOnly  = regexp.MustCompile(`^[0-9]{4}$`)
	yearMonth = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)
	// Nigeria keeps one time all year, one hour ahead of UTC.
	lagos = time.FixedZone("WAT", 3600)
)

type run struct {
	pack   *Pack
	now    time.Time
	res    []Result
	phones map[string][]phoneAt
	people []person
	kids   map[string][]int               // every patient by the links that may lead to them
	doses  map[string]map[string][]doseAt // patient, series
	recs   []Record
	links  map[string]int // every record by its address, or -1 when two share one
}

type doseAt struct{ record, dose int }

type phoneAt struct {
	record int
	at     string
}

// Check answers for every record. now is passed in so the same input always gives the same answer.
func (p *Pack) Check(records []Record, now time.Time) []Result {
	r := &run{pack: p, now: now.In(lagos), phones: map[string][]phoneAt{}, kids: map[string][]int{}, doses: map[string]map[string][]doseAt{}}
	r.recs, r.links = records, addresses(records)
	r.res = make([]Result, len(records))
	for i, rec := range records {
		kind := text(rec.Data, "resourceType")
		if !kindForm.MatchString(kind) {
			kind = "" // never repeat odd text from a record
		}
		r.res[i] = Result{Record: rec.Name, Kind: kind, Answer: Accept, Findings: []Finding{}}
		if kind == "Patient" {
			id := text(rec.Data, "id")
			switch {
			case id == "":
			case rec.Parent != "":
				r.kids[rec.Parent+"#"+id] = append(r.kids[rec.Parent+"#"+id], i)
			default:
				r.kids["Patient/"+id] = append(r.kids["Patient/"+id], i)
			}
			if rec.URL != "" {
				r.kids[rec.URL] = append(r.kids[rec.URL], i)
			}
		}
	}
	for i, rec := range records {
		switch r.res[i].Kind {
		case "Patient":
			r.patient(i, rec.Data)
		case "Immunization":
			r.immunisation(i, rec.Data, records)
		case "Medication":
			r.medicine(i, rec.Data)
		case "MedicationRequest":
			r.prescription(i, rec.Data)
		case "MedicationDispense":
			r.handover(i, rec.Data)
		case "Coverage":
			// Cover is judged with the claims made on it.
		case "Claim":
			r.claim(i, rec.Data)
		case "Condition", "Observation", "DiagnosticReport":
			// Only their codes are read, so by itself this never counts as a full check.
			switch r.res[i].Kind {
			case "Condition":
				r.diagnosis(i, rec.Data)
			case "Observation":
				r.observed(i, rec.Data)
			default:
				r.report(i, rec.Data)
			}
			r.add(i, "NG-KIND-001", "", "")
		default:
			r.add(i, "NG-KIND-001", "", "")
		}
	}
	r.together()
	r.repeats(records)
	r.extra(records)
	return r.res
}

// extra runs the rules that programmes and states wrote as data.
func (r *run) extra(records []Record) {
	if len(r.pack.Extra) == 0 {
		return
	}
	for i, rec := range records {
		var raw []byte
		for _, x := range r.pack.Extra {
			if x.Kind != r.res[i].Kind {
				continue
			}
			if raw == nil {
				raw, _ = json.Marshal(rec.Data)
			}
			ok, err := x.Fine(raw, r.now)
			if err != nil {
				rule := r.pack.Get(x.Code)
				rule.Answer = NotChecked
				r.res[i].Add(rule, x.Part, "This rule could not be checked on this record.")
			} else if !ok {
				r.add(i, x.Code, x.Part, "")
			}
		}
	}
}

func (r *run) add(i int, code, where, detail string) {
	r.res[i].Add(r.pack.Get(code), where, detail)
}

// addAt is add for a finding about one item among several.
func (r *run) addAt(i int, code, where, at, detail string) {
	r.add(i, code, where, detail)
	fs := r.res[i].Findings
	fs[len(fs)-1].At = at
}

func (r *run) patient(i int, d map[string]any) {
	ids := 0
	seen := map[string]bool{}
	for n, id := range objects(d, "identifier") {
		at := fmt.Sprintf("identifier[%d].value", n)
		value := strings.TrimSpace(text(id, "value"))
		if value == "" {
			continue
		}
		ids++
		for _, c := range codes(id, "type") {
			switch c {
			case "NIN":
				if !ninForm.MatchString(value) {
					r.addAt(i, "NG-ID-001", "identifier", at, "")
				}
			case "MOBILE":
				r.phone(i, value, "identifier", at, seen)
			}
		}
	}
	if ids == 0 {
		r.add(i, "NG-ID-002", "identifier", "")
	}
	for n, t := range objects(d, "telecom") {
		if s := text(t, "system"); s == "phone" || s == "sms" {
			r.phone(i, text(t, "value"), "telecom", fmt.Sprintf("telecom[%d].value", n), seen)
		}
	}
	born, exact, state := r.date(text(d, "birthDate"))
	switch {
	case text(d, "birthDate") == "":
	case !state:
		r.add(i, "NG-DATE-004", "birthDate", "")
	default:
		if born.After(r.now) {
			r.add(i, "NG-DATE-001", "birthDate", "")
		} else if bornDay := time.Date(born.Year(), born.Month(), born.Day(), 0, 0, 0, 0, time.UTC); bornDay.AddDate(120, 0, 0).Before(time.Date(r.now.Year(), r.now.Month(), r.now.Day(), 0, 0, 0, 0, time.UTC)) {
			r.add(i, "NG-DATE-002", "birthDate", "")
		}
		if !exact {
			r.add(i, "NG-DATE-003", "birthDate", "")
		}
	}
	r.name(i, d, born, exact && state)
	if exact && state {
		r.remember(i, d, born)
	}
	for n, a := range objects(d, "address") {
		r.place(i, fmt.Sprintf("address[%d]", n), text(a, "state"), text(a, "district"))
		r.ward(i, fmt.Sprintf("address[%d]", n), a)
	}
	for n, c := range objects(d, "contact") {
		if a, ok := c["address"].(map[string]any); ok {
			r.ward(i, fmt.Sprintf("contact[%d].address", n), a)
		}
	}
}

func (r *run) name(i int, d map[string]any, born time.Time, known bool) {
	family, given := false, 0
	for _, n := range objects(d, "name") {
		words := strings.Fields(text(n, "family"))
		family = family || len(words) > 0
		gs, _ := n["given"].([]any)
		for _, g := range gs {
			if s, ok := g.(string); ok && strings.TrimSpace(s) != "" {
				given++
			}
		}
		if !family && given == 0 && len(strings.Fields(text(n, "text"))) > 0 {
			given = len(strings.Fields(text(n, "text")))
		}
	}
	age := r.now.Sub(born)
	switch {
	case !family && given == 0:
		r.add(i, "NG-NAME-003", "name", "")
	case given == 0 && known && age >= 0 && age <= babyAge:
		r.add(i, "NG-NAME-001", "name", "")
	case given == 0, !family && given == 1:
		r.add(i, "NG-NAME-002", "name", "")
	}
}

func (r *run) phone(i int, value, where, at string, seen map[string]bool) {
	p := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(value)
	if p == "" {
		return
	}
	if !phoneForm.MatchString(p) {
		r.addAt(i, "NG-PHONE-001", where, at, "")
		return
	}
	p = p[len(p)-10:]
	if !seen[p] {
		seen[p] = true
		r.phones[p] = append(r.phones[p], phoneAt{i, at})
	}
}

func (r *run) place(i int, at, state, lga string) {
	if state == "" && lga == "" {
		return
	}
	stateName, okState := r.pack.states[strings.ToUpper(state)]
	if state != "" && !okState {
		r.addAt(i, "NG-PLACE-001", "address.state", at+".state", "")
	}
	if lga == "" {
		return
	}
	a, okLGA := r.pack.lgas[strings.ToLower(lga)]
	if !okLGA {
		r.addAt(i, "NG-PLACE-003", "address.district", at+".district", "")
		return
	}
	if okState && a.State != strings.ToUpper(state) {
		// Both names come from the national list, not from the record's own text.
		r.addAt(i, "NG-PLACE-002", "address", at+".district", a.Name+" is in "+r.pack.states[a.State]+", not "+stateName+".")
	}
}

func (r *run) immunisation(i int, d map[string]any, records []Record) {
	// A refused or mistaken entry is still a real entry, but not a dose: it has no lot, expiry or place in a series.
	given := text(d, "status") == "completed"
	var v vaccine
	known := false
	for _, c := range codes(d, "vaccineCode") {
		if found, ok := r.pack.vaccines[c]; ok {
			v, known = found, true
			if !v.Other {
				break // a real vaccine decides, even beside an entry that is not one
			}
		}
	}
	if !known {
		r.add(i, "NG-VAX-001", "vaccineCode", "")
	}
	when := text(d, "occurrenceDateTime")
	day, exact, ok := r.date(when)
	if when != "" && !ok {
		r.add(i, "NG-DATE-004", "occurrenceDateTime", "")
	}
	if ok && day.After(r.now) {
		r.add(i, "NG-VAX-003", "occurrenceDateTime", "")
	}
	if s := text(d, "expirationDate"); s != "" {
		exp, whole, good := r.date(s)
		switch {
		case !good:
			r.add(i, "NG-DATE-004", "expirationDate", "")
		case given && ok && exact && !day.Before(end(exp, s, whole)):
			r.add(i, "NG-VAX-002", "expirationDate", "")
		}
	}
	for _, part := range []string{"lotNumber", "expirationDate"} {
		if given && !v.Other && strings.TrimSpace(text(d, part)) == "" {
			r.add(i, "NG-VAX-005", part, "")
			break
		}
	}
	ref, _ := d["patient"].(map[string]any)
	who := text(ref, "reference")
	if who == "" {
		return
	}
	if strings.HasPrefix(who, "#") {
		who = records[i].Name + who
	}
	if k, found := r.child(who, records[i].Doc); found {
		who = r.same(k)
		s := text(records[k].Data, "birthDate")
		born, whole, good := r.date(s)
		if good && whole && ok && day.Before(born) {
			r.add(i, "NG-VAX-004", "occurrenceDateTime", "")
		}
	} else if len(r.kids[who]) > 0 {
		return // more than one patient answers to this link, so the dose belongs to nobody certain
	}
	if given && known && v.Series != "" {
		if r.doses[who] == nil {
			r.doses[who] = map[string][]doseAt{}
		}
		r.doses[who][v.Series] = append(r.doses[who][v.Series], doseAt{i, v.Dose})
	}
}

// child finds the one patient a dose belongs to. Two clinics may both have a Patient/1, so a patient
// in the dose's own document comes first. It gives false when more than one other patient answers.
func (r *run) child(link string, doc int) (int, bool) {
	all := r.kids[link]
	var own []int
	for _, k := range all {
		if r.recs[k].Doc == doc {
			own = append(own, k)
		}
	}
	if len(own) > 0 {
		all = own
	}
	if len(all) == 0 {
		return 0, false
	}
	for _, k := range all[1:] {
		if r.same(k) != r.same(all[0]) {
			return 0, false
		}
	}
	return all[0], true
}

// same gives one key for a patient who was sent more than once, and different keys for different patients.
func (r *run) same(k int) string {
	rec := r.recs[k]
	id := text(rec.Data, "id")
	if rec.Parent != "" || id == "" {
		return "record " + strconv.Itoa(k)
	}
	who, err := json.Marshal([]any{id, rec.Data["birthDate"], rec.Data["name"], rec.Data["identifier"]})
	if err != nil {
		return "record " + strconv.Itoa(k)
	}
	return string(who)
}

// together finds what only shows when records are read side by side.
func (r *run) together() {
	for _, who := range r.phones {
		if len(who) > 1 {
			for _, w := range who {
				r.addAt(w.record, "NG-PHONE-002", "phone", w.at, "")
			}
		}
	}
	for _, series := range r.doses {
		for _, ds := range series {
			count := map[int]int{}
			for _, d := range ds {
				count[d.dose]++
			}
			for _, d := range ds {
				if count[d.dose] > 1 {
					r.add(d.record, "NG-VAX-007", "vaccineCode", "")
				}
				for n := 1; n < d.dose; n++ {
					if count[n] == 0 {
						r.add(d.record, "NG-VAX-006", "vaccineCode", "")
						break
					}
				}
			}
		}
	}
}

// date reads a FHIR date. exact is false when only the year or month is known.
func (r *run) date(s string) (t time.Time, exact, ok bool) {
	switch {
	case yearOnly.MatchString(s):
		t, err := time.ParseInLocation("2006", s, lagos)
		return t, false, err == nil
	case yearMonth.MatchString(s):
		t, err := time.ParseInLocation("2006-01", s, lagos)
		return t, false, err == nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, lagos); err == nil {
		return t, true, true
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.In(lagos), true, true
	}
	return time.Time{}, false, false
}

// end is the first moment after an expiry date: a vaccine is good until its last day is over.
func end(t time.Time, s string, exact bool) time.Time {
	switch {
	case exact:
		return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, lagos)
	case yearOnly.MatchString(s):
		return t.AddDate(1, 0, 0)
	default:
		return t.AddDate(0, 1, 0)
	}
}

func text(d map[string]any, key string) string {
	s, _ := d[key].(string)
	return s
}

func objects(d map[string]any, key string) []map[string]any {
	list, _ := d[key].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, x := range list {
		m, _ := x.(map[string]any) // keep odd items as empty, so positions stay true
		out = append(out, m)
	}
	return out
}

func codes(d map[string]any, key string) []string {
	concept, _ := d[key].(map[string]any)
	var out []string
	for _, c := range objects(concept, "coding") {
		if s := text(c, "code"); s != "" {
			out = append(out, s)
		}
	}
	return out
}
