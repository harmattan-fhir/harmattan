// Command harmattan tests health records against real Nigerian situations.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/agent"
	"github.com/harmattan-fhir/harmattan/internal/diff"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/issues"
	"github.com/harmattan-fhir/harmattan/internal/layer"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/mark"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/pipeline"
	"github.com/harmattan-fhir/harmattan/internal/privacy"
	listed "github.com/harmattan-fhir/harmattan/internal/problems"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
	"github.com/harmattan-fhir/harmattan/internal/sarif"
	"github.com/harmattan-fhir/harmattan/internal/shared"
	"github.com/harmattan-fhir/harmattan/internal/site"
	"github.com/harmattan-fhir/harmattan/internal/system"
	"github.com/harmattan-fhir/harmattan/internal/usage"
	"github.com/harmattan-fhir/harmattan/internal/web"
)

var version = "1.1.0-dev"

// Exit codes. "Could not check" is never mistaken for a pass.
const (
	passed   = 0
	problems = 1
	unable   = 2
)

func main() {
	defer func() { // Go would print the fault with its text, which could hold part of a record
		if p := recover(); p != nil {
			fmt.Fprintf(os.Stderr, "Harmattan broke (%T), so nothing was checked. Please report it, without the record.\n", p)
			os.Exit(unable)
		}
	}()
	if b, ok := debug.ReadBuildInfo(); ok {
		version = named(version, b.Main.Version)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

var (
	released = regexp.MustCompile(`^v(\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?)$`)
	between  = regexp.MustCompile(`\d{14}-[0-9a-f]{12}$`) // Go's name for a commit that is not a release
)

// named gives the version to show. A copy made by go install has no version set in the build, so Go's own record names its release.
func named(set, module string) string {
	if m := released.FindStringSubmatch(module); m != nil && strings.HasSuffix(set, "-dev") && !between.MatchString(module) {
		return m[1]
	}
	return set
}

func run(args []string, out, errs io.Writer) int {
	if i := slices.Index(args, "--no-color"); i >= 0 && !slices.Contains(args[:i], "--") {
		args = slices.Delete(slices.Clone(args), i, i+1)
		_ = os.Setenv("NO_COLOR", "1")
	}
	s := style(out)
	if len(args) > 0 && args[0] == "--version" {
		args = append([]string{"version"}, args[1:]...)
	}
	if len(args) == 0 || len(args) == 1 && args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		firstPage(out, s)
		return passed
	}
	if args[0] == "help" || wantsHelp(args) {
		name := args[0]
		if name == "help" {
			name = args[1]
		}
		c, ok := find(name)
		if !ok {
			return stop(errs, unknown(name))
		}
		c.page(out, s)
		return passed
	}
	args, layers, want, err := layered(args)
	if err != nil {
		return stop(errs, err)
	}
	if len(args) == 0 {
		return stop(errs, errors.New("name a command. See them all with harmattan help"))
	}
	if _, ok := find(args[0]); !ok {
		return stop(errs, unknown(args[0]))
	}
	if len(layers) > 0 && slices.Contains([]string{"test", "simulate", "receive", "practice", "patients", "ping", "try", "demo"}, args[0]) {
		return stop(errs, fmt.Errorf("harmattan %s uses the national rules only; leave out --pack", args[0]))
	}
	loadOnce = builtIn
	if len(layers) > 0 {
		loadOnce = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load(layers...) })
	}
	pack, fhir, err := engine.Rules()
	if err == nil && len(layers) > 0 { // a pack is always checked in full before it is used
		var e *engine.Engine
		if e, err = loadOnce(); err == nil {
			pack = e.Pack
		}
	}
	if err != nil {
		return stop(errs, err)
	}
	if want != "" && want != pack.ID() {
		return stop(errs, fmt.Errorf("these are not the rules you asked for. They are %s, id %s", pack.Title(), pack.ID()))
	}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "try":
		return try(out, errs, s)
	case "check":
		return check(rest, out, errs, s)
	case "test", "simulate":
		return testSystem(cmd, pack, rest, out, errs, s)
	case "ready":
		return readiness(pack, fhir, rest, out, errs, s)
	case "explain":
		return explain(pack, fhir, rest, out, errs, s)
	case "rules":
		return listRules(pack, fhir, rest, out, errs, s)
	case "patients":
		return invent(rest, out, errs)
	case "demo":
		return demo(rest, out, errs, s)
	case "serve":
		return serve(rest, out, errs, s)
	case "receive", "practice":
		return receiveServe(cmd, rest, out, errs, s)
	case "live":
		return liveServe(rest, out, errs, s)
	case "ping":
		return ping(rest, out, errs)
	case "agent":
		return agentServe(rest, errs)
	case "wrong":
		return wrongRule(rest, out, errs, s)
	case "compare":
		return compareRuns(rest, out, errs)
	case "guides":
		return compareGuides(rest, out, errs)
	case "users":
		return users(rest, out, errs)
	case "history":
		return history(rest, out, errs)
	case "backup", "restore":
		return backup(cmd, rest, errs)
	case "improve":
		return improve(rest, out, errs)
	case "doctor":
		return doctor(rest, out, errs, s)
	case "update":
		return updateSelf(rest, out, errs, s)
	case "completion":
		return completion(rest, out, errs)
	case "version":
		fmt.Fprintf(out, "harmattan %s, rules %s, id %s\n", version, pack.Title(), pack.ID())
		return passed
	default:
		return stop(errs, unknown(cmd))
	}
}

