package files

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/harmattan-fhir/harmattan/packs"
)

// row is one line of a register, and where it stands in the file.
type row struct {
	line  int
	cells []string
}

// headings are the names registers give their columns, without spaces or marks, and what each one holds.
var headings = map[string]string{
	"number": "id no number cardno cardnumber childno childnumber patientid patientno patientnumber childid hospitalno hospitalnumber clinicno clinicnumber registrationno registrationnumber regno mrn uniqueid immunizationcardnumber immunisationcardnumber vaccinationcardnumber",
	"nin":    "nin nationalid nationalidno nationalidnumber nationalidentificationnumber ninnumber",
	"given":  "given givenname givennames firstname forename", "middle": "middlename othername othernames",
	"family": "family familyname surname lastname", "name": "name names fullname nameofchild nameofpatient nameofthechild",
	"born": "dob dateofbirth birthdate birthday datebirth born", "sex": "sex gender",
	"phone": "phone phoneno phonenumber mobile mobileno mobilenumber telephone telephonenumber gsm gsmnumber caregiverphone caregiverphonenumber caregiversphone mothersphone motherphone mothersphonenumber parentphone parentsphone contactnumber",
	"state": "state stateofresidence", "lga": "lga lgaofresidence localgovernment localgovernmentarea district", "ward": "ward wardname",
	"address": "address homeaddress residentialaddress houseaddress", "city": "town city village settlement community",
	"vaccine": "vaccine vaccinename vaccinecode vaccinegiven antigen antigengiven", "dose": "dose doseno dosenumber",
	"day": "dategiven datevaccinated vaccinationdate dateofvaccination immunizationdate immunisationdate dateofimmunization dateofimmunisation vaccinedate dateadministered",
	"lot": "batch batchno batchnumber lot lotno lotnumber vaccinebatch vaccinebatchnumber", "expiry": "expiry expirydate expirationdate expdate vaccineexpiry vaccineexpirydate",
}

var byHeading = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	for what, names := range headings {
		for n := range strings.FieldsSeq(names) {
			m[n] = what
		}
	}
	return m
})

// lists holds the national names for states, areas and vaccines, as registers write them.
var lists = sync.OnceValue(func() (l struct{ states, areas, vaccines, series map[string]string }) {
	var ref struct {
		States   map[string]string
		LGAs     map[string]struct{ Name, State string }
		Vaccines map[string]struct {
			Series string
			Dose   int
		}
	}
	if err := json.Unmarshal(packs.NGReference, &ref); err != nil {
		panic(err) // our own file, and the tests read it
	}
	l.states, l.areas, l.vaccines, l.series = map[string]string{"fct": "FC", "abuja": "FC", "fctabuja": "FC", "federalcapitalterritory": "FC"}, map[string]string{}, map[string]string{}, map[string]string{
		"bcg": "BCG", "hepb": "HepB birth dose", "hepatitisb": "HepB birth dose", "hbv": "HepB birth dose", "opv": "OPV", "oralpolio": "OPV", "penta": "Pentavalent", "pentavalent": "Pentavalent",
		"pcv": "PCV", "rota": "Rotavirus", "rotavirus": "Rotavirus", "ipv": "IPV", "malaria": "Malaria", "malariavaccine": "Malaria", "vita": "Vitamin A", "vitamina": "Vitamin A", "mr": "Measles rubella", "measlesrubella": "Measles rubella",
		"yf": "Yellow Fever", "yellowfever": "Yellow Fever", "mena": "Meningitis", "meningitis": "Meningitis", "td": "", "tetanusdiphtheria": "", "hpv": "Human PapillomaVirus (HPV)",
	}
	for code, name := range ref.States {
		l.states[plain(code)], l.states[plain(name)] = code, code
	}
	for code, a := range ref.LGAs {
		n := plain(a.Name)
		l.areas[strings.ToLower(a.State)+n], l.areas[code] = code, code
		if _, twice := l.areas[n]; twice {
			l.areas[n] = "" // two states have an area of this name
		} else {
			l.areas[n] = code
		}
	}
	for code, v := range ref.Vaccines {
		l.vaccines[v.Series+strconv.Itoa(v.Dose)], l.vaccines[strings.ToLower(code)] = code, code
	}
	return l
})

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func heading(s string) string {
	n, known := plain(s), byHeading()
	for _, start := range []string{"", "childs", "child", "patients", "patient"} {
		if rest, ok := strings.CutPrefix(n, start); ok && known[rest] != "" {
			return known[rest]
		}
	}
	n = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(n, "date"), "date"), "given")
	if code := vaccine(n, ""); code != "" {
		return "=" + code // a column for one vaccine, holding the day it was given
	}
	return ""
}

