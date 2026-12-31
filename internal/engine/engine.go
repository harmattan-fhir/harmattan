// Package engine joins the two checks. A record is accepted only when both agree.
package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/layer"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/standard"
	"github.com/harmattan-fhir/harmattan/packs"
)

// Standard checks one document against the health standard.
type Standard interface {
	Check(ctx context.Context, raw []byte) []standard.Issue
	Guided(profile, kind string) bool
	Kind(name string) bool
}

// Engine holds the loaded rules and standard. It is safe to use from several places at once.
type Engine struct {
	Pack     *rules.Pack
	Standard Standard
	fhir     rules.Set
}

// Load prepares everything that ships inside the program, with any programme or state packs on top.
func Load(layers ...layer.Layer) (*Engine, error) {
	p, fhir, err := Rules()
	if err != nil {
		return nil, err
	}
	var guides []standard.Guide
	for _, g := range p.Guides {
		defs, ok := packs.Guides[g.Name+" "+g.Version]
		if !ok {
			return nil, fmt.Errorf("the rules were written for %s %s, which this program does not hold", g.Name, g.Version)
		}
		guides = append(guides, standard.Guide{Name: g.Name, Version: g.Version, Defs: defs})
	}
	s, err := standard.New(guides...)
	if err != nil {
		return nil, err
	}
	if len(layers) > 0 {
		if p, err = layer.Apply(p, layers, s.Fields()); err != nil {
			return nil, err
		}
	}
	return &Engine{Pack: p, Standard: s, fhir: fhir}, nil
}

// FHIR lists the rules of the standard check.
func (e *Engine) FHIR() rules.Set { return e.fhir }

// Rules loads only the built-in descriptions, which is quick.
func Rules() (*rules.Pack, rules.Set, error) {
	p, err := rules.Load(packs.NGReference, packs.NGWards, packs.NGRules, packs.Immunisation, packs.Medicines, packs.Insurance, packs.Codes)
	if err != nil {
		return nil, rules.Set{}, err
	}
	fhir, err := rules.LoadSet(packs.FHIRRules)
	return p, fhir, err
}

var entryPath = regexp.MustCompile(`^Bundle\.entry\[([0-9]+)\]\.resource(\.|$)`)

var insidePath = regexp.MustCompile(`^([A-Za-z]+)\.contained\[([0-9]{1,7})\](\.|$)`)