func try(out, errs io.Writer, s report.Style) int {
	e, err := load(errs, s)
	if err != nil {
		return stop(errs, err)
	}
	fmt.Fprintf(out, "%s\nInvented patients, real situations.\n\n", s.Brand("Ready for real Nigeria?"))
	all := patients.Situations()
	for _, sit := range all {
		raw, err := json.Marshal(sit.Document())
		if err != nil {
			return stop(out, err)
		}
		var b intake.Batch
		if err := b.Add(sit.Code, raw); err != nil {
			return stop(out, err)
		}
		r := report.New(version, e.Pack, "", e.Check(context.Background(), b, patients.AsOf))
		worst, why := rules.Accept, ""
		if len(r.Causes) > 0 {
			worst, why = r.Causes[0].Answer, r.Causes[0].Why
			if i := slices.IndexFunc(r.Causes, func(c report.Cause) bool { return c.Answer == worst && slices.Contains(sit.Rules, c.Code) }); i >= 0 {
				why = r.Causes[i].Why // the reason this situation is here to show
			}
		}
		fmt.Fprintf(out, "%s  %s\n", s.Word(worst), s.Bold(sit.Title))
		if why != "" {
			fmt.Fprintf(out, "%s%s\n", strings.Repeat(" ", s.Edge()), s.Wrap(why, s.Edge()))
		}
	}
	fmt.Fprintf(out, "\n%d situations. Would your system handle them all?\nNext: harmattan check <your test records>\n", len(all))
	return passed
}

