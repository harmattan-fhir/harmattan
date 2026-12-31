// Package rules decides whether a health record suits real Nigerian patients.
// It is pure: it never reads the clock, disk or network, and never changes a record.
package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Answer is what a rule, or a whole record, comes to.
type Answer string

const (
	Accept     Answer = "accept"
	Flag       Answer = "flag"
	Reject     Answer = "reject"
	NotChecked Answer = "not_checked"
)

// Rule explains one check in plain words.
type Rule struct {
	Code   string `json:"code"`
	Title  string `json:"title"`
	Answer Answer `json:"answer"`
	Why    string `json:"why"`
	Fix    string `json:"fix"`
	Source string `json:"source"`
	Date   string `json:"date"` // when the rule last changed
	Review string `json:"review"`
	// ReviewedBy names the clinician, their role and the date.
	ReviewedBy string `json:"reviewedBy,omitempty"`
	From       string `json:"from,omitempty"` // the programme or state pack that set this rule
}

type area struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

type vaccine struct {
	Name   string `json:"name"`
	Series string `json:"series"`
	Dose   int    `json:"dose"`
	Other  bool   `json:"other"` // on the national list, but not a vaccine
}

// Set is a list of rules that can be looked up by code.
type Set struct {
	Rules  []Rule `json:"rules"`
	byCode map[string]Rule
}

// Exceptions are the parts a national guide demands but real clinics cannot always give.
type Exceptions struct {
	Why  string `json:"why"`
	List []struct {
		Kind  string   `json:"kind"`
		Part  string   `json:"part"`
		Rules []string `json:"rules"`
	} `json:"list"`
}

// Pack is every rule in use, from all the packs together, with the reference lists they need.
type Pack struct {
	Pack    string `json:"pack"`
	Version string `json:"version"`
	Set
	Exceptions Exceptions `json:"exceptions"`
	// Guide is the exact national guide one pack was written for, and Guides those of every pack.
	Guide  Guide   `json:"guide"`
	Guides []Guide `json:"-"`

	Owner map[string]string `json:"-"` // which pack a rule came from
	Have  map[string]string `json:"-"` // the packs in use and their versions

	states   map[string]string
	lgas     map[string]area
	vaccines map[string]vaccine
	wards    wards

	Extra  []Extra `json:"-"`
	layers []string
	sum    [sha256.Size]byte
}

// Guide names one version of a published guide.
type Guide struct{ Name, Version string }

// Extra is a rule written as data in a programme's or state's pack.
type Extra struct {
	Code, Kind, Part string
	// Fine is true when the record is all right. An error means it could not tell.
	Fine func(raw []byte, now time.Time) (bool, error)
}

// Title names every pack in use, the national one first.
func (p *Pack) Title() string {
	return strings.Join(p.layers, " + ")
}

// ID changes when any rule or list changes, so two runs can be shown to have used the same rules.
func (p *Pack) ID() string { return hex.EncodeToString(p.sum[:8]) }

// Copy lets layers be added without touching the national pack.
func (p *Pack) Copy() *Pack {
	c := *p
	c.Rules, c.Extra, c.layers = slices.Clone(p.Rules), slices.Clone(p.Extra), slices.Clone(p.layers)
	c.byCode, c.Owner, c.Have = maps.Clone(p.byCode), maps.Clone(p.Owner), maps.Clone(p.Have)
	return &c
}

// Put adds a rule or replaces the one with its code.
func (p *Pack) Put(r Rule) {
	if i := slices.IndexFunc(p.Rules, func(x Rule) bool { return x.Code == r.Code }); i >= 0 {
		p.Rules[i] = r
	} else {
		p.Rules = append(p.Rules, r)
	}
	p.byCode[r.Code] = r
}

// Name records that a pack is in use.
func (p *Pack) Name(name, version string) {
	p.Have[name] = version
	p.layers = append(p.layers, name+" "+version)
}

// Stack makes the rules ID depend on one more file.
func (p *Pack) Stack(raw []byte) {
	one := sha256.Sum256(raw)
	p.sum = sha256.Sum256(append(p.sum[:], one[:]...))
}

// Meets says whether the packs that name builds on are here, in exactly the versions it was written for.
func (p *Pack) Meets(name string, needs map[string]string) error {
	for _, n := range slices.Sorted(maps.Keys(needs)) {
		if have, ok := p.Have[n]; !ok {
			return fmt.Errorf("%s needs a pack that is not here, or comes after it", name)
		} else if have != needs[n] {
			return fmt.Errorf("%s was written for another version of %s; this is %s. Check that it still makes sense, then update its needs", name, n, have)
		}
	}
	return nil
}

// Ready checks every rule again after layers were added.
func (p *Pack) Ready() error { return p.index() }

