// Package standard checks records against the FHIR health standard and any guide they name.
// It hides the library that does the work, so that library can be replaced.
package standard

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gofhir/fhirpath"
	"github.com/gofhir/validator/v2/pkg/issue"
	"github.com/gofhir/validator/v2/pkg/logger"
	"github.com/gofhir/validator/v2/pkg/validator"
)

// Issue is one fault. It never holds a value from the record: the library's own messages do, so
// they stop here. Path and Detail name parts of the record and rules of the standard only.
type Issue struct {
	Code   string // a rule in packs/fhir/rules.json
	Path   string // where, such as Bundle.entry[2].resource.name[0]
	Hidden string // the whole path when Path leaves out a name the sender made up; never show it
	Part   string // for a missing part: its path without positions, such as Patient.name.given
	Detail string
	Want   string // for a link that may point to a patient: the profile the guide demands of them
}

// Checker is ready to check any number of documents, several at once.
type Checker struct {
	v      *validator.Validator
	limit  time.Duration
	guided map[string]string // the kind of record each guide profile is for, by address
	names  names
}

// Guide is one guide's definitions, as gzipped JSON.
type Guide struct {
	Name, Version string
	Defs          []byte
}

// New loads the standard and the guides. It uses no network.
func New(guides ...Guide) (*Checker, error) {
	c := &Checker{limit: 2 * time.Minute, guided: map[string]string{}}
	// Our guides ask for no other package. If one ever did, the library would look in the home folder, where any
	// program could leave a package that changes answers. So it is given a folder that can't exist.
	with := []validator.Option{validator.WithVersion("4.0.1"), validator.WithPackagePath(filepath.Join(os.DevNull, "none"))}
	for _, g := range guides {
		z, err := gzip.NewReader(bytes.NewReader(g.Defs))
		if err != nil {
			return nil, fmt.Errorf("read the guide %s: %w", g.Name, err)
		}
		var defs []json.RawMessage
		if err := json.NewDecoder(z).Decode(&defs); err != nil {
			return nil, fmt.Errorf("read the guide %s: %w", g.Name, err)
		}
		res := make([][]byte, len(defs))
		for i, d := range defs {
			res[i] = d
			var p struct{ ResourceType, Kind, Type, URL string }
			if err := json.Unmarshal(d, &p); err != nil {
				return nil, fmt.Errorf("read the guide %s: %w", g.Name, err)
			}
			if p.ResourceType == "StructureDefinition" && p.Kind == "resource" {
				c.guided[p.URL] = p.Type
			}
		}
		with = append(with, validator.WithConformancePackage(g.Name, g.Version, res))
	}
	logger.Default().SetOutput(io.Discard) // its log lines may quote records
	var err error
	if c.v, err = validator.New(with...); err != nil {
		return nil, fmt.Errorf("load the FHIR standard: %w", err)
	}
	c.names = readNames(c.v.Registry())
	return c, nil
}

// Guided reports whether a national guide held here has a profile at this address for this kind of record.
func (c *Checker) Guided(profile, kind string) bool { return kind != "" && c.guided[profile] == kind }

// Kind reports whether the standard has a kind of record with this name.
func (c *Checker) Kind(name string) bool { return c.names.kinds[name] }

// Fields knows every field in the standard, so a rule that names one that does not exist can be refused.
func (c *Checker) Fields() fhirpath.Model { return c.v.Registry().FHIRPathModel() }

