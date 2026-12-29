// Package privacy looks for signs that a file holds real people. It is a guess that can miss some,
// so it only ever warns. It never says what it saw, only what kind of thing.
package privacy

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// InventedTag marks a record made by Harmattan.
const InventedTag = "invented-by-harmattan"

// TestLabel is HL7's own security label for test data. Anyone can put it in meta.security.
const TestLabel = "HTEST"

// Crowd is how many unmarked people with full names and birth dates look like an export from a clinic.
// It is our judgement, not a measured limit.
const Crowd = 20

// Look is what was found.
type Look struct {
	People int      // unmarked people seen
	Real   int      // those with details a real person would have
	Signs  []string // the kinds of detail, in plain words
	crowd  bool
}

// Marked says whether a record says it is invented.
func Marked(d map[string]any) bool {
	meta, _ := d["meta"].(map[string]any)
	for key, code := range map[string]string{"tag": InventedTag, "security": TestLabel} {
		list, _ := meta[key].([]any)
		for _, x := range list {
			if c, _ := x.(map[string]any); c["code"] == code {
				return true
			}
		}
	}
	return false
}

// Check looks at every person not marked as invented.
func Check(records []rules.Record) Look { return check(records, false) }

// Strict looks at everybody, marked or not. Use it before anything is shared.
func Strict(records []rules.Record) Look { return check(records, true) }

func check(records []rules.Record, all bool) Look {
	var l Look
	marked, named := map[string]bool{}, map[string]bool{}
	for _, r := range records {
		m := Marked(r.Data) || r.Parent != "" && marked[r.Parent]
		marked[r.Name] = m
		kind, _ := r.Data["resourceType"].(string)
		if m && !all || !slices.Contains([]string{"Patient", "RelatedPerson", "Person"}, kind) {
			continue
		}
		l.People++
		signs, who := look(r.Data)
		if who != "" {
			named[who] = true
		}
		if len(signs) < 2 {
			continue
		}
		l.Real++
		for _, s := range signs {
			if !slices.Contains(l.Signs, s) {
				l.Signs = append(l.Signs, s)
			}
		}
	}
	l.crowd = len(named) >= Crowd
	slices.Sort(l.Signs)
	return l
}

// Found is true when a person should stop and look.
func (l Look) Found() bool { return l.Real > 0 || l.crowd }

// Warning is what to tell people, or "" when nothing stood out.
func (l Look) Warning() string {
	if !l.Found() {
		return ""
	}
	seen := fmt.Sprintf("%d people have a full name and birth date", l.People)
	if l.Real > 0 {
		seen = fmt.Sprintf("%d of %d people have %s", l.Real, l.People, strings.Join(l.Signs, ", "))
	}
	return "This may be real patient data: " + seen + ". Stop unless you are sure it is invented. Harmattan is guessing, and can miss real people. If it is invented, put HL7's test label, HTEST, in each record's meta.security."
}

const (
	full  = "a full name and birth date"
	nin   = "a national ID number that could be real"
	phone = "a phone number that could be real"
	email = "an email address that could be real"
	home  = "a home address"
	photo = "a photo"
)

var (
	ninForm   = regexp.MustCompile(`^[0-9]{11}$`)
	phoneForm = regexp.MustCompile(`^(0|\+?234)[789][01][0-9]{8}$`)
	emailForm = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[A-Za-z]{2,}$`)
	dayForm   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	// Names set aside for examples in RFC 2606.
	exampleSite = regexp.MustCompile(`(?i)([@.])(example\.(com|net|org)|[a-z0-9-]+\.(test|example|invalid))$`)
	spaces      = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")
	pretend     = []string{"test", "tester", "testing", "example", "sample", "dummy", "demo", "fake", "doe", "invented"}
)

func look(d map[string]any) (signs []string, who string) {
	add := func(s string) {
		if !slices.Contains(signs, s) {
			signs = append(signs, s)
		}
	}
	var words []string
	for _, n := range objects(d, "name") {
		one := strings.Fields(text(n, "family"))
		gs, _ := n["given"].([]any)
		for _, g := range gs {
			s, _ := g.(string)
			one = append(one, strings.Fields(s)...)
		}
		if len(one) == 0 {
			one = strings.Fields(text(n, "text"))
		}
		words = append(words, one...)
	}
	for i := range words {
		words[i] = strings.ToLower(words[i])
		if slices.Contains(pretend, words[i]) {
			return nil, "" // a name nobody would mistake for a patient
		}
	}
	if born := text(d, "birthDate"); len(words) > 1 && dayForm.MatchString(born) {
		add(full)
		who = strings.Join(words, " ") + born
	}
	for _, id := range objects(d, "identifier") {
		value := spaces.Replace(text(id, "value"))
		switch {
		case phoneLike(value):
			add(phone)
		case hasCode(id, "NIN") && ninLike(value):
			add(nin)
		}
	}
	for _, t := range objects(d, "telecom") {
		switch v := strings.TrimSpace(text(t, "value")); {
		case phoneLike(spaces.Replace(v)):
			add(phone)
		case emailLike(v):
			add(email)
		}
	}
	for _, a := range objects(d, "address") {
		if lines, _ := a["line"].([]any); len(lines) > 0 {
			add(home)
		}
	}
	for _, p := range objects(d, "photo") {
		if text(p, "data") != "" || text(p, "url") != "" {
			add(photo)
		}
	}
	return signs, who
}

// Text says whether free text holds a phone number, a long ID or an email address.
func Text(s string) bool {
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\r\n,;:<>()[]\"'", r) }) {
		w = strings.Trim(w, ".!?")
		if emailLike(w) {
			return true
		}
	}
	for _, run := range digits.FindAllString(s, -1) {
		if n := spaces.Replace(run); phoneLike(n) || ninLike(n) {
			return true
		}
	}
	return false
}

var digits = regexp.MustCompile(`\+?[0-9][0-9 .()-]{8,20}[0-9]`)

func emailLike(v string) bool { return emailForm.MatchString(v) && !exampleSite.MatchString(v) }

// ninLike leaves out numbers starting 0000, which is how Harmattan marks the ones it invents. If real
// numbers are spread evenly, that misses about one person in 10,000.
func ninLike(v string) bool {
	return ninForm.MatchString(v) && !strings.HasPrefix(v, "0000") && !madeUp(v)
}

// phoneLike leaves out 0800 and 0700, which are company lines, and numbers people type when making one up.
func phoneLike(v string) bool {
	if !phoneForm.MatchString(v) {
		return false
	}
	short := v[len(v)-10:]
	return !strings.HasPrefix(short, "800") && !strings.HasPrefix(short, "700") && !madeUp(short)
}

// madeUp finds five digits in a row that repeat or count up or down, such as 00000 or 12345.
func madeUp(v string) bool {
	run, step := 1, 0
	for i := 1; i < len(v); i++ {
		d := int(v[i]) - int(v[i-1])
		if d == step && d >= -1 && d <= 1 {
			run++
		} else {
			run, step = 2, d
		}
		if run >= 5 && step >= -1 && step <= 1 {
			return true
		}
	}
	return false
}

func hasCode(d map[string]any, want string) bool {
	t, _ := d["type"].(map[string]any)
	return slices.ContainsFunc(objects(t, "coding"), func(c map[string]any) bool { return text(c, "code") == want })
}

func text(d map[string]any, key string) string { s, _ := d[key].(string); return s }

func objects(d map[string]any, key string) (out []map[string]any) {
	list, _ := d[key].([]any)
	for _, x := range list {
		if m, ok := x.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
