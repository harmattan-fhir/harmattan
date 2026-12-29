package receive

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Task is one situation for a person to type into their software.
type Task struct {
	Code   string  `json:"code"`
	Title  string  `json:"title"`
	Expect string  `json:"expect"` // send or stop
	Do     string  `json:"do"`
	Groups []Group `json:"groups"`

	rules []string
	facts []fact
}

// Group is one record to type in.
type Group struct {
	Title string      `json:"title"`
	Lines [][2]string `json:"lines"`
}

// fact is a check on one record that arrived. It returns what went wrong, or "".
type fact struct {
	kind  string
	check []func(m) string
}

const (
	send = "send"
	halt = "stop"
)

func tasks(p *rules.Pack) []Task {
	var out []Task
	for _, s := range patients.ToSend() {
		t := Task{Code: s.Code, Title: s.Title, Expect: send, rules: s.Rules}
		people, doses := 0, 0
		for _, r := range s.Records {
			if r["resourceType"] == "Patient" {
				people++
			} else {
				doses++
			}
		}
		switch {
		case s.Expect == string(rules.Reject) && doses > 0:
			t.Expect, t.Do = halt, "Register this child, then try to record the dose. Your software should stop you at the dose."
		case s.Expect == string(rules.Reject):
			t.Expect, t.Do = halt, "Try to register this patient. Your software should stop you."
		case doses > 0:
			t.Do = "Register this child, record the dose, and send both."
		case s.Code == "same-person":
			t.Do = "Register this woman twice, as two clinics might, and send both."
		case people > 1:
			t.Do = "Register both twins and send them."
		default:
			t.Do = "Register this patient and send the record."
		}
		n := 0
		for _, r := range s.Records {
			if r["resourceType"] == "Patient" {
				n++
				g, f := person(p, r)
				if g.Title = "Patient"; s.Code == "same-person" {
					g.Title = []string{"First clinic", "Second clinic"}[n-1]
				} else if people > 1 {
					g.Title = []string{"First twin", "Second twin"}[n-1]
				}
				t.Groups, t.facts = append(t.Groups, g), append(t.facts, f)
			} else {
				g, f := dose(p, r)
				t.Groups, t.facts = append(t.Groups, g), append(t.facts, f)
			}
		}
		out = append(out, t)
	}
	return out
}

func person(p *rules.Pack, r m) (Group, fact) {
	var g Group
	f := fact{kind: "Patient"}
	line := func(label, value string) { g.Lines = append(g.Lines, [2]string{label, value}) }
	family, given := "", ""
	if list := asList(r["name"]); len(list) > 0 {
		n := asMap(list[0])
		family, _ = n["family"].(string)
		for _, y := range asList(n["given"]) {
			s, _ := y.(string)
			given = strings.TrimSpace(given + " " + s)
		}
	}
	switch {
	case family == "" && given == "":
		line("Name", "Not known")
	case family == "":
		line("Only name", given)
	case given == "":
		line("Family name", family)
		line("Given name", "Not named yet")
	default:
		line("Family name", family)
		line("Given name", given)
	}
	f.check = append(f.check, func(got m) string { return names(got, family, given) })
	sex, _ := r["gender"].(string)
	line("Sex", strings.ToUpper(sex[:1])+sex[1:])
	f.check = append(f.check, func(got m) string { return is(got["gender"], sex, "the sex") })
	born, _ := r["birthDate"].(string)
	line("Birth date", day(born))
	f.check = append(f.check, func(got m) string { return is(got["birthDate"], born, "the birth date") })
	for _, x := range asList(r["identifier"]) {
		i := asMap(x)
		value, _ := i["value"].(string)
		kind, _ := asMap(asList(asMap(i["type"])["coding"])[0])["code"].(string)
		label := map[string]string{"NIN": "National ID", "MOBILE": "Phone", "MRN": "Hospital number"}[kind]
		line(label, value)
		f.check = append(f.check, func(got m) string { return number(got, value, kind == "MOBILE", strings.ToLower(label[:1])+label[1:]) })
	}
	if len(asList(r["identifier"])) == 0 {
		line("ID and phone", "None")
	}
	a := asMap(asList(r["address"])[0])
	state, _ := a["state"].(string)
	line("State", p.Label(state))
	f.check = append(f.check, func(got m) string { return place(got, "state", state, p.Label(state)) })
	if area, _ := a["district"].(string); area != "" {
		name := p.Label(area)
		if name == area {
			name = "Nowhere"
		}
		line("Local government area", name)
		f.check = append(f.check, func(got m) string { return place(got, "local government area", area, name) })
	}
	return g, f
}

