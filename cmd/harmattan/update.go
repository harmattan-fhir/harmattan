package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/harmattan-fhir/harmattan/internal/mark"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/update"
)

// updateSelf is the only command that looks for a newer Harmattan. Nothing else ever does.
func updateSelf(args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("update")
	check, back, from := fs.Bool("check", false, ""), fs.Bool("back", false, ""), fs.String("from", "", "")
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 || *back && (*check || *from != "") {
		return stop(errs, errors.New("use harmattan update, with --check, --back or --from folder"))
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return stop(errs, errors.New("cannot find this program on the disk"))
	}
	c := update.Copy{Exe: exe, Version: version, System: runtime.GOOS, CPU: runtime.GOARCH, Releases: update.Releases, From: *from, Out: out}
	if bool(style(os.Stderr)) && os.Getenv("CI") == "" && mark.Fits(os.Stderr) {
		c.Watch = func(r io.Reader, version string, total int64) (io.Reader, func(bool)) {
			return mark.Watch(os.Stderr, version, r, total)
		}
	}
	if at := os.Getenv("HARMATTAN_FROM"); at != "" {
		c.Releases = at
	}
	switch {
	case *back:
		err = c.Back()
	case *check:
		next, err := c.Newer()
		if err != nil {
			return stop(errs, err)
		}
		if next == "" {
			fmt.Fprintf(out, "%s %s is up to date.\n", s.Good(s.Sign("✓", "ok")), version)
			return passed
		}
		fmt.Fprintf(out, "Harmattan %s is out. This copy is %s.\nRun %s\n", s.Bold(next), version, s.Name("harmattan update"))
		return problems
	default:
		err = c.Update()
	}
	if err != nil {
		return stop(errs, err)
	}
	return passed
}