func check(args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("check")
	asJSON := fs.Bool("json", false, "")
	html := fs.String("html", "", "")
	lines := fs.String("sarif", "", "")
	junit := fs.String("junit", "", "")
	github := fs.Bool("github", false, "")
	asOf := fs.String("as-of", "", "")
	strict := fs.Bool("stop-if-real", false, "")
	known := fs.String("known", "", "")
	paths, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if *asJSON && *lines == "-" {
		return stop(errs, errors.New("--json and --sarif - both print; give --sarif a file name"))
	}
	if *github && (*asJSON || *lines == "-") {
		return stop(errs, errors.New("--github prints for GitHub to read; send the other report to a file instead"))
	}
	if len(paths) == 0 {
		return stop(errs, errors.New("say what to check: harmattan check <file or folder>"))
	}
	now := time.Now()
	if *asOf != "" {
		day, err := time.Parse(time.DateOnly, *asOf)
		if err != nil {
			return stop(errs, errors.New("write --as-of as year-month-day, such as 2026-12-28"))
		}
		now = day.Add(12 * time.Hour)
	}
	var before []byte
	if *known != "" {
		if before, err = small(*known, 256<<20); err != nil {
			return stop(errs, err)
		}
	}
	unread := func(err error) int {
		if *github {
			pipeline.Stopped(out, err)
		}
		return stop(errs, err)
	}
	b, err := intake.Paths(paths)
	if err != nil {
		return unread(err)
	}
	for _, n := range b.Notes {
		fmt.Fprintln(errs, "Note: "+n)
	}
	if len(b.Left) > 0 {
		fmt.Fprintf(errs, "Left out, because they hold no health records: %s\n", strings.Join(b.Left, ", "))
	}
	if len(b.Records) == 0 {
		return unread(errors.New("no health records found there. Harmattan reads .json, .ndjson, .xml, .csv and .xlsx files"))
	}
	warning := privacy.Check(b.Records).Warning()
	switch {
	case warning != "":
		fmt.Fprintln(errs, "WARNING: "+warning)
		if *github {
			fmt.Fprintf(out, "::warning title=Harmattan::%s\n", warning)
		}
		if *strict {
			return stop(errs, errors.New("these records may be about real people, and --stop-if-real was given. Nothing was checked"))
		}
	case !b.Invented:
		fmt.Fprintln(errs, "Some records are not marked as invented. Use made-up patients only. No record is saved or sent.")
	}
	e, err := load(errs, s)
	if err != nil {
		return stop(errs, err)
	}
	start := time.Now()
	results := e.Check(context.Background(), b, now)
	r := report.New(version, e.Pack, now.Format(time.DateOnly), results)
	r.Warning = warning
	count(errs, "check", e, results, time.Since(start))
	code, fresh := outcome(r), r // fresh leaves out what was known before
	if *known != "" {
		f, err := diff.Known(before, r)
		if err != nil {
			return stop(errs, fmt.Errorf("%s: %w", intake.Clean(*known), err))
		}
		fresh = report.New(version, e.Pack, r.AsOf, f.Results)
		code = outcome(fresh)
		fresh.Totals, fresh.Known = r.Totals, f.Headline()
		for _, n := range f.Notes {
			fmt.Fprintln(errs, "Note: "+n)
		}
		if *asJSON || *lines == "-" {
			fmt.Fprintln(errs, fresh.Known)
		}
	}
	if *html != "" {
		if err := save(*html, r); err != nil {
			return stop(errs, err)
		}
		fmt.Fprintf(errs, "Report saved to %s\n", intake.Clean(*html))
	}
	if *lines != "" {
		if err := saveSARIF(*lines, out, errs, sarif.New(r, e.Pack, e.FHIR(), b, code)); err != nil {
			return stop(errs, err)
		}
	}
	if *junit != "" {
		if err := saveJUnit(*junit, errs, pipeline.Records(fresh)); err != nil {
			return stop(errs, err)
		}
	}
	if *github {
		pipeline.GitHub(out, listed.Find(fresh, b, sarif.Most))
		if err := summary(fresh); err != nil {
			fmt.Fprintln(errs, "Could not write the summary page for this run.")
		}
	}
	switch {
	case *asJSON:
		if r.JSON(out) != nil {
			return unable
		}
	case *lines != "-":
		fresh.Text(out, s)
	}
	return code
}

// builtIn loads what ships in the program, once however often it is asked.
var builtIn = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

// outcome turns a report into an exit code.
func outcome(r report.Report) int {
	switch {
	case r.Checked() == 0:
		return unable
	case r.Totals.Reject > 0:
		return problems
	case r.Totals.NotChecked > 0:
		return unable
	}
	return passed
}