func dose(p *rules.Pack, r m) (Group, fact) {
	g, f := Group{Title: "Dose"}, fact{kind: "Immunization"}
	line := func(label, value string) { g.Lines = append(g.Lines, [2]string{label, value}) }
	code, _ := asMap(asList(asMap(r["vaccineCode"])["coding"])[0])["code"].(string)
	name := p.Label(code)
	if name == code {
		name = "One that does not exist"
	}
	line("Vaccine", name)
	line("Code", code)
	f.check = append(f.check, func(got m) string {
		if slices.ContainsFunc(asList(asMap(got["vaccineCode"])["coding"]), func(x any) bool { return asMap(x)["code"] == code }) {
			return ""
		}
		return "the vaccine code is not the national one"
	})
	when, _ := r["occurrenceDateTime"].(string)
	line("Date given", day(when))
	f.check = append(f.check, func(got m) string {
		s, _ := got["occurrenceDateTime"].(string)
		return is(s[:min(10, len(s))], when, "the date given")
	})
	for _, x := range [][2]string{{"lotNumber", "Lot number"}, {"expirationDate", "Expiry date"}} {
		want, _ := r[x[0]].(string)
		show := want
		if want == "" {
			show = "Not written on the card"
		} else if x[0] == "expirationDate" {
			show = day(want)
		}
		line(x[1], show)
		label := strings.ToLower(x[1][:1]) + x[1][1:]
		f.check = append(f.check, func(got m) string {
			s, _ := got[x[0]].(string)
			if want == "" && s != "" {
				return "a " + label + " was added that nobody gave"
			}
			return is(s, want, "the "+label)
		})
	}
	return g, f
}

func is(got any, want, label string) string {
	s, _ := got.(string)
	switch {
	case strings.EqualFold(s, want):
		return ""
	case s == "":
		return label + " was lost"
	}
	return label + " was changed"
}

func names(got m, family, given string) string {
	gotFamily, gotGiven := "", ""
	for _, x := range asList(got["name"]) {
		n := asMap(x)
		if s, _ := n["family"].(string); s != "" {
			gotFamily = s
		}
		for _, y := range asList(n["given"]) {
			if s, _ := y.(string); s != "" {
				gotGiven = strings.TrimSpace(gotGiven + " " + s)
			}
		}
	}
	if family == "" && given != "" && gotGiven == "" { // one name may sit in either place
		gotFamily, gotGiven = "", gotFamily
	}
	for _, x := range [][3]string{{gotFamily, family, "family name"}, {gotGiven, given, "given name"}} {
		if x[1] == "" && x[0] != "" {
			return "a " + x[2] + " was added that nobody gave"
		}
		if s := is(x[0], x[1], "the "+x[2]); s != "" {
			return s
		}
	}
	return ""
}

var notDigit = regexp.MustCompile(`[^0-9]`)

// number looks for a number wherever software may keep it. Phones may gain +234.
func number(got m, want string, phone bool, label string) string {
	for _, x := range append(slices.Clone(asList(got["identifier"])), asList(got["telecom"])...) {
		s, _ := asMap(x)["value"].(string)
		if s == want {
			return ""
		}
		if d := notDigit.ReplaceAllString(s, ""); phone && strings.TrimPrefix(d, "234") == strings.TrimPrefix(want, "0") {
			return ""
		}
	}
	return "the " + label + " was lost or changed"
}

func place(got m, label string, want ...string) string {
	for _, x := range asList(got["address"]) {
		a := asMap(x)
		var all []string
		for _, k := range []string{"state", "district", "city", "text"} {
			s, _ := a[k].(string)
			all = append(all, s)
		}
		for _, y := range asList(a["line"]) {
			s, _ := y.(string)
			all = append(all, s)
		}
		for _, s := range all {
			for _, w := range want {
				if strings.EqualFold(s, w) || (len(w) > 3 && strings.Contains(strings.ToLower(s), strings.ToLower(w))) {
					return ""
				}
			}
		}
	}
	return "the " + label + " was lost or changed"
}

func day(s string) string {
	if t, err := time.Parse(time.DateOnly, s); err == nil {
		return t.Format("2 January 2006")
	}
	return s + ", only the year is known"
}