// Check answers for every record in the batch.
func (e *Engine) Check(ctx context.Context, b intake.Batch, now time.Time) []rules.Result {
	results := e.Pack.Check(b.Records, now)
	for i, p := range b.Places {
		results[i].Doc, results[i].Base = p.Doc, p.At
	}
	for i := range results {
		if !e.Standard.Kind(results[i].Kind) {
			results[i].Kind = "" // the sender's own word, which could be anything
		}
		if b.Records[i].Parent == "" {
			if results[i].Guide = e.guided(b.Records[i].Data); results[i].Guide != "" && results[i].Kind != "Bundle" {
				// A bundle inside a bundle keeps it: the Nigerian rules did not read the records it holds.
				results[i].Drop("NG-KIND-001") // the guide it names is the Nigerian rule for it
			}
		}
	}
	issues := make([][]standard.Issue, len(b.Docs))
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(runtime.GOMAXPROCS(0), max(len(b.Docs), 1)) {
		wg.Go(func() {
			for i := range next {
				issues[i] = e.Standard.Check(ctx, b.Docs[i].Raw)
			}
		})
	}
	for i := range b.Docs {
		next <- i
	}
	close(next)
	wg.Wait()
	type demand struct {
		patient int
		profile string
	}
	met := map[demand]string{} // what stops each patient from meeting what a link demands, or ""
	for i, doc := range b.Docs {
		var own *rules.Result // the bundle itself: its faults, or the national guide it names
		if doc.Bundle {
			if g := e.guidedBundle(doc.Raw); g != "" {
				own = &rules.Result{Record: doc.Name, Kind: "Bundle", Answer: rules.Accept, Findings: []rules.Finding{}, Guide: g, Doc: i}
			}
		}
		lines(doc, issues[i])
		for _, is := range issues[i] {
			to := doc.First
			if doc.Bundle {
				to = -1
				if m := entryPath.FindStringSubmatch(is.Path); m != nil {
					if n, err := strconv.Atoi(m[1]); err == nil && n < len(doc.Entries) {
						to = doc.Entries[n]
						is.Path = strings.TrimPrefix(results[to].Kind+"."+is.Path[len(m[0]):], ".")
						is.Path = strings.TrimSuffix(is.Path, ".")
						is.Part = strings.Replace(is.Part, "Bundle.entry.resource", results[to].Kind, 1)
					}
				}
			}
			tell := func(r *rules.Result) {
				r.Add(e.fhir.Get(is.Code), is.Path, is.Detail)
				r.Findings[len(r.Findings)-1].Hidden = is.Hidden
			}
			if to < 0 {
				if own == nil {
					own = &rules.Result{Record: doc.Name, Kind: "Bundle", Answer: rules.Accept, Findings: []rules.Finding{}, Doc: i}
				}
				tell(own)
				continue
			}
			// A patient or dose held inside another record answers for its own faults.
			if m := insidePath.FindStringSubmatch(is.Path); m != nil {
				n, _ := strconv.Atoi(m[2])
				name := fmt.Sprintf("%s, inside %d", b.Records[to].Name, n+1)
				for i := to + 1; i < len(b.Records) && b.Records[i].Parent == b.Records[to].Name; i++ {
					if b.Records[i].Name == name {
						to = i
						is.Path = strings.TrimSuffix(results[i].Kind+"."+is.Path[len(m[0]):], ".")
						is.Part = strings.Replace(is.Part, m[1]+".contained", results[i].Kind, 1)
						break
					}
				}
			}
			if is.Want != "" {
				if at := linked(b.Records, doc, to, is.Path); at >= 0 {
					d := demand{at, is.Want}
					lacks, done := met[d]
					if !done {
						lacks = e.lacks(ctx, b.Records, doc, at, is.Want, &results[at])
						met[d] = lacks
					}
					if lacks == "" {
						continue // the patient's own flag already says it
					}
					is.Detail += ". Look at its " + lacks
				}
			}
			if r := &results[to]; !e.excused(r, is) {
				tell(r)
			}
		}
		if own != nil {
			results = append(results, *own)
		}
	}
	return results
}

// lines says on which line each name we may not repeat was written, so its fault can still be found.
func lines(doc intake.Doc, issues []standard.Issue) {
	var at []int
	var paths []string
	for i, is := range issues {
		if is.Hidden != "" {
			_, path, _ := strings.Cut(is.Hidden, ".") // the first step is the kind of record
			at, paths = append(at, i), append(paths, path)
		}
	}
	if len(paths) == 0 {
		return
	}
	for n, spot := range doc.Locate(paths) {
		is := &issues[at[n]]
		say := fmt.Sprintf("a name that is not in the standard, on line %d", spot.Line)
		if is.Detail != "" {
			say = is.Detail + ", under " + say
		}
		is.Detail, is.Hidden = say, paths[n]
	}
}

// guidedBundle is guided for a whole document.
func (e *Engine) guidedBundle(raw []byte) string {
	var d struct {
		ResourceType string `json:"resourceType"`
		Meta         struct {
			Profile []any `json:"profile"`
		} `json:"meta"`
	}
	if json.Unmarshal(raw, &d) != nil {
		return "" // the standard check says what is wrong with it
	}
	return e.guided(map[string]any{"resourceType": d.ResourceType, "meta": map[string]any{"profile": d.Meta.Profile}})
}

// guided gives the first national profile a record names for its own kind, if we hold one.
func (e *Engine) guided(d map[string]any) string {
	kind, _ := d["resourceType"].(string)
	meta, _ := d["meta"].(map[string]any)
	named, _ := meta["profile"].([]any)
	for _, x := range named {
		if p, _ := x.(string); e.Standard.Guided(p, kind) {
			return p
		}
	}
	return ""
}

// linked finds the one patient a link points to, held in the same document. It gives -1 when unsure.
func linked(all []rules.Record, doc intake.Doc, from int, path string) int {
	ref := linkAt(all[from].Data, path)
	if ref == "" {
		return -1
	}
	at := -1
	match := func(i int, yes bool) bool {
		if !yes || all[i].Data["resourceType"] != "Patient" {
			return true
		}
		if at >= 0 {
			return false // two patients answer to this link
		}
		at = i
		return true
	}
	if inside, ok := strings.CutPrefix(ref, "#"); ok {
		for i := from + 1; i < len(all) && all[i].Parent == all[from].Name; i++ {
			if !match(i, inside != "" && all[i].Data["id"] == inside) {
				return -1
			}
		}
		return at
	}
	for _, i := range doc.Entries {
		if !match(i, answers(all[i], ref)) {
			return -1
		}
	}
	return at
}