func saveSARIF(path string, out, errs io.Writer, log sarif.Log) error {
	if log.Outside {
		fmt.Fprintln(errs, "Some files are outside this folder, so tools may not find their lines. Run harmattan from your project folder.")
	}
	if log.Left > 0 {
		fmt.Fprintf(errs, "The SARIF report holds the %d worst problems, the most GitHub takes. Left out: %d.\n", sarif.Most, log.Left)
	}
	if path == "-" {
		return log.Write(out)
	}
	f, err := create(path)
	if err != nil {
		return err
	}
	if err := errors.Join(log.Write(f), f.Close()); err != nil {
		return fmt.Errorf("cannot write %s", intake.Clean(path))
	}
	fmt.Fprintf(errs, "SARIF report saved to %s\n", intake.Clean(path))
	return nil
}

func saveJUnit(path string, errs io.Writer, cases []pipeline.Case) error {
	f, err := create(path)
	if err != nil {
		return err
	}
	if err := errors.Join(pipeline.JUnit(f, cases), f.Close()); err != nil {
		return fmt.Errorf("cannot write %s", intake.Clean(path))
	}
	fmt.Fprintf(errs, "JUnit report saved to %s\n", intake.Clean(path))
	return nil
}

// summary adds to the page GitHub shows for a run. GitHub names the file.
func summary(r report.Report) error {
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	pipeline.Summary(f, r)
	return f.Close()
}

// create never replaces a file that is already there.
func create(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("%s already exists; choose another name", intake.Clean(path))
		}
		return nil, fmt.Errorf("cannot write %s", intake.Clean(path))
	}
	return f, nil
}

func save(path string, r interface {
	HTML(w io.Writer, css, logo []byte) error
}) error {
	f, err := create(path)
	if err != nil {
		return err
	}
	return errors.Join(r.HTML(f, look.ReportStyle(), look.Logo()), f.Close())
}

