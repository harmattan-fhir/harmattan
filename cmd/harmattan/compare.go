package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/harmattan-fhir/harmattan/internal/diff"
	"github.com/harmattan-fhir/harmattan/internal/guides"
	"github.com/harmattan-fhir/harmattan/internal/intake"
)

// compareRuns shows what changed between two saved reports.
func compareRuns(args []string, out, errs io.Writer) int {
	fs := flags("compare")
	asJSON := fs.Bool("json", false, "")
	at, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if len(at) != 2 {
		return stop(errs, errors.New("give two reports saved with --json: harmattan compare before.json after.json"))
	}
	var raw [2][]byte
	for i, p := range at {
		if raw[i], err = small(p, 256<<20); err != nil {
			return stop(errs, err)
		}
	}
	r, err := diff.Compare(raw[0], raw[1])
	if err != nil {
		return stop(errs, err)
	}
	if !show(out, r, *asJSON, func() { r.Text(out, intake.Clean) }) {
		return unable
	}
	if r.Worse() {
		return problems
	}
	return passed
}

// compareGuides shows how two FHIR guides differ.
func compareGuides(args []string, out, errs io.Writer) int {
	fs := flags("guides")
	asJSON := fs.Bool("json", false, "")
	at, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if len(at) != 2 {
		return stop(errs, errors.New("give two guides: harmattan guides before.tgz after.tgz"))
	}
	var g [2]*guides.Guide
	for i, p := range at {
		if g[i], err = guides.Read(p); err != nil {
			return stop(errs, fmt.Errorf("%s: %s", intake.Clean(p), intake.Clean(err.Error())))
		}
	}
	r := guides.Compare(g[0], g[1])
	if r.Compared == 0 {
		return stop(errs, errors.New("the two guides have nothing in common to compare"))
	}
	if !show(out, r, *asJSON, func() { r.Text(out, intake.Clean) }) {
		return unable
	}
	if len(r.Changes)+len(r.Alone) > 0 {
		return problems
	}
	return passed
}

func show(out io.Writer, v any, asJSON bool, text func()) bool {
	if !asJSON {
		text()
		return true
	}
	e := json.NewEncoder(out)
	e.SetIndent("", " ")
	return e.Encode(v) == nil
}

func small(path string, most int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s", intake.Clean(path))
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil || int64(len(raw)) > most {
		return nil, fmt.Errorf("cannot read %s, or it is too large", intake.Clean(path))
	}
	return raw, nil
}
