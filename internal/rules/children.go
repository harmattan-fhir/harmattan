package rules

import (
	"encoding/json"
	"strings"
)

// kid is a patient that a link leads to. Every record of one child has the same child number.
type kid struct{ record, child int }

// unsure stands for a link that leads to more than one child.
const unsure = -1

type linkIn struct {
	link string
	doc  int
}

// kids finds the child a dose belongs to.
type kids struct {
	near map[linkIn]kid // patients in the same document as the dose
	all  map[string]kid
}

// find looks in the dose's own document first, because two clinics may both have a Patient/1. It gives
// false when no patient answers, or when more than one child does.
func (k kids) find(link string, doc int) (kid, bool) {
	at, ok := k.near[linkIn{link, doc}]
	if !ok {
		at, ok = k.all[link]
	}
	return at, ok && at.child != unsure
}

// children lists every patient by the links that may lead to them.
func children(records []Record) kids {
	out, child := kids{map[linkIn]kid{}, map[string]kid{}}, sameChild(records)
	for i, rec := range records {
		if text(rec.Data, "resourceType") != "Patient" {
			continue
		}
		put := func(link string) {
			now := kid{i, child[i]}
			near := linkIn{link, rec.Doc}
			if old, taken := out.near[near]; taken && old.child != now.child {
				out.near[near] = kid{i, unsure}
			} else {
				out.near[near] = now
			}
			if old, taken := out.all[link]; taken && old.child != now.child {
				out.all[link] = kid{i, unsure}
			} else {
				out.all[link] = now
			}
		}
		if id := text(rec.Data, "id"); id != "" && rec.Parent != "" {
			put(rec.Parent + "#" + id)
		} else if id != "" {
			put("Patient/" + id)
		}
		if rec.URL != "" {
			put(rec.URL)
		}
	}
	return out
}

// sameChild numbers the children, so that a child sent more than once keeps one number. The full address
// settles it, so two different web addresses are never joined. Otherwise the patient number must match
// together with the birth date and either the ID or the name, since a patient number alone may belong to
// someone else at another clinic.
func sameChild(records []Record) []int {
	first := make([]int, len(records))
	root := func(i int) int {
		for first[i] != i {
			first[i] = first[first[i]]
			i = first[i]
		}
		return i
	}
	seen, web := map[string]int{}, make([]string, len(records)) // web holds the web address of each group
	for i, rec := range records {
		first[i] = i
		if strings.HasPrefix(rec.URL, "http://") || strings.HasPrefix(rec.URL, "https://") {
			web[i] = rec.URL
		}
		if rec.Parent != "" || text(rec.Data, "resourceType") != "Patient" {
			continue
		}
		join := func(what string, v ...any) {
			raw, err := json.Marshal(append([]any{what}, v...))
			if err != nil {
				return
			}
			j, ok := seen[string(raw)]
			if !ok {
				seen[string(raw)] = i
				return
			}
			a, b := root(i), root(j)
			if web[a] != "" && web[b] != "" && web[a] != web[b] {
				return
			}
			if web[b] == "" {
				web[b] = web[a]
			}
			first[a] = b
		}
		if strings.Contains(rec.URL, ":") {
			join("address", rec.URL)
		}
		id, born := text(rec.Data, "id"), text(rec.Data, "birthDate")
		if id == "" || born == "" {
			continue
		}
		if hasID(rec.Data) {
			join("id", id, born, rec.Data["identifier"])
		} else if hasName(rec.Data) {
			join("name", id, born, rec.Data["name"])
		}
	}
	for i := range first {
		first[i] = root(i)
	}
	return first
}

// hasID says whether at least one ID was filled in.
func hasID(d map[string]any) bool {
	for _, id := range objects(d, "identifier") {
		if strings.TrimSpace(text(id, "value")) != "" {
			return true
		}
	}
	return false
}

// hasName says whether any part of a name was filled in. A newborn may have none yet.
func hasName(d map[string]any) bool {
	for _, n := range objects(d, "name") {
		words := text(n, "family") + text(n, "text")
		given, _ := n["given"].([]any)
		for _, g := range given {
			s, _ := g.(string)
			words += s
		}
		if strings.TrimSpace(words) != "" {
			return true
		}
	}
	return false
}