// Check returns every fault in one JSON document, which may be a bundle.
func (c *Checker) Check(ctx context.Context, raw []byte) (found []Issue) {
	defer func() {
		if recover() != nil { // a fault in the library must never look like a pass
			found = append(found, Issue{Code: "FHIR-011"})
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, c.limit)
	defer cancel()
	res, err := c.v.Validate(ctx, raw)
	if err != nil || ctx.Err() != nil {
		return []Issue{{Code: "FHIR-011"}}
	}
	seen := map[Issue]bool{}
	keep := func(i Issue) {
		if !seen[i] {
			seen[i] = true
			found = append(found, i)
		}
	}
	for _, is := range res.Issues {
		code := codeFor(is)
		if code == "" {
			continue
		}
		out := Issue{Code: code}
		if len(is.Expression) > 0 {
			out.Path, out.Hidden = c.names.safe(is.Expression[0])
		}
		switch code {
		case "FHIR-002", "FHIR-003":
			if m := quoted.FindStringSubmatch(is.Diagnostics); m != nil {
				if p, hidden := c.names.safe(m[1]); p != "" {
					out.Path, out.Hidden = p, hidden
				}
			}
			if is.MessageID == "CARDINALITY_MIN" {
				out.Part = position.ReplaceAllString(out.Path, "")
			}
		case "FHIR-007":
			if is.MessageID == "REFERENCE_TARGET_PROFILE" {
				out.Detail = "the record it points to does not meet the guide"
				// The link comes first in the message and is the record's own text, so read from the end.
				if _, choices, ok := lastCut(is.Diagnostics, " among choices: "); ok {
					for want := range strings.SplitSeq(choices, ", ") {
						if c.Guided(want, "Patient") {
							out.Want = want
							break
						}
					}
				}
			}
		case "FHIR-006":
			if key := ruleKey.FindString(is.Diagnostics); key != "" {
				out.Detail = "rule " + key
			}
		}
		if code == "FHIR-012" && strings.Contains(out.Path, ".meta.tag") {
			continue // tags are free labels
		}
		keep(out)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) == nil {
		x := extra{knows: c.holds, safe: c.names.safe, moved: map[string]string{}}
		x.object("", doc)
		x.renamed(found)
		slices.SortStableFunc(x.found, func(a, b Issue) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Code, b.Code)) })
		for _, i := range x.found {
			if i.Code != "FHIR-012" || !strings.Contains(i.Path, ".meta.tag") {
				keep(i)
			}
		}
	}
	return found
}

// holds reports whether the whole of a code list is here, so that every code in it was checked.
func (c *Checker) holds(system string) bool {
	cs := c.v.TerminologyRegistry().GetCodeSystem(system)
	return cs != nil && cs.Content == "complete" && len(cs.Concept) > 0
}

func lastCut(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

var (
	quoted   = regexp.MustCompile(`'([A-Z][A-Za-z0-9_.:\[\]-]*)'`)
	ruleKey  = regexp.MustCompile(`\b[a-z]{2,8}-[0-9]{1,3}[a-z]?\b`)
	position = regexp.MustCompile(`\[[0-9]+\]`)
)

// unable lists the messages that mean "I could not tell". None of them may count as a pass.
var unable = map[string]bool{
	"PROFILE_NOT_FOUND": true, "PROFILE_SNAPSHOT_FAILED": true, "PROFILE_DIFFERENTIAL_IGNORED": true,
	"HOLDER_PROFILE_NOT_FOUND": true, "TYPE_PROFILE_NOT_FOUND": true,
	"BINDING_UNRESOLVED": true, "BINDING_VALUESET_NOT_FOUND": true,
	"SLICING_CANNOT_BE_EVALUATED": true, "SLICING_MEMBERSHIP_UNKNOWN": true,
	"CONSTRAINT_COMPILE_ERROR": true, "CONSTRAINT_EVAL_ERROR": true,
}

// local lists the messages about code lists and extra fields that the standard lets anyone define.
var local = map[string]bool{
	"BINDING_CANNOT_VALIDATE": true, "BINDING_EXTENSIBLE_UNKNOWN_SYSTEM": true,
	"CODESYSTEM_NOT_FOUND": true, "CODESYSTEM_NO_CODES": true, "CODESYSTEM_VERSION_NOT_FOUND": true,
	"CODESYSTEM_EXAMPLE_CONTENT": true, "CODE_NOT_IN_PARTIAL_CODESYSTEM": true, "EXTENSION_UNKNOWN": true,
}

// codeFor names our rule for a message, or "" for advice that the standard does not insist on.
func codeFor(is issue.Issue) string {
	id := is.MessageID
	if unable[id] {
		return "FHIR-010"
	}
	if id == "BINDING_DISPLAY_MISMATCH" {
		return "FHIR-013" // the wrong name on a code can mean the wrong vaccine
	}
	if is.Severity != issue.SeverityError && is.Severity != issue.SeverityFatal {
		if local[id] {
			return "FHIR-012"
		}
		return ""
	}
	switch id {
	case "CARDINALITY_MIN", "SLICING_CARDINALITY_MIN":
		return "FHIR-002"
	case "CARDINALITY_MAX", "SLICING_CARDINALITY_MAX":
		return "FHIR-003"
	}
	family, _, _ := strings.Cut(id, "_")
	switch family {
	case "TYPE", "UCUM":
		return "FHIR-004"
	case "BINDING", "CODE", "CODING", "CODESYSTEM":
		return "FHIR-005"
	case "CONSTRAINT":
		return "FHIR-006"
	case "REFERENCE", "BUNDLE":
		return "FHIR-007"
	case "EXTENSION", "MODIFIER":
		return "FHIR-008"
	case "PROFILE", "HOLDER", "SLICING", "FIXED", "PATTERN":
		return "FHIR-009"
	}
	return "FHIR-001"
}