// testSystem writes invented records to a running system, so a person must say it is a test one.
// "test" sends each situation once, on a good line; "simulate" plays clinics on a bad day.
func testSystem(cmd string, pack *rules.Pack, args []string, out, errs io.Writer, s report.Style) int {
	fs := flags(cmd)
	seed := uint32(0)
	if cmd == "simulate" {
		seed = rand.Uint32N(1<<32-1) + 1 // fresh cases every time, unless a person asks for old ones
		fs.Func("seed", "", func(v string) error {
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil || n == 0 {
				return errors.New("use a whole number from 1 to 4294967295")
			}
			seed = uint32(n)
			return nil
		})
	}
	sure, asJSON := fs.Bool("test-system", false, ""), fs.Bool("json", false, "")
	html, junit := fs.String("html", "", ""), fs.String("junit", "", "")
	bundles, path, blind := fs.Bool("bundles", false, ""), fs.String("bundle-path", "", ""), fs.Bool("no-read-back", false, "")
	wait := fs.Duration("wait", 0, "")
	where, err := parse(fs, args)
	if err != nil {
		return stop(errs, err)
	}
	if len(where) != 1 {
		return stop(errs, fmt.Errorf("give one address: harmattan %s https://test.example.org/fhir --test-system", cmd))
	}
	if !*sure {
		return stop(errs, errors.New("this writes invented patients to that system, then removes them. Never use a live system. If it is a test system, add --test-system"))
	}
	if *wait < 0 || *wait > time.Hour {
		return stop(errs, errors.New("write --wait as a time up to 1h, such as 2m or 90s"))
	}
	auth := ""
	if os.Getenv("HARMATTAN_AUTH") != "" || os.Getenv("HARMATTAN_AUTH_FILE") != "" {
		if auth, err = secret("HARMATTAN_AUTH"); err != nil {
			return stop(errs, err)
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	o := system.Options{Auth: auth, Bundles: *bundles, BundlePath: strings.Trim(*path, "/"), Blind: *blind, Wait: *wait}
	if *wait > 0 {
		fmt.Fprintf(errs, "Giving the system up to %s to start.\n", *wait)
	}
	var r *system.Report
	if cmd == "simulate" {
		fmt.Fprintf(errs, "Playing nine clinic situations. This takes up to a minute. Seed %d.\n", seed)
		r, err = system.Simulate(ctx, version, pack, where[0], o, seed, time.Now())
	} else {
		r, err = system.Run(ctx, version, pack, where[0], o, time.Now())
	}
	if err != nil {
		return stop(errs, err)
	}
	return finish(r, *asJSON, *html, *junit, out, errs, s)
}

// finish writes a test report every way it was asked for, and gives the exit code.
func finish(r *system.Report, asJSON bool, html, junit string, out, errs io.Writer, s report.Style) int {
	if html != "" {
		if err := save(html, r); err != nil {
			return stop(errs, err)
		}
		fmt.Fprintf(errs, "Report saved to %s\n", intake.Clean(html))
	}
	if junit != "" {
		if err := saveJUnit(junit, errs, r.Cases()); err != nil {
			return stop(errs, err)
		}
	}
	if !asJSON {
		r.Text(out, s)
	} else if r.JSON(out) != nil {
		return unable
	}
	switch {
	case r.Totals.Fail > 0:
		return problems
	case r.Totals.Unable > 0:
		return unable
	}
	return passed
}

// listRules prints the rules in use, saves them for later, or compares them with ones saved before.
func listRules(p *rules.Pack, fhir rules.Set, args []string, out, errs io.Writer, s report.Style) int {
	fs := flags("rules")
	asJSON, before := fs.Bool("json", false, ""), fs.String("compare", "", "")
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 || (*asJSON && *before != "") {
		return stop(errs, errors.New("use harmattan rules, with --json or --compare before.json"))
	}
	now := rules.Save(p, fhir)
	switch {
	case *asJSON:
		e := json.NewEncoder(out)
		e.SetIndent("", " ")
		if e.Encode(now) != nil {
			return unable
		}
	case *before != "":
		f, err := os.Open(*before)
		if err != nil {
			return stop(errs, fmt.Errorf("cannot open %s", intake.Clean(*before)))
		}
		defer f.Close()
		var old rules.Saved
		if json.NewDecoder(io.LimitReader(f, 8<<20)).Decode(&old) != nil || old.SchemaVersion != 1 || len(old.Rules) == 0 {
			return stop(errs, errors.New("that file is not a list saved with harmattan rules --json"))
		}
		fmt.Fprintf(out, "Before: %s\nNow:    %s\n", intake.Clean(old.Packs), now.Packs)
		diff := rules.Compare(old, now)
		for _, d := range diff {
			fmt.Fprintf(out, "%-8s %s  %s\n", d.What, intake.Clean(d.Code), intake.Clean(d.Detail))
		}
		switch {
		case len(diff) > 0:
		case old.RulesID == now.RulesID:
			fmt.Fprintln(out, "Nothing changed.")
		default:
			fmt.Fprintln(out, "No rule changed, but the lists or files behind them did.")
		}
	default:
		for _, r := range now.Rules {
			from := ""
			if r.From != "" {
				from = "  (" + r.From + ")"
			}
			fmt.Fprintf(out, "%s  %s  %s%s\n", s.Word(r.Answer), r.Code, r.Title, from)
		}
	}
	return passed
}

func explain(p *rules.Pack, fhir rules.Set, args []string, out, errs io.Writer, s report.Style) int {
	if len(args) != 1 {
		return stop(errs, errors.New("name one rule: harmattan explain NG-PLACE-002"))
	}
	r, ok := p.Find(args[0])
	if !ok {
		r, ok = fhir.Find(args[0])
	}
	if !ok {
		var codes []string
		for _, r := range rules.Save(p, fhir).Rules {
			codes = append(codes, r.Code)
		}
		if near := nearest(args[0], codes); near != "" {
			return stop(errs, fmt.Errorf("there is no rule %q. Did you mean harmattan explain %s?", intake.Clean(args[0]), near))
		}
		return stop(errs, fmt.Errorf("there is no rule %q. See them all with harmattan rules", intake.Clean(args[0])))
	}
	review := map[string]string{"awaiting_clinician": "Not yet reviewed by a clinician.", "reviewed": "Reviewed by " + r.ReviewedBy + "."}[r.Review]
	disagree := "harmattan wrong " + r.Code + " --start"
	if r.From != "" {
		review += "\nSet by the pack " + r.From + ", not by Harmattan."
		disagree = "Tell whoever gave you the pack."
	}
	fmt.Fprintf(out, "%s  %s  %s\n\n%s\n\n%s %s\n\nSource: %s\nLast changed: %s\n%s\n\nDisagree with it? %s\n", s.Word(r.Answer), s.Bold(r.Code), r.Title, s.Wrap(r.Why, 0), s.Bold("Fix:"), s.Wrap(r.Fix, 5), s.Wrap(r.Source, 8), r.Date, review, disagree)
	return passed
}

func invent(args []string, out, errs io.Writer) int {
	fs := flags("patients")
	n, seed := fs.Int("n", 10, ""), fs.Uint64("seed", 1, "")
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 || *n < 1 || *n > 100_000 {
		return stop(errs, errors.New("use harmattan patients --n 10 --seed 1, with n from 1 to 100000"))
	}
	raw, err := patients.Bundle(*n, *seed)
	if err == nil {
		_, err = fmt.Fprintf(out, "%s\n", raw)
	}
	if err != nil {
		return stop(errs, err)
	}
	return passed
}

// firstPassword names the setting that lets a hosted install start with one person who can sign in.
const firstPassword = "HARMATTAN_FIRST_PASSWORD"

// hosting is what a container platform tells the image through its settings.
type hosting struct{ team, listen, name string }

// hosted turns the image into a team page, but only when a first password was set. Without one it stays private.
func hosted(get func(string) string) (hosting, error) {
	if get(firstPassword) == "" && get(firstPassword+"_FILE") == "" {
		return hosting{}, nil
	}
	h := hosting{team: "/data", listen: "0.0.0.0:4880", name: hostName(get("HARMATTAN_PAGE_HOST"))}
	if v := get("HARMATTAN_DATA"); v != "" {
		h.team = v
	}
	if v := get("PORT"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 16); err != nil || n == 0 {
			return h, errors.New("the PORT setting must be a number from 1 to 65535")
		}
		h.listen = "0.0.0.0:" + v
	}
	return h, nil
}

// address is what people open. A named page without its own certificate sits behind something that gives HTTPS.
func address(name string, port int, tls, plain bool) string {
	switch {
	case name == "":
		return fmt.Sprintf("http://localhost:%d", port)
	case tls:
		return fmt.Sprintf("https://%s:%d", name, port)
	case plain:
		return "https://" + name
	}
	return fmt.Sprintf("http://%s:%d", name, port)
}

// hostName takes a name as platforms give it, which is sometimes a whole address.
func hostName(v string) string {
	_, after, ok := strings.Cut(v, "://")
	if !ok {
		after = v
	}
	name, _, _ := strings.Cut(after, "/")
	return strings.ToLower(name)
}

// page is how the checker's page is opened, and where the person starts.
type page struct {
	cmd, path                         string
	port                              uint
	inside, plain                     bool
	team, listen, name, cert, private string
	front                             *url.URL // the demo clinic's records pass on to this test system
}

func serve(args []string, out, errs io.Writer, s report.Style) int {
	fs, p := flags("serve"), page{cmd: "serve"}
	fs.UintVar(&p.port, "port", 4880, "")
	fs.BoolVar(&p.inside, "in-container", false, "")
	fs.StringVar(&p.team, "shared", "", "")
	fs.StringVar(&p.listen, "listen", "", "")
	fs.StringVar(&p.name, "page-host", "", "")
	fs.StringVar(&p.cert, "tls-cert", "", "")
	fs.StringVar(&p.private, "tls-key", "", "")
	fs.BoolVar(&p.plain, "plain-http", false, "")
	if rest, err := parse(fs, args); err != nil {
		return stop(errs, err)
	} else if len(rest) > 0 || p.port > 65535 {
		return stop(errs, errors.New("use harmattan serve --port 4880"))
	}
	return open(p, out, errs, s)
}

// open serves the page until it is stopped.
func open(p page, out, errs io.Writer, s report.Style) int {
	port, inside, team, listen, name, cert, private, plain := &p.port, &p.inside, &p.team, &p.listen, &p.name, &p.cert, &p.private, &p.plain
	if *inside && *team == "" {
		h, err := hosted(os.Getenv)
		if err != nil {
			return stop(errs, err)
		}
		if h.team != "" {
			*team, *listen, *plain = h.team, h.listen, true // the platform gives HTTPS in front of every container
			if *name == "" {
				*name = h.name
			}
		}
	}
	host := "127.0.0.1"
	if *inside {
		host = "0.0.0.0" // the container decides who can reach it; the page still refuses other site names
	}
	at := fmt.Sprintf("%s:%d", host, *port)
	c := web.Config{Version: version, Clock: time.Now, Counts: usage.Open()}
	if *team == "" {
		if *listen+*name+*cert+*private != "" || *plain {
			return stop(errs, errors.New("--listen, --page-host, --tls-cert, --tls-key and --plain-http need --shared, so that people sign in"))
		}
	} else {
		if *listen != "" {
			at = *listen
		}
		if err := protected(at, *cert, *private, *plain); err != nil {
			return stop(errs, err)
		}
		desk, err := shared.Open(*team)
		if err != nil {
			return stop(errs, err)
		}
		if os.Getenv(firstPassword) != "" || os.Getenv(firstPassword+"_FILE") != "" {
			pass, err := secret(firstPassword)
			if err != nil {
				return stop(errs, err)
			}
			if made, err := desk.First(pass, time.Now()); err != nil {
				return stop(errs, err)
			} else if made {
				fmt.Fprintf(errs, "The first manager can sign in as %q, with the password from %s.\n", shared.Manager, firstPassword)
			}
		}
		if *name == "" {
			*name = hostName(os.Getenv("HARMATTAN_PAGE_HOST"))
		}
		if list, _ := desk.Users(); len(list) == 0 {
			return stop(errs, fmt.Errorf("nobody can sign in yet: harmattan users add amina --role manager --data %s", intake.Clean(*team)))
		}
		c.Desk, c.Counts = desk, usage.At(desk.Path(shared.CountsFile))
		if *name != "" {
			c.Hosts = []string{*name}
		}
	}
	e, err := load(errs, s)
	if err != nil {
		return stop(errs, err)
	}
	c.Engine, c.Log = e, errs
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	menu := web.Menu
	if c.Desk == nil { // a team page holds real work, so the demo is never beside it
		c.Demo, menu = demoPages(ctx, e, p.front, errs), web.DemoMenu
	} else if p.path != "" {
		return stop(errs, errors.New("a team page has no demo clinic. Run harmattan demo on your own computer"))
	}
	pages := sync.OnceValues((&site.Site{Engine: e, Version: version, Source: issues.Project, Menu: menu, Live: true}).Docs) // made on the first visit
	c.Docs = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, err := pages()
		if err != nil {
			http.Error(w, "The documentation could not be opened. Run harmattan doctor to see why.", http.StatusInternalServerError)
			return
		}
		f.ServeHTTP(w, r)
	})
	l, err := net.Listen("tcp", at)
	if err != nil {
		if *listen != "" {
			return stop(errs, fmt.Errorf("cannot listen on %s", intake.Clean(*listen)))
		}
		return stop(errs, fmt.Errorf("port %d is busy. Try harmattan %s --port %d, or find out more with harmattan doctor", *port, p.cmd, *port+1))
	}
	if c.Desk != nil {
		if err := c.Desk.Started(e.Pack.ID(), time.Now()); err != nil {
			return stop(errs, err)
		}
	}
	srv := &http.Server{Handler: web.Handler(c), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	go func() {
		<-ctx.Done()
		end, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_ = srv.Shutdown(end)
	}()
	if bool(s) || *inside { // in a container this is the top of its log, so without a terminal it is plain text
		mark.Banner(out, bool(s), version)
	}
	at = address(intake.Clean(*name), l.Addr().(*net.TCPAddr).Port, *cert != "", *plain)
	if fmt.Fprintf(out, "%s is ready at %s\n", s.Brand("Harmattan"), at+p.path); c.Demo != nil && p.path == "" {
		fmt.Fprintf(out, "See it at work in the demo clinic: %s/clinic/\n", at)
	}
	fmt.Fprintln(out, "Press Ctrl+C to stop.")
	if *cert != "" {
		err = srv.ServeTLS(l, *cert, *private)
	} else {
		err = srv.Serve(l)
	}
	if !errors.Is(err, http.ErrServerClosed) {
		return stop(errs, errors.New("the page stopped: check the certificate and key files"))
	}
	return passed
}