var numbered = regexp.MustCompile(`^(.*?)([0-9]?)$`)

// vaccine finds the national code for a name such as "OPV 1", or "" when the name does not settle it.
func vaccine(name, dose string) string {
	l := lists()
	if code := l.vaccines[strings.ToLower(strings.TrimSpace(name))]; code != "" {
		return code
	}
	m := numbered.FindStringSubmatch(strings.TrimSuffix(strings.TrimSuffix(plain(name), "dose"), "birth"))
	series, ok := l.series[m[1]]
	if !ok {
		return ""
	}
	n := m[2]
	if n == "" {
		n = plain(dose)
	}
	if series == "HepB birth dose" && (n == "0" || n == "") {
		n = "1" // the dose at birth is written HepB 0
	}
	if n == "" && l.vaccines[series+"2"] == "" {
		n = "1" // there is only one
	}
	return l.vaccines[series+n]
}

func fromCSV(raw []byte) (File, error) {
	head := raw
	for i, n := 0, 0; i < len(raw); i++ {
		if raw[i] == '\n' {
			if n++; n == 5 {
				head = raw[:i]
				break
			}
		}
	}
	mark := slices.MaxFunc([]rune{',', ';', '\t'}, func(a, b rune) int {
		return bytes.Count(head, []byte(string(a))) - bytes.Count(head, []byte(string(b)))
	})
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = mark, -1, true
	var rows []row
	parts := 0
	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			line := 1
			var p *csv.ParseError
			if errors.As(err, &p) {
				line = p.StartLine
			}
			return File{}, fmt.Errorf("not valid CSV, near line %d", line)
		}
		if parts += len(cells); parts > maxParts {
			return File{}, errParts
		}
		line, _ := r.FieldPos(0)
		rows = append(rows, row{line, cells})
	}
	return register(rows)
}

const headRows = 20 // titles may stand above the headings

// register makes one document for each person, with their doses.
func register(rows []row) (File, error) {
	at, best := -1, 1
	for i, r := range rows[:min(len(rows), headRows)] {
		n := 0
		for _, c := range r.cells {
			if heading(c) != "" {
				n++
			}
		}
		if n > best {
			at, best = i, n
		}
	}
	if at < 0 {
		return File{}, other("a table with no headings Harmattan knows; name the columns, such as First name, Surname, Date of birth, Sex, State and LGA")
	}
	var cols, left []string
	used := map[string]bool{}
	for _, c := range rows[at].cells {
		h := heading(c)
		if used[h] {
			h = "" // a second column of the same kind
		}
		used[h] = h != ""
		cols = append(cols, h)
	}
	b := builder{cols: cols, left: map[int]bool{}, people: map[string]int{}}
	if !used["vaccine"] { // these belong to a dose, and nothing says which
		for i, h := range cols {
			if h == "lot" || h == "expiry" || h == "dose" || h == "day" {
				b.cols[i] = ""
			}
		}
	}
	for _, r := range rows[at+1:] {
		b.row(r)
	}
	if len(b.docs) == 0 {
		return File{}, errors.New("a register with no rows under its headings")
	}
	f := File{Docs: make([]Doc, len(b.docs))}
	for i, d := range b.docs {
		f.Docs[i] = d.finish()
	}
	note := []string{fmt.Sprintf("Read as a register. Harmattan made the FHIR records from its %s, so this checks the register and not your software's FHIR.", count(b.rows, "row"))}
	for i := range len(cols) + 1 {
		if b.left[i] {
			left = append(left, letter(i))
		}
	}
	if b.left[len(cols)] {
		left[len(left)-1] += " onwards"
	}
	if len(left) > 0 {
		note = append(note, "Not checked, because Harmattan could not tell what they hold: "+map[bool]string{true: "column ", false: "columns "}[len(left) == 1]+strings.Join(left, ", ")+".")
	}
	if b.dayFirst {
		note = append(note, "Dates such as 03/04/2026 were read with the day first.")
	}
	f.Note = strings.Join(note, " ")
	return f, nil
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return strconv.Itoa(n) + " " + what + "s"
}

