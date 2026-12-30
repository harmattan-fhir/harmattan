package receive

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/patients"
)

type m = map[string]any

// most is how many records one run may hold, so nothing can fill the computer's memory. The demo clinic and a
// person's own app have a limit each, so neither can shut the other out.
const (
	most     = 2000
	mostHeld = 64 << 20 // bytes, for all of them together
)

var (
	kindForm = regexp.MustCompile(`^[A-Z][A-Za-z]{1,40}$`)
	idForm   = regexp.MustCompile(`^[A-Za-z0-9.\-]{1,64}$`)
)

// store holds what arrived, in memory only.
type store struct {
	records  map[string]m // by Patient/12
	sizes    map[string]int
	held     map[string]int    // bytes, by who sent them
	whose    map[string]string // who sent each record
	from     string            // who is sending now
	versions map[string]int
	order    []string
	n        int
	given    map[string]bool // facilities that were here from the start
	base     string          // this server's own address, which links may spell out
}

func newStore() *store {
	s := &store{records: map[string]m{}, sizes: map[string]int{}, held: map[string]int{}, whose: map[string]string{}, versions: map[string]int{}, given: map[string]bool{}}
	for _, r := range patients.Facilities() {
		kind, _ := r["resourceType"].(string)
		id, _ := r["id"].(string)
		_ = s.put(kind+"/"+id, r)
		s.given[kind+"/"+id] = true
	}
	s.from = "app"
	return s
}

// copy lets a bundle be undone. Records are replaced, never edited, once they are in the store.
func (s *store) copy() store {
	c := *s
	c.records, c.sizes, c.versions, c.order = maps.Clone(s.records), maps.Clone(s.sizes), maps.Clone(s.versions), slices.Clone(s.order)
	c.held, c.whose = maps.Clone(s.held), maps.Clone(s.whose)
	return c
}

// count is how many records one sender sent, or everyone with "".
func (s *store) count(from string) (n int) {
	for at := range s.records {
		if !s.given[at] && (from == "" || s.whose[at] == from) {
			n++
		}
	}
	return n
}

func (s *store) next(kind string) string {
	s.n++
	return fmt.Sprintf("%s/%d", kind, s.n)
}

var errFull = errors.New("this practice server is full")

// put saves a record as its next version.
func (s *store) put(at string, r m) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	// A change moves a record to whoever made it, so nobody can use up another's room.
	who, before, had := s.from, s.whose[at], s.records[at] != nil
	same := had && before == who
	held := s.held[who] + len(raw)
	if same {
		held -= s.sizes[at]
	}
	if held > mostHeld {
		return errFull
	}
	if !same {
		n := 0
		for _, w := range s.whose {
			if w == who {
				n++
			}
		}
		if n >= most {
			return errFull
		}
	}
	if !had {
		s.order = append(s.order, at)
	} else if !same {
		s.held[before] -= s.sizes[at]
	}
	s.held[who], s.sizes[at], s.whose[at] = held, len(raw), who
	s.versions[at]++ // a removed record's numbers are not used again
	_, r["id"], _ = strings.Cut(at, "/")
	meta := maps.Clone(asMap(r["meta"]))
	if meta == nil {
		meta = m{}
	}
	meta["versionId"], meta["lastUpdated"] = fmt.Sprint(s.versions[at]), time.Now().UTC().Format(time.RFC3339)
	r["meta"] = meta
	s.records[at] = r
	return nil
}

func (s *store) etag(at string) string { return fmt.Sprintf(`W/"%d"`, s.versions[at]) }

// stale reports whether a change was made from an older version than the one here.
func (s *store) stale(at, match string) bool {
	return match != "" && match != "*" && strings.TrimPrefix(match, "W/") != fmt.Sprintf(`"%d"`, s.versions[at])
}

// remove takes a record out, unless another still points to it.
func (s *store) remove(at string) error {
	for _, r := range s.records {
		if points(r, at) {
			return errors.New("Another record still points to this one. Remove that one first.")
		}
	}
	s.held[s.whose[at]] -= s.sizes[at]
	delete(s.whose, at)
	delete(s.sizes, at)
	delete(s.records, at)
	s.order = slices.DeleteFunc(s.order, func(x string) bool { return x == at })
	return nil
}

func points(v any, at string) bool {
	switch x := v.(type) {
	case map[string]any:
		if x["reference"] == at {
			return true
		}
		for _, y := range x {
			if points(y, at) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, func(y any) bool { return points(y, at) })
	}
	return false
}

// missing reports whether a record points to a patient who is not here.
func (s *store) missing(r m) bool {
	for _, k := range []string{"patient", "subject"} {
		if ref, _ := asMap(r[k])["reference"].(string); ref != "" && !strings.HasPrefix(ref, "#") && s.records[ref] == nil {
			return true
		}
	}
	return false
}