// Load reads the packs that ship inside the program, the national one first, and refuses them
// if their rules do not match the checks in this program.
func Load(referenceJSON, wardsGZ []byte, files ...[]byte) (*Pack, error) {
	p := &Pack{Owner: map[string]string{}, Have: map[string]string{}}
	p.Stack(referenceJSON)
	p.Stack(wardsGZ)
	for _, raw := range files {
		var one struct {
			Pack
			Needs map[string]string `json:"needs"`
		}
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, fmt.Errorf("read rules: %w", err)
		}
		if err := p.Meets(one.Pack.Pack, one.Needs); err != nil {
			return nil, err
		}
		if one.Guide.Name != "" {
			p.Guides = append(p.Guides, one.Guide)
		}
		for _, r := range one.Rules {
			p.Owner[r.Code] = one.Pack.Pack
		}
		p.Rules = append(p.Rules, one.Rules...)
		p.Exceptions.Why = one.Exceptions.Why
		p.Exceptions.List = append(p.Exceptions.List, one.Exceptions.List...)
		p.Name(one.Pack.Pack, one.Version)
		p.Stack(raw)
	}
	var ref struct {
		States   map[string]string  `json:"states"`
		LGAs     map[string]area    `json:"lgas"`
		Vaccines map[string]vaccine `json:"vaccines"`
	}
	if err := json.Unmarshal(referenceJSON, &ref); err != nil {
		return nil, fmt.Errorf("read reference lists: %w", err)
	}
	p.states, p.lgas, p.vaccines = ref.States, ref.LGAs, ref.Vaccines
	if err := p.readWards(wardsGZ); err != nil {
		return nil, err
	}
	if err := p.index(); err != nil {
		return nil, err
	}
	for _, x := range p.Exceptions.List {
		for _, code := range x.Rules {
			if r, ok := p.byCode[code]; !ok || r.Answer != Flag {
				return nil, fmt.Errorf("the exception for %s.%s needs a rule that flags, not %s", x.Kind, x.Part, code)
			}
		}
	}
	for _, code := range implemented {
		if _, ok := p.byCode[code]; !ok {
			return nil, fmt.Errorf("no pack describes rule %s", code)
		}
	}
	if len(p.byCode) != len(implemented) {
		return nil, fmt.Errorf("the packs have %d rules but this program can check %d", len(p.byCode), len(implemented))
	}
	return p, nil
}

// LoadSet reads rules that have no Nigerian reference lists.
func LoadSet(raw []byte) (Set, error) {
	var s Set
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, fmt.Errorf("read rules: %w", err)
	}
	return s, s.index()
}

func (s *Set) index() error {
	s.byCode = make(map[string]Rule, len(s.Rules))
	for _, r := range s.Rules {
		if _, dup := s.byCode[r.Code]; dup {
			return fmt.Errorf("rule %s appears twice", r.Code)
		}
		if r.Title == "" || r.Why == "" || r.Fix == "" || r.Source == "" || r.Review == "" {
			return fmt.Errorf("rule %s is missing its title, reason, fix, source or review status", r.Code)
		}
		if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
			return fmt.Errorf("rule %s needs the date it last changed, such as 2026-12-28", r.Code)
		}
		if r.Answer != Flag && r.Answer != Reject && r.Answer != NotChecked {
			return fmt.Errorf("rule %s has answer %q; use flag, reject or not_checked", r.Code, r.Answer)
		}
		if !slices.Contains([]string{"awaiting_clinician", "not_needed", "reviewed"}, r.Review) {
			return fmt.Errorf("rule %s has an unknown review status; use awaiting_clinician, not_needed or reviewed", r.Code)
		}
		if (r.Review == "reviewed") != (r.ReviewedBy != "") {
			return fmt.Errorf("rule %s: a reviewed rule names its clinician and date in reviewedBy, and no other rule does", r.Code)
		}
		s.byCode[r.Code] = r
	}
	return nil
}

// Find looks a rule up by its code, in any letter case.
func (s Set) Find(code string) (Rule, bool) {
	r, ok := s.byCode[strings.ToUpper(strings.TrimSpace(code))]
	return r, ok
}

// Get returns a rule the program itself names. The tests prove that every such rule exists.
func (s Set) Get(code string) Rule {
	if r, ok := s.byCode[code]; ok {
		return r
	}
	return Rule{Code: code, Title: "Unknown rule", Answer: NotChecked, Review: "not_needed"}
}

// Label gives the plain name for a state, area or vaccine code, or the code itself when it is not on a list.
func (p *Pack) Label(code string) string {
	if n, ok := p.states[code]; ok {
		return n
	}
	if a, ok := p.lgas[code]; ok {
		return a.Name
	}
	if v, ok := p.vaccines[code]; ok {
		return v.Name
	}
	return code
}
