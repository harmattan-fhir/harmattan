// Package engine joins the two checks. A record is accepted only when both agree.
package engine

import (
	"bytes"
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
			if results[i].Guide = e.guided(b.Records[i].Data); results[i].Guide != "" {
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
	met := map[int]bool{} // patients already compared with what a link demands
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
			if is.Want != "" && is.Path == "Immunization.patient" {
				if at := linked(b.Records, doc, to); at >= 0 {
					ok, done := met[at]
					if !done {
						ok = e.onlyExcused(ctx, b.Records[at].Data, is.Want, &results[at])
						met[at] = ok
					}
					if ok {
						continue // the patient's own flag already says it
					}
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

// linked finds the one patient a dose points to, held in the same document. It gives -1 when unsure.
func linked(all []rules.Record, doc intake.Doc, dose int) int {
	link, _ := all[dose].Data["patient"].(map[string]any)
	ref, _ := link["reference"].(string)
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
		for i := dose + 1; i < len(all) && all[i].Parent == all[dose].Name; i++ {
			if !match(i, inside != "" && all[i].Data["id"] == inside) {
				return -1
			}
		}
		return at
	}
	for _, i := range doc.Entries {
		id, _ := all[i].Data["id"].(string)
		if !match(i, all[i].URL == ref || (id != "" && ref == "Patient/"+id)) {
			return -1
		}
	}
	return at
}

// onlyExcused reports whether a patient misses what the guide demands only in ways we already flag.
// When in doubt it says no, and the link stays rejected.
func (e *Engine) onlyExcused(ctx context.Context, patient map[string]any, want string, r *rules.Result) bool {
	as := maps.Clone(patient)
	meta, _ := patient["meta"].(map[string]any)
	if meta = maps.Clone(meta); meta == nil {
		meta = map[string]any{}
	}
	meta["profile"] = []any{want}
	as["meta"] = meta
	raw, err := json.Marshal(as)
	if err != nil || bytes.Contains(raw, []byte(`"reference":`)) {
		return false // its own links cannot be followed from here
	}
	some := false
	for _, is := range e.Standard.Check(ctx, raw) {
		if e.fhir.Get(is.Code).Answer == rules.Flag {
			continue
		}
		if !e.excused(r, is) {
			return false
		}
		some = true
	}
	return some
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