// agentServe talks to one agent over standard input and output, so nothing else may be printed there.
func agentServe(args []string, errs io.Writer) int {
	if len(args) > 0 {
		return stop(errs, errors.New("harmattan agent takes no options"))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go func() { _, _ = loadOnce() }() // be ready before the first question; a failure is reported when asked
	if err := agent.Serve(ctx, version, loadOnce, time.Now, os.Stdin, os.Stdout); err != nil && ctx.Err() == nil {
		return stop(errs, errors.New("the agent connection broke"))
	}
	return passed
}

// load prepares both checks. The standard is large, so say what is happening when a person is watching.
func load(errs io.Writer, s report.Style) (*engine.Engine, error) {
	if style(errs) {
		fmt.Fprint(errs, "Loading the health standard...")
		defer fmt.Fprint(errs, "\r\x1b[K") // the wait is over, so its message goes
	}
	return loadOnce()
}

var loadOnce = builtIn

// layered takes --pack and --rules-id out of any command, because every command that checks understands them.
func layered(args []string) (rest []string, layers []layer.Layer, id string, err error) {
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(rest, args[i:]...), layers, id, nil
		}
		name, value, given := strings.Cut(args[i], "=")
		if name != "--pack" && name != "--rules-id" {
			rest = append(rest, args[i])
			continue
		}
		if !given {
			if i++; i == len(args) {
				return nil, nil, "", fmt.Errorf("%s needs a value after it", name)
			}
			value = args[i]
		}
		if name == "--rules-id" {
			if value == "" {
				return nil, nil, "", errors.New("--rules-id needs an id; harmattan version shows it")
			}
			id = value
			continue
		}
		f, err := os.Open(value)
		if err != nil {
			return nil, nil, "", fmt.Errorf("cannot open the rule pack %s", intake.Clean(value))
		}
		raw, err := io.ReadAll(io.LimitReader(f, layer.Most+1))
		_ = f.Close()
		if err != nil {
			return nil, nil, "", fmt.Errorf("cannot read the rule pack %s", intake.Clean(value))
		}
		l, err := layer.Parse(raw)
		if err != nil {
			return nil, nil, "", fmt.Errorf("%s: %s", intake.Clean(value), intake.Clean(err.Error()))
		}
		layers = append(layers, l)
	}
	return rest, layers, id, nil
}

func flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse lets flags come before or after the paths.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var paths []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, mistake(fs, err)
		}
		used := len(args) - fs.NArg()
		if used > 0 && args[used-1] == "--" {
			return append(paths, fs.Args()...), nil
		}
		if fs.NArg() == 0 {
			return paths, nil
		}
		paths, args = append(paths, fs.Arg(0)), fs.Args()[1:]
	}
}

func stop(w io.Writer, err error) int {
	fmt.Fprintf(w, "%s %v\n", style(w).Bad("Error:"), err)
	return unable
}

// style allows colour only where a person is looking. The old Windows console prints colour codes as text.
func style(w io.Writer) report.Style {
	f, ok := w.(*os.File)
	if !ok || runtime.GOOS == "windows" && os.Getenv("WT_SESSION") == "" && os.Getenv("TERM") == "" || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := f.Stat()
	return report.Style(err == nil && info.Mode()&os.ModeCharDevice != 0)
}