// letter names a column as a spreadsheet does.
func letter(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

type (
	m      = map[string]any
	person struct {
		line    int
		patient m
		doses   []m
		lines   []int
	}
	builder struct {
		cols     []string
		left     map[int]bool // columns that hold something and were not read
		people   map[string]int
		docs     []*person
		rows     int
		dayFirst bool
	}
)

var empty = map[string]bool{"": true, "-": true, "--": true, "na": true, "n/a": true, "nil": true, "none": true, "null": true}

func (b *builder) row(r row) {
	is, wide := map[string]string{}, []m{}
	for i, c := range r.cells {
		if c = strings.TrimSpace(c); empty[strings.ToLower(c)] {
			continue
		}
		h := ""
		if i < len(b.cols) {
			h = b.cols[i]
		}
		switch {
		case h == "":
			b.left[min(i, len(b.cols))] = true
		case h[0] == '=':
			if l := strings.ToLower(c); l != "no" && l != "not given" {
				wide = append(wide, dose(h[1:], "", b.date(c)))
			}
		default:
			is[h] = c
		}
	}
	doses := wide
	if name := is["vaccine"]; name != "" || is["day"] != "" {
		d := dose(vaccine(name, is["dose"]), strings.TrimSpace(name+" "+is["dose"]), b.date(is["day"]))
		set(d, "lotNumber", is["lot"])
		set(d, "expirationDate", b.date(is["expiry"]))
		doses = append(doses, d)
	}
	p := b.patient(is)
	if len(p) == 0 && len(doses) == 0 {
		return
	}
	b.rows++
	// Rows for more doses of one person repeat who they are. Only the same number or full name, with
	// everything else the same, makes them one person; anything less stays apart, so the check can ask.
	key := ""
	if len(doses) > 0 && (is["number"] != "" || is["nin"] != "" || is["born"] != "" && (is["given"] != "" && is["family"] != "" || strings.Contains(is["name"], " "))) {
		raw, _ := json.Marshal(p)
		key = string(raw)
	}
	n, known := b.people[key]
	if key == "" || !known {
		n = len(b.docs)
		b.docs = append(b.docs, &person{line: r.line, patient: p})
		if key != "" {
			b.people[key] = n
		}
	}
	for _, d := range doses {
		b.docs[n].doses, b.docs[n].lines = append(b.docs[n].doses, d), append(b.docs[n].lines, r.line)
	}
}

func set(r m, key, v string) {
	if v != "" {
		r[key] = v
	}
}

func dose(code, words, day string) m {
	what := m{}
	if code != "" {
		what["coding"] = []m{{"system": "https://nphcda.gov.ng/ig/CodeSystem/ng-vaccine-local", "code": code}}
	}
	set(what, "text", words)
	d := m{"resourceType": "Immunization", "status": "completed"}
	if len(what) > 0 {
		d["vaccineCode"] = what
	}
	set(d, "occurrenceDateTime", day)
	return d
}

func (b *builder) patient(is map[string]string) m {
	p := m{}
	var ids []m
	if v := is["number"]; v != "" {
		ids = append(ids, m{"type": m{"text": "Number in the register"}, "value": v})
	}
	if v := is["nin"]; v != "" {
		const guide = "https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs"
		ids = append(ids, m{"type": m{"coding": []m{{"system": guide, "code": "NIN"}}}, "system": guide, "value": v})
	}
	if len(ids) > 0 {
		p["identifier"] = ids
	}
	name := m{}
	set(name, "text", is["name"])
	set(name, "family", is["family"])
	var given []string
	for _, part := range []string{"given", "middle"} {
		if is[part] != "" {
			given = append(given, is[part])
		}
	}
	if len(given) > 0 {
		name["given"] = given
	}
	if len(name) > 0 {
		p["name"] = []m{name}
	}
	set(p, "birthDate", b.date(is["born"]))
	sex := strings.ToLower(is["sex"])
	if full := map[string]string{"m": "male", "boy": "male", "f": "female", "girl": "female"}[sex]; full != "" {
		sex = full
	}
	set(p, "gender", sex)
	if is["phone"] != "" {
		p["telecom"] = []m{{"system": "phone", "value": is["phone"]}}
	}
	if a := address(is); len(a) > 0 {
		p["address"] = []m{a}
	}
	return p
}

// address writes the national codes for names it can settle, and otherwise the words as they are.
func address(is map[string]string) m {
	l, a := lists(), m{}
	state := plain(is["state"])
	code := l.states[state]
	if code == "" {
		code = l.states[strings.TrimSuffix(state, "state")]
	}
	if code != "" {
		a["state"] = code
	} else {
		set(a, "state", is["state"])
	}
	text := is["address"]
	if lga := is["lga"]; lga != "" {
		name := plain(lga)
		for _, end := range []string{"localgovernmentarea", "localgovernment", "lga"} {
			if short := strings.TrimSuffix(name, end); short != "" {
				name = short
			}
		}
		area := l.areas[strings.ToLower(strings.TrimSpace(lga))]
		if area == "" && code != "" {
			area = l.areas[strings.ToLower(code)+name]
		}
		found, shared := l.areas[name]
		if area == "" {
			area = found
		}
		switch {
		case area != "":
			a["district"] = area
		case shared: // the name alone does not say which state's area it is
			text = strings.TrimPrefix(text+", "+lga, ", ")
		default:
			a["district"] = lga
		}
	}
	if ward := is["ward"]; ward != "" && l.areas[fmt.Sprint(a["district"])] != "" {
		a["extension"] = []m{{"url": "https://nphcda.gov.ng/ig/StructureDefinition/nigeria-administrative-ward", "valueCodeableConcept": m{"text": ward}}}
	} else if ward != "" {
		text = strings.TrimPrefix(text+", "+ward, ", ")
	}
	set(a, "text", text)
	set(a, "city", is["city"])
	return a
}

var dayForms = []string{"2/1/2006", "2-1-2006", "2.1.2006"}

// date writes a day as FHIR has it. Nigeria writes the day first. A date that fits no form stays as it
// was, so that the check finds it.
func (b *builder) date(s string) string {
	s = strings.TrimSpace(s)
	for _, end := range []string{" 00:00:00", " 00:00", "T00:00:00"} {
		s = strings.TrimSuffix(s, end)
	}
	for _, form := range append([]string{time.DateOnly, "2006/1/2", "2 Jan 2006", "2-Jan-2006", "2 January 2006", "2-January-2006"}, dayForms...) {
		t, err := time.Parse(form, s)
		if err != nil {
			continue
		}
		if slices.Contains(dayForms, form) && t.Day() <= 12 && t.Day() != int(t.Month()) {
			b.dayFirst = true
		}
		return t.Format(time.DateOnly)
	}
	return s
}

func (p *person) finish() Doc {
	p.patient["resourceType"] = "Patient"
	d := Doc{Label: "row " + strconv.Itoa(p.line)}
	if len(p.doses) == 0 {
		d.Raw = pretty(p.patient)
		d.Lines = func(see func(string, int)) { see("", p.line) }
		return d
	}
	entries, lines := []m{}, []int{}
	add := func(r m, line int) string {
		sum := sha256.Sum256(fmt.Appendf(nil, "%d %d", line, len(entries)))
		sum[6], sum[8] = sum[6]&0x0f|0x50, sum[8]&0x3f|0x80
		id := fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
		entries, lines = append(entries, m{"fullUrl": id, "resource": r}), append(lines, line)
		return id
	}
	who := ""
	if len(p.patient) > 1 {
		who = add(p.patient, p.line)
	}
	for i, dose := range p.doses {
		if who != "" {
			dose["patient"] = m{"reference": who}
		}
		add(dose, p.lines[i])
	}
	d.Raw = pretty(m{"resourceType": "Bundle", "type": "collection", "entry": entries})
	d.Lines = func(see func(string, int)) {
		see("", p.line)
		for i, n := range lines {
			see("entry["+strconv.Itoa(i)+"]", n)
		}
	}
	return d
}
