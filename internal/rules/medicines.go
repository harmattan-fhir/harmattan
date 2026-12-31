package rules

import (
	"fmt"
	"strings"
	"time"
)

// barcode is true for the addresses HL7 gives for a GTIN, the number under a pack's barcode.
func barcode(system string) bool {
	return system == "https://www.gs1.org/gtin" || system == "urn:oid:1.3.160"
}

// gtin checks the length and the last digit, by GS1's own sum.
func gtin(s string) bool {
	if n := len(s); n != 8 && n != 12 && n != 13 && n != 14 {
		return false
	}
	sum := 0
	for i := range len(s) {
		c := s[len(s)-1-i]
		if c < '0' || c > '9' {
			return false
		}
		if d := int(c - '0'); i%2 == 1 {
			sum += 3 * d
		} else {
			sum += d // the check digit itself is counted once, which brings a right sum to a multiple of ten
		}
	}
	return sum%10 == 0
}

// barcodes checks each GTIN in one coded part.
func (r *run) barcodes(i int, d map[string]any, part string) {
	concept, _ := d[part].(map[string]any)
	for n, c := range objects(concept, "coding") {
		if barcode(text(c, "system")) && !gtin(text(c, "code")) {
			r.addAt(i, "NG-MED-001", part, fmt.Sprintf("%s.coding[%d].code", part, n), "")
		}
	}
}

func (r *run) medicine(i int, d map[string]any) {
	r.barcodes(i, d, "code")
	for n, x := range objects(d, "identifier") {
		if barcode(text(x, "system")) && !gtin(text(x, "value")) {
			r.addAt(i, "NG-MED-001", "identifier", fmt.Sprintf("identifier[%d].value", n), "")
		}
	}
	batch, _ := d["batch"].(map[string]any)
	if s := text(batch, "expirationDate"); s != "" {
		if _, _, ok := r.date(s); !ok {
			r.add(i, "NG-DATE-004", "batch.expirationDate", "")
		}
	}
}

func (r *run) prescription(i int, d map[string]any) {
	if mistaken(d) {
		return
	}
	r.barcodes(i, d, "medicationCodeableConcept")
	if s := text(d, "authoredOn"); s != "" {
		if _, _, ok := r.date(s); !ok {
			r.add(i, "NG-DATE-004", "authoredOn", "")
		}
	}
	for _, x := range objects(d, "dosageInstruction") {
		if len(x) > 0 {
			return
		}
	}
	r.add(i, "NG-MED-007", "dosageInstruction", "")
}

func (r *run) handover(i int, d map[string]any) {
	if mistaken(d) {
		return
	}
	r.barcodes(i, d, "medicationCodeableConcept")
	s := text(d, "whenHandedOver")
	day, exact, ok := r.date(s)
	if s != "" && !ok {
		r.add(i, "NG-DATE-004", "whenHandedOver", "")
	}
	done := text(d, "status") == "completed"
	if done && ok && day.After(r.now) {
		r.add(i, "NG-MED-003", "whenHandedOver", "")
	}
	pack, known := r.follow(i, d["medicationReference"], "Medication")
	if known && strings.HasPrefix(text(d["medicationReference"].(map[string]any), "reference"), "#") {
		r.barcodesInside(i, pack.data)
	}
	if done && (known || d["medicationReference"] == nil) {
		batch, _ := pack.data["batch"].(map[string]any)
		expiry := text(batch, "expirationDate")
		if strings.TrimSpace(text(batch, "lotNumber")) == "" || strings.TrimSpace(expiry) == "" {
			r.add(i, "NG-MED-005", "medication", "")
		}
		if exp, whole, good := r.date(expiry); good && ok && !day.Before(end(exp, expiry, whole)) {
			r.add(i, "NG-MED-002", "whenHandedOver", "")
		}
	}
	if !done || (!known && d["medicationReference"] != nil) {
		r.res[i].Unseen = append(r.res[i].Unseen, "NG-MED-005")
	}
	other, early := false, false
	for _, link := range objects(d, "authorizingPrescription") {
		order, found := r.follow(i, link, "MedicationRequest")
		if !found || mistaken(order.data) {
			continue
		}
		// A prescription held inside this record names its patient from here too.
		from := i
		if k, top := r.links[text(link, "reference")]; top && k >= 0 {
			from = k
		}
		other = other || r.differ(i, d["subject"], from, order.data["subject"])
		wrote, whole, good := r.date(text(order.data, "authoredOn"))
		early = early || done && ok && exact && good && whole && date(day).Before(date(wrote))
	}
	if other {
		r.add(i, "NG-MED-006", "subject", "")
	}
	if early {
		r.add(i, "NG-MED-004", "whenHandedOver", "")
	}
}

// barcodesInside checks a medicine written inside the record that uses it.
func (r *run) barcodesInside(i int, d map[string]any) {
	bad := false
	concept, _ := d["code"].(map[string]any)
	for _, c := range objects(concept, "coding") {
		bad = bad || barcode(text(c, "system")) && !gtin(text(c, "code"))
	}
	for _, x := range objects(d, "identifier") {
		bad = bad || barcode(text(x, "system")) && !gtin(text(x, "value"))
	}
	if bad {
		r.add(i, "NG-MED-001", "contained", "")
	}
}

// date drops the time of day.
func date(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, lagos) }