// filters are the searches we understand. Text matches from the start of a word, in any case, as FHIR says.
var filters = map[string]func(r m, want string) bool{
	"_id":        func(r m, v string) bool { return r["id"] == v },
	"patient":    func(r m, v string) bool { return link(r["patient"], "Patient", v) },
	"identifier": hasNumber,
	"name": func(r m, v string) bool {
		if s, ok := r["name"].(string); ok {
			return starts(s, v)
		}
		return named(r, v, "family", "given", "text")
	},
	"family": func(r m, v string) bool { return named(r, v, "family") },
	"given":  func(r m, v string) bool { return named(r, v, "given") },
	"gender": func(r m, v string) bool { return r["gender"] == v },
	"birthdate": func(r m, v string) bool {
		b, _ := r["birthDate"].(string)
		return b != "" && (b == v || strings.HasPrefix(b, v+"-"))
	},
	"status":        func(r m, v string) bool { return r["status"] == v },
	"organization":  func(r m, v string) bool { return link(r["managingOrganization"], "Organization", v) },
	"address-state": func(r m, v string) bool { return inPlace(r["address"], v) },
}

var fits = map[string][]string{
	"patient": {"Immunization"}, "name": {"Patient", "Organization", "Location"}, "family": {"Patient"}, "given": {"Patient"}, "gender": {"Patient"}, "birthdate": {"Patient"},
	"status": {"Location", "Immunization"}, "organization": {"Location"}, "address-state": {"Patient", "Organization", "Location"},
}

func link(v any, kind, want string) bool {
	ref, _ := asMap(v)["reference"].(string)
	return ref != "" && strings.TrimPrefix(ref, kind+"/") == strings.TrimPrefix(want, kind+"/")
}

func hasNumber(r m, v string) bool {
	system, value, both := strings.Cut(v, "|")
	if !both {
		system, value = "", v
	}
	return slices.ContainsFunc(asList(r["identifier"]), func(x any) bool {
		i := asMap(x)
		return i["value"] == value && (system == "" || i["system"] == system)
	})
}

func starts(s, v string) bool {
	return v != "" && strings.Contains(" "+strings.ToLower(s), " "+strings.ToLower(v))
}

func named(r m, v string, parts ...string) bool {
	return slices.ContainsFunc(asList(r["name"]), func(x any) bool {
		for _, p := range parts {
			list := asList(asMap(x)[p])
			if s, ok := asMap(x)[p].(string); ok {
				list = []any{s}
			}
			if slices.ContainsFunc(list, func(y any) bool { s, _ := y.(string); return starts(s, v) }) {
				return true
			}
		}
		return false
	})
}

func inPlace(v any, want string) bool {
	list := asList(v)
	if one := asMap(v); one != nil { // a Location has one address, others have a list
		list = []any{one}
	}
	return slices.ContainsFunc(list, func(x any) bool { s, _ := asMap(x)["state"].(string); return starts(s, want) })
}

// find searches the way senders look for a patient before making a new one.
// known is false when a condition is one we do not understand.
func (s *store) find(kind string, q url.Values) (out []string, known bool) {
	for k, list := range q {
		if k == "_count" || k == "_format" || k == "_summary" {
			continue
		}
		if filters[k] == nil || (fits[k] != nil && !slices.Contains(fits[k], kind)) || slices.Contains(list, "") || slices.ContainsFunc(list, func(v string) bool { return strings.Contains(v, ",") }) {
			return nil, false
		}
	}
	for _, at := range s.order {
		r := s.records[at]
		ok := r["resourceType"] == kind
		for k, list := range q {
			for _, v := range list {
				ok = ok && (filters[k] == nil || filters[k](r, v))
			}
		}
		if ok {
			out = append(out, at)
		}
	}
	return out, true
}

// relink points every link in a record at the address the record was given here.
func (s *store) relink(v any, to map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		if ref, ok := x["reference"].(string); ok {
			if at := to[ref]; at != "" {
				x["reference"] = at
			} else if at, ok := strings.CutPrefix(ref, s.base); ok && s.base != "" && s.records[at] != nil {
				x["reference"] = at
			} else if kind, query, ok := strings.Cut(ref, "?"); ok && kindForm.MatchString(kind) {
				if q, err := url.ParseQuery(query); err == nil && len(q) > 0 {
					if list, known := s.find(kind, q); known && len(list) == 1 {
						x["reference"] = list[0]
					}
				}
			}
		}
		for _, y := range x {
			s.relink(y, to)
		}
	case []any:
		for _, y := range x {
			s.relink(y, to)
		}
	}
}

func asMap(v any) m      { x, _ := v.(map[string]any); return x }
func asList(v any) []any { x, _ := v.([]any); return x }
