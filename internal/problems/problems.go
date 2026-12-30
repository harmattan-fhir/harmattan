// Package problems lists every finding with its file and lines, ready for the tools developers use.
package problems

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Problem is one finding and where it is. Path is its place inside the document.
type Problem struct {
	rules.Finding
	Doc  int
	Of   int    // which result it belongs to
	File string // from the current folder, with forward slashes
	Path string
	Spot intake.Spot
}

// List is the problems to show. Left counts those that did not fit.
type List struct {
	All     []Problem
	Left    int
	Outside bool // a file is not under the current folder
}

// Find lists the problems, at most `most` of them. When some are left out, the worst are kept.
func Find(r report.Report, b intake.Batch, most int) List {
	var l List
	for i, res := range r.Results {
		for _, f := range res.Findings {
			at := f.At
			if at == "" {
				at = f.Where
				if at == res.Kind {
					at = ""
				}
				at = strings.TrimPrefix(at, res.Kind+".")
			}
			l.All = append(l.All, Problem{Finding: f, Doc: res.Doc, Of: i, Path: strings.Trim(res.Base+"."+at, ".")})
		}
	}
	if l.Left = max(0, len(l.All)-most); l.Left > 0 {
		slices.SortStableFunc(l.All, func(a, b Problem) int { return worst(a.Answer) - worst(b.Answer) })
		l.All = l.All[:most]
	}
	files := addresses(b.Docs, &l.Outside)
	byDoc := map[int][]int{}
	for i := range l.All {
		p := &l.All[i]
		p.File = files[p.Doc]
		byDoc[p.Doc] = append(byDoc[p.Doc], i)
	}
	for doc, list := range byDoc { // each document is read once
		paths := make([]string, len(list))
		for j, i := range list {
			if paths[j] = l.All[i].Hidden; paths[j] == "" {
				paths[j] = l.All[i].Path
			}
		}
		for j, s := range b.Docs[doc].Locate(paths) {
			l.All[list[j]].Spot = s
		}
	}
	return l
}

func worst(a rules.Answer) int {
	return slices.Index([]rules.Answer{rules.Reject, rules.NotChecked, rules.Flag}, a)
}

// Address is the file written as a web address, as SARIF wants it.
func (p Problem) Address() string { return (&url.URL{Path: p.File}).String() }

// Level never makes "not checked" look like less than a problem: it is not a pass.
func Level(a rules.Answer) string {
	if a == rules.Flag {
		return "warning"
	}
	return "error"
}

// Message says what is wrong and how to fix it. It never quotes the record.
func (p Problem) Message() string {
	s := p.Title + "."
	if p.Answer == rules.NotChecked {
		s = "Not checked. " + s
	}
	if p.Detail != "" {
		s += " " + strings.ToUpper(p.Detail[:1]) + strings.TrimSuffix(p.Detail[1:], ".") + "."
	}
	return s + " Fix: " + p.Fix
}

// addresses writes each file's path from the current folder, which should be the project's.
func addresses(docs []intake.Doc, outside *bool) []string {
	here, _ := filepath.Abs(".")
	out := make([]string, len(docs))
	for i, d := range docs {
		name := d.Name
		if d.Path != "" {
			full, err := filepath.Abs(d.Path)
			rel, err2 := filepath.Rel(here, full)
			if err == nil && err2 == nil && filepath.IsLocal(rel) {
				name = rel
			} else {
				*outside = true // keep the short name: a full path would tell readers about this computer
				name = filepath.Base(d.Path)
			}
		}
		out[i] = filepath.ToSlash(name)
	}
	return out
}
