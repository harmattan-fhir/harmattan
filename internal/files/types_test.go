package files

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gofhir/validator/v2/pkg/registry"
	"github.com/gofhir/validator/v2/pkg/validator"
)

// TestTypesMatchTheStandard rebuilds r4.txt from the standard itself. To write it again after a library
// update, run the test with HARMATTAN_WRITE=1.
func TestTypesMatchTheStandard(t *testing.T) {
	v, err := validator.New(validator.WithVersion("4.0.1"), validator.WithPackagePath(os.DevNull+"/none"))
	if err != nil {
		t.Fatal(err)
	}
	r, lines := v.Registry(), map[string][]string{}
	for _, u := range r.AllURLs() {
		sd := r.GetByURL(u)
		if sd == nil || sd.Snapshot == nil || sd.Derivation == "constraint" || (sd.Kind != "resource" && sd.Kind != "complex-type") {
			continue
		}
		for i, e := range sd.Snapshot.Element {
			at := strings.LastIndex(e.Path, ".")
			if at < 0 {
				continue
			}
			def, name := e.Path[:at], e.Path[at+1:]
			kinds := []string{}
			for j := range e.Type {
				kinds = append(kinds, registry.FHIRTypeOf(&e.Type[j]))
			}
			if e.ContentReference != nil {
				kinds = []string{"@" + (*e.ContentReference)[strings.LastIndex(*e.ContentReference, "#")+1:]}
			} else if i+1 < len(sd.Snapshot.Element) && strings.HasPrefix(sd.Snapshot.Element[i+1].Path, e.Path+".") {
				kinds = []string{"@" + e.Path}
			}
			s := name + ":" + strings.Join(kinds, ",")
			if e.Repeats() {
				s += "*"
			}
			if !slices.Contains(lines[def], s) {
				lines[def] = append(lines[def], s)
			}
		}
	}
	var out strings.Builder
	defs := make([]string, 0, len(lines))
	for d := range lines {
		defs = append(defs, d)
	}
	slices.Sort(defs)
	for _, d := range defs {
		fmt.Fprintf(&out, "%s %s\n", d, strings.Join(lines[d], " "))
	}
	if os.Getenv("HARMATTAN_WRITE") != "" {
		if err := os.WriteFile("r4.txt", []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if out.String() != r4 {
		t.Error("r4.txt differs from the standard")
	}
}