// answers reports whether a link means this record.
func answers(r rules.Record, ref string) bool {
	kind, _ := r.Data["resourceType"].(string)
	id, _ := r.Data["id"].(string)
	return r.URL == ref || (id != "" && ref == kind+"/"+id)
}

// linkAt gives the link at a place such as Appointment.participant[1].actor, or "".
func linkAt(record map[string]any, path string) string {
	var here any = record
	steps := strings.Split(path, ".")
	for _, step := range steps[1:] {
		name, rest, many := strings.Cut(step, "[")
		m, _ := here.(map[string]any)
		here = m[name]
		if many {
			list, _ := here.([]any)
			n, err := strconv.Atoi(strings.TrimSuffix(rest, "]"))
			if err != nil || n < 0 || n >= len(list) {
				return ""
			}
			here = list[n]
		}
	}
	m, _ := here.(map[string]any)
	ref, _ := m["reference"].(string)
	return ref
}

// lacks names the first part that keeps a patient from what the guide demands, or "" when every part missing
// is one we already flag. When in doubt it names the patient, and the link stays rejected.
func (e *Engine) lacks(ctx context.Context, all []rules.Record, doc intake.Doc, at int, want string, r *rules.Result) string {
	as := maps.Clone(all[at].Data)
	meta, _ := as["meta"].(map[string]any)
	if meta = maps.Clone(meta); meta == nil {
		meta = map[string]any{}
	}
	meta["profile"] = []any{want}
	as["meta"] = meta
	entry := func(url string, data map[string]any) map[string]any {
		x := map[string]any{"resource": data}
		if url != "" {
			x["fullUrl"] = url
		}
		return x
	}
	// The patient's own links, such as to a clinic, are judged too, so what they point to comes along.
	entries := []any{entry(all[at].URL, as)}
	to := links(as, nil)
	if len(to) > 20 {
		return "Patient" // no ordinary patient has so many, and each costs a search
	}
	added := map[int]bool{at: true} // two links may name one record in two ways
	for _, ref := range to {
		for _, i := range doc.Entries {
			if added[i] && answers(all[i], ref) {
				break
			}
			if answers(all[i], ref) {
				added[i] = true
				entries = append(entries, entry(all[i].URL, all[i].Data))
				break
			}
		}
	}
	raw, err := json.Marshal(map[string]any{"resourceType": "Bundle", "type": "collection", "entry": entries})
	if err != nil {
		return "Patient"
	}
	some := false
	for _, is := range e.Standard.Check(ctx, raw) {
		if is.Code == "FHIR-011" {
			return "Patient"
		}
		path, mine := strings.CutPrefix(is.Path, "Bundle.entry[0].resource")
		if !mine || (path != "" && path[0] != '.') || e.fhir.Get(is.Code).Answer == rules.Flag {
			continue
		}
		is.Part = strings.Replace(is.Part, "Bundle.entry.resource", "Patient", 1)
		if !e.excused(r, is) {
			return "Patient" + path
		}
		some = true
	}
	if !some {
		return "Patient"
	}
	return ""
}

// links gathers every link in a record.
func links(v any, found []string) []string {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if ref, ok := x.(string); ok && k == "reference" && !slices.Contains(found, ref) {
				found = append(found, ref)
			} else {
				found = links(x, found)
			}
		}
	case []any:
		for _, x := range v {
			found = links(x, found)
		}
	}
	return found
}

// excused reports whether a Nigerian rule already speaks for a part that only the draft guide demands.
func (e *Engine) excused(r *rules.Result, is standard.Issue) bool {
	if is.Part == "" {
		return false
	}
	for _, x := range e.Pack.Exceptions.List {
		if is.Part != x.Kind+"."+x.Part {
			continue
		}
		for i, f := range r.Findings {
			if slices.Contains(x.Rules, f.Code) {
				r.Findings[i].Detail = "Nigeria's draft guide would refuse this record; the FHIR standard allows it."
				return true
			}
		}
	}
	return false
}
