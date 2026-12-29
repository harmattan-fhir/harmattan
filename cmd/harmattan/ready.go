package main

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/ready"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/packs"
)

// readiness compares saved reports with what Nigeria asks of health software.
func readiness(pack *rules.Pack, fhir rules.Set, args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("ready")
	asJSON, html, asOf := fs.Bool("json", false, ""), fs.String("html", "", ""), fs.String("as-of", time.Now().Format(time.DateOnly), "")
	paths, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if _, err := time.Parse(time.DateOnly, *asOf); err != nil {
		return stop(errs, errors.New("write --as-of as year-month-day, such as 2026-12-28"))
	}
	files := make([][]byte, len(paths))
	for i, p := range paths {
		if files[i], err = small(p, 256<<20); err != nil {
			return stop(errs, err)
		}
	}
	list, err := ready.Load(packs.Requirements)
	if err != nil {
		return stop(errs, err)
	}
	r, err := ready.Judge(list, pack, fhir, version, *asOf, files...)
	if bad := (*ready.FileError)(nil); errors.As(err, &bad) {
		return stop(errs, fmt.Errorf("%s: %w", intake.Clean(paths[bad.At]), bad.Err))
	}
	if err != nil {
		return stop(errs, err)
	}
	if *html != "" {
		if err := save(*html, r); err != nil {
			return stop(errs, err)
		}
		fmt.Fprintf(errs, "Report saved to %s\n", intake.Clean(*html))
	}
	if !*asJSON {
		r.Text(out, s)
	} else if r.JSON(out) != nil {
		return unable
	}
	return r.Code()
}
