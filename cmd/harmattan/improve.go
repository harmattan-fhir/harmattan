package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/feedback"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/usage"
)

// count keeps local usage counts, and says so the first time.
func count(errs io.Writer, command string, e *engine.Engine, results []rules.Result, took time.Duration) {
	if usage.Open().Add(command, version, e.Pack, results, took, time.Now()) {
		fmt.Fprintln(errs, "Harmattan counts which rules speak, on this machine only. Nothing is sent. See it with harmattan improve; stop it with harmattan improve off.")
	}
}

// improve shows everything that is kept, clears it, or turns it off or on.
func improve(args []string, out, errs io.Writer) int {
	fs := flags("improve")
	asJSON := fs.Bool("json", false, "")
	rest, err := parse(fs, args)
	do := "show"
	if len(rest) == 1 {
		do = rest[0]
	}
	if err != nil {
		return stop(errs, err)
	}
	if len(rest) > 1 || !slices.Contains([]string{"show", "clear", "off", "on"}, do) {
		return stop(errs, errors.New("use harmattan improve, with show, clear, off or on"))
	}
	s := usage.Open()
	say := map[string]string{"clear": "Every count is gone.", "off": "Counting is off, and every count is gone.", "on": "Counting is on. It stays on this machine."}[do]
	switch do {
	case "clear":
		err = s.Clear()
	case "off":
		err = s.Switch(true)
	case "on":
		err = s.Switch(false)
	}
	if err != nil {
		return stop(errs, err)
	}
	if say != "" {
		fmt.Fprintln(out, say)
		return passed
	}
	c, err := s.Read()
	if err != nil {
		return stop(errs, err)
	}
	if *asJSON {
		e := json.NewEncoder(out)
		e.SetIndent("", " ")
		if e.Encode(c) != nil {
			return unable
		}
		return passed
	}
	switch {
	case s.Path() == "":
		fmt.Fprintln(out, "No usage counts are kept here.")
		return passed
	case c.Off:
		fmt.Fprintln(out, "Counting is off, and nothing is kept.")
		return passed
	case c.Since == "":
		fmt.Fprintln(out, "Nothing has been counted yet.")
		return passed
	}
	fmt.Fprintf(out, "Counted on this machine since %s. Nothing is sent. This is everything kept:\n", intake.Clean(c.Since))
	group := func(title string, m map[string]int) {
		fmt.Fprintf(out, "\n%s\n", title)
		for _, k := range slices.Sorted(maps.Keys(m)) {
			fmt.Fprintf(out, "  %-20s %d\n", strings.ReplaceAll(intake.Clean(k), "_", " "), m[k])
		}
	}
	group("Runs", c.Runs)
	group("Records", c.Records)
	flat := map[string]int{}
	for code, m := range c.Rules {
		for a, n := range m {
			flat[code+" "+a] = n
		}
	}
	group("Rules that spoke", flat)
	group("Time taken", c.Time)
	group("Harmattan versions", c.Versions)
	fmt.Fprintf(out, "\nKept in %s\nharmattan improve clear removes it. harmattan improve off stops it.\n", intake.Clean(s.Path()))
	return passed
}

// wrongNext is the second step of a write-up.
func wrongNext(code string) string {
	next := "Then: harmattan wrong " + code + " --example example.json --expect accept --because \"why it is wrong\""
	if e, err := loadOnce(); err == nil {
		if r, ok := e.Pack.Find(code); ok && r.From != "" {
			next += "\nAdd the same --pack to each command, because this rule comes from a rule pack."
		}
	}
	return next
}

// wrongRule writes up a rule that looks wrong. The person reads it and sends it themself.
func wrongRule(args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("wrong")
	start, file := fs.Bool("start", false, ""), fs.String("example", "", "")
	expect, because := fs.String("expect", "", ""), fs.String("because", "", "")
	saveAs, asOf := fs.String("save", "", ""), fs.String("as-of", "", "")
	rest, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if len(rest) != 1 || !*start && *file == "" {
		code := "NG-PHONE-001"
		if len(rest) == 1 {
			code = strings.ToUpper(intake.Clean(rest[0]))
		}
		return stop(errs, fmt.Errorf("first get an invented example to change: harmattan wrong %s --start > example.json\n%s", code, wrongNext(code)))
	}
	now := time.Now()
	if *asOf != "" {
		day, err := time.Parse(time.DateOnly, *asOf)
		if err != nil {
			return stop(errs, errors.New("write --as-of as year-month-day, such as 2026-12-28"))
		}
		now = day.Add(12 * time.Hour)
	}
	e, err := load(errs, s)
	if err != nil {
		return stop(errs, err)
	}
	if *start {
		doc, err := feedback.Start(e, rest[0])
		if err != nil {
			return stop(errs, err)
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if enc.Encode(doc) != nil {
			return unable
		}
		fmt.Fprintln(errs, "This is an invented example. Save it as example.json and change it until it shows the problem.\n"+wrongNext(strings.ToUpper(intake.Clean(rest[0]))))
		return passed
	}
	f, err := os.Open(*file)
	if err != nil {
		return stop(errs, fmt.Errorf("cannot open %s", intake.Clean(*file)))
	}
	raw, err := io.ReadAll(io.LimitReader(f, feedback.MostExample+1))
	_ = f.Close()
	if err != nil {
		return stop(errs, fmt.Errorf("cannot read %s", intake.Clean(*file)))
	}
	r, err := feedback.Write(context.Background(), version, e, feedback.Input{Code: rest[0], Expect: *expect, Because: *because, Example: raw}, now)
	if err != nil {
		return stop(errs, err)
	}
	if !r.Spoke && rules.Answer(*expect) == r.Got {
		fmt.Fprintln(errs, "This rule did not speak, and the answer is the one you expected. Check that the example shows the problem.")
	}
	where := "Then paste it into this GitHub form: " + r.Form
	if r.Form == "" {
		where = "Then send it to whoever gave you this rule pack. Harmattan did not write this rule."
	}
	fmt.Fprintln(errs, "Nothing was sent. Read the report first, because anyone can see it once you post it.\n"+where)
	if *saveAs == "" {
		fmt.Fprint(out, r.Text)
		return passed
	}
	to, err := create(*saveAs)
	if err != nil {
		return stop(errs, err)
	}
	if _, err := io.WriteString(to, r.Text); errors.Join(err, to.Close()) != nil {
		return stop(errs, fmt.Errorf("cannot write %s", intake.Clean(*saveAs)))
	}
	fmt.Fprintf(errs, "Saved to %s\n", intake.Clean(*saveAs))
	return passed
}
