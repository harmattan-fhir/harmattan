package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/issues"
	"github.com/harmattan-fhir/harmattan/internal/mark"
	"github.com/harmattan-fhir/harmattan/internal/report"
)

// command is one page of help. The first page, every command's page and shell completion are all made from this list.
type command struct {
	name, use, does string
	group           string
	more            string      // anything a person must know before running it
	options         [][2]string // name with its value, then what it does
	examples        []string
	quiet           bool // works, but is not on the first page
}

var groups = []string{"Start here", "Test a system", "Rules", "Run it for others", "Reports and tools"}

var reports = [][2]string{{"json", "Print the report as JSON"}, {"html file", "Save a report to open or print"}, {"junit file", "Save results for GitLab and Jenkins"}}

var onSystem = append([][2]string{
	{"test-system", "Confirm that this is a test system. Always needed"},
	{"wait time", "Give a system that is still starting this long to answer, such as 2m"},
	{"bundles", "Send transaction bundles"},
	{"bundle-path path", "Send them to another address on the server"},
	{"no-read-back", "For servers that never let anyone read records"},
}, reports...)

const onlyTest = "It writes invented patients, reads them back and removes them. Never point it at a live system.\nPut a sign-in header in HARMATTAN_AUTH, or name a file in HARMATTAN_AUTH_FILE."

var commands = []command{
	{name: "try", group: "Start here", does: "See the built-in Nigerian cases at work", examples: []string{"harmattan try"}},
	{name: "demo", group: "Start here", does: "Open a demo clinic that uses Harmattan", more: "A pretend clinic system beside the checker. Every patient is invented, and nothing leaves this computer unless you use --in-front-of.",
		options:  [][2]string{{"port number", "Use another port; 4880 unless you say"}, {"check", "Play everything once, without the page, and say how it went"}, {"json", "With --check, print the results as JSON"}, {"in-front-of address", "Send the clinic's records on to a test system of yours"}, {"test-system", "Confirm that it is a test system"}, {"in-container", "Used by the container image"}},
		examples: []string{"harmattan demo", "harmattan demo --check", "harmattan demo --in-front-of http://localhost:8080/fhir --test-system"}},
	{name: "check", use: "<file or folder>...", group: "Start here", does: "Check your own test records", more: "Reads FHIR in .json, .ndjson and .xml files, and registers in .csv and .xlsx files. Use invented patients only. No record is saved or sent.",
		options:  append(slices.Clone(reports), [][2]string{{"sarif file", "Save problems for GitHub and code editors; - prints them"}, {"github", "Mark the lines in a GitHub pull request"}, {"as-of date", "Check as if today were that day, such as 2026-12-28"}, {"stop-if-real", "Stop if the records look like real people"}, {"known file", "Fail only on problems that are not in this saved report"}}...),
		examples: []string{"harmattan check my-records", "harmattan check patient.json --html report.html"}},
	{name: "ready", use: "[saved report]...", group: "Start here", does: "See what you can show for certification", more: "Give it reports that check, test, simulate or receive saved with --json. With none, it lists what Nigeria asks for and what is coming.",
		options:  [][2]string{{"json", "Print the result as JSON"}, {"html file", "Save a report to open or print"}, {"as-of date", "Look at start dates as if today were that day"}},
		examples: []string{"harmattan ready", "harmattan ready check.json test.json simulate.json"}},
	{name: "serve", group: "Start here", does: "Open the checker in your browser",
		options:  [][2]string{{"port number", "Use another port; 4880 unless you say"}, {"shared folder", "One page for a team, with sign-in"}, {"listen address", "Where the team page listens, such as 0.0.0.0:4880"}, {"page-host name", "The name people open the team page under"}, {"tls-cert file", "The certificate for HTTPS"}, {"tls-key file", "The key for HTTPS"}, {"plain-http", "Something in front already gives HTTPS"}, {"in-container", "Used by the container image"}},
		examples: []string{"harmattan serve", "harmattan serve --shared /srv/harmattan --listen 0.0.0.0:4880 --page-host check.example.org --plain-http"}},
	{name: "doctor", group: "Start here", does: "Find and fix problems with this install", more: "It sends nothing. What it prints holds no record, password or home folder name, so it is safe to share.",
		options:  [][2]string{{"fix", "Put right what it safely can"}, {"data folder", "Also look at a team folder"}, {"port number", "Look at another port; 4880 unless you say"}, {"json", "Print the result as JSON"}},
		examples: []string{"harmattan doctor", "harmattan doctor --fix"}},
	{name: "update", group: "Start here", does: "Move to the newest release", more: "Harmattan looks for updates only when you run this. It checks the download, tries it on every built-in case and keeps the old copy.",
		options:  [][2]string{{"check", "Only say whether there is a newer one. Exit code 1 means yes"}, {"back", "Return to the copy before the last update"}, {"from folder", "Use release files in a folder, without internet"}},
		examples: []string{"harmattan update --check", "harmattan update"}},

	{name: "test", use: "<address>", group: "Test a system", does: "Test a FHIR test server", more: onlyTest, options: onSystem, examples: []string{"harmattan test https://test.example.org/fhir --test-system"}},
	{name: "simulate", use: "<address>", group: "Test a system", does: "Test it with power cuts, repeats and late edits", more: onlyTest,
		options: append(slices.Clone(onSystem), [2]string{"seed number", "Send exactly the same records again"}), examples: []string{"harmattan simulate https://test.example.org/fhir --test-system", "harmattan simulate https://test.example.org/fhir --test-system --seed 123"}},
	{name: "receive", group: "Test a system", does: "Test software that only sends records",
		options: append([][2]string{{"listen address", "0.0.0.0:4895 lets other devices reach it, without a password"}, {"page-host name", "Let the page open under another name"}}, reports...), examples: []string{"harmattan receive", "harmattan receive --html report.html"}},
	{name: "practice", group: "Test a system", does: "Run a mock national exchange that can break on purpose",
		options: [][2]string{{"listen address", "0.0.0.0:4895 lets other devices reach it, without a password"}, {"page-host name", "Let the page open under another name"}, {"in-front-of address", "Put the same faults in front of a test system of yours"}, {"test-system", "Confirm that it is a test system"}}, examples: []string{"harmattan practice", "harmattan practice --in-front-of http://localhost:8080/fhir --test-system"}},

	{name: "explain", use: "<rule>", group: "Rules", does: "Learn one rule and how to fix what it finds", examples: []string{"harmattan explain NG-PLACE-002"}},
	{name: "rules", group: "Rules", does: "List every rule, or see what changed", options: [][2]string{{"json", "Print the rules in use, to save"}, {"compare file", "Show what changed since a saved list"}}, examples: []string{"harmattan rules", "harmattan rules --json > before.json", "harmattan rules --compare before.json"}},
	{name: "wrong", use: "<rule>", group: "Rules", does: "Disagree with a rule, and write a report", more: "Nothing is sent. Read what it writes, then post it with the GitHub link it gives you.",
		options:  [][2]string{{"start", "Print an invented example to change"}, {"example file", "The example that shows the problem"}, {"expect answer", "The answer you expected: accept, flag or reject"}, {"because text", "Why the rule is wrong"}, {"save file", "Save it instead of printing it"}, {"as-of date", "Check as if today were that day"}},
		examples: []string{"harmattan wrong NG-PHONE-001 --start > example.json", `harmattan wrong NG-PHONE-001 --example example.json --expect accept --because "why"`}},

	{name: "live", group: "Run it for others", does: "Check records passing between systems", more: "Your organisation completes its own data protection approval first. See deploy/README.md.\nIt needs a key of at least 32 characters in HARMATTAN_KEY, or a file named in HARMATTAN_KEY_FILE.",
		options: [][2]string{{"listen address", "Where it listens; 127.0.0.1:4890 unless you say"}, {"tls-cert file", "The certificate for HTTPS"}, {"tls-key file", "The key for HTTPS"}, {"plain-http", "Something in front already gives HTTPS"}, {"at-once number", "How many checks run together"}}, examples: []string{"harmattan live --listen 127.0.0.1:4890"}},
	{name: "users", use: "[add|role|remove <name>]", group: "Run it for others", does: "Say who may use a team page", options: [][2]string{{"data folder", "The team folder"}, {"role role", "checker or manager"}}, examples: []string{"harmattan users --data /srv/harmattan", "harmattan users add amina --role manager --data /srv/harmattan"}},
	{name: "history", group: "Run it for others", does: "See what was done on a team page", options: [][2]string{{"data folder", "The team folder"}, {"n number", "How many lines; 50 unless you say"}}, examples: []string{"harmattan history --data /srv/harmattan"}},
	{name: "backup", use: "<file>", group: "Run it for others", does: "Save a team folder to one file", more: "The file holds names and password hashes. Keep it private.", options: [][2]string{{"data folder", "The team folder"}}, examples: []string{"harmattan backup backup.tar.gz --data /srv/harmattan"}},
	{name: "restore", use: "<file>", group: "Run it for others", does: "Fill a new team folder from a backup", options: [][2]string{{"data folder", "The new folder"}}, examples: []string{"harmattan restore backup.tar.gz --data /srv/harmattan-new"}},
	{name: "agent", group: "Run it for others", does: "Let an AI agent run checks through MCP", more: "An MCP client starts this for you. It talks over standard input and output.", examples: []string{"harmattan agent"}},

	{name: "patients", group: "Reports and tools", does: "Make invented patients", options: [][2]string{{"n number", "How many; 10 unless you say"}, {"seed number", "The same seed makes the same patients"}}, examples: []string{"harmattan patients --n 100 --seed 7 > patients.json"}},
	{name: "compare", use: "<before> <after>", group: "Reports and tools", does: "See what changed between two saved reports", options: [][2]string{{"json", "Print the result as JSON"}}, examples: []string{"harmattan compare before.json after.json"}},
	{name: "guides", use: "<before> <after>", group: "Reports and tools", does: "See how two FHIR guides differ", options: [][2]string{{"json", "Print the result as JSON"}}, examples: []string{"harmattan guides before.tgz after.tgz"}},
	{name: "improve", use: "[show|clear|off|on]", group: "Reports and tools", does: "See or stop the usage counts on this machine", options: [][2]string{{"json", "Print the counts as JSON"}}, examples: []string{"harmattan improve", "harmattan improve off"}},
	{name: "completion", use: "<bash|zsh|fish>", group: "Reports and tools", does: "Complete commands with the Tab key",
		examples: []string{"harmattan completion bash > ~/.local/share/bash-completion/completions/harmattan", "harmattan completion zsh > ~/.zfunc/_harmattan", "harmattan completion fish > ~/.config/fish/completions/harmattan.fish"}},
	{name: "version", group: "Reports and tools", does: "Show the version and the rules in use", examples: []string{"harmattan version"}},
	{name: "ping", use: "<address>", does: "Ask a running service if it is well", examples: []string{"harmattan ping http://127.0.0.1:4890/health"}, quiet: true},
}

// everywhere works with any command.
var everywhere = [][2]string{{"pack file", "Add a programme or state rule pack"}, {"rules-id id", "Stop unless the rules are exactly these"}, {"no-color", "Print without colour"}, {"help", "Show help for a command"}}

func find(name string) (command, bool) {
	i := slices.IndexFunc(commands, func(c command) bool { return c.name == name })
	if i < 0 {
		return command{}, false
	}
	return commands[i], true
}

// wantsHelp finds -h or --help anywhere before "--", so it can end any command a person is in the middle of.
func wantsHelp(args []string) bool {
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[:i]
	}
	return slices.Contains(args, "--help") || slices.Contains(args, "-h")
}

// firstPage is short enough to read. Everything else is one step away.
func firstPage(out io.Writer, s report.Style) {
	if s {
		mark.Banner(out, true, version)
	} else {
		fmt.Fprintln(out, "Harmattan  FHIR testing, built for Nigeria.")
	}
	fmt.Fprintf(out, "It checks health records for mistakes, and says how to fix them.\n\n%s\n  harmattan <command> [options]\n", s.Bold("Usage"))
	for _, g := range groups {
		fmt.Fprintf(out, "\n%s\n", s.Bold(g))
		for _, c := range commands {
			if c.group == g && !c.quiet {
				fmt.Fprintf(out, "  %s %s\n", s.Name(fmt.Sprintf("%-11s", c.name)), c.does)
			}
		}
	}
	fmt.Fprintf(out, "\n%s\n", s.Bold("Options for any command"))
	list(out, s, everywhere)
	fmt.Fprintf(out, `
%s
  harmattan check my-records
  harmattan help check

Accept means a record passed the FHIR standard and the Nigerian rules.
Exit codes: 0 nothing to fix, 1 something to fix, 2 could not check.
Records are never saved. Use invented patients only.

Something wrong? Run harmattan doctor, or tell us:
%s
`, s.Bold("Examples"), issues.All(issues.Project))
}

func (c command) page(out io.Writer, s report.Style) {
	use := strings.TrimSpace("harmattan " + c.name + " " + c.use)
	if len(c.options) > 0 {
		use += " [options]"
	}
	fmt.Fprintf(out, "%s\n\n%s\n  %s\n", c.does+".", s.Bold("Usage"), use)
	fmt.Fprintf(out, "\n%s\n", s.Bold("Examples"))
	for _, e := range c.examples {
		fmt.Fprintf(out, "  %s\n", e)
	}
	if len(c.options) > 0 {
		fmt.Fprintf(out, "\n%s\n", s.Bold("Options"))
		list(out, s, c.options)
	}
	if c.more != "" {
		fmt.Fprintf(out, "\n%s\n", c.more)
	}
}

func list(out io.Writer, s report.Style, options [][2]string) {
	for _, o := range options {
		name, value, _ := strings.Cut(o[0], " ")
		if value != "" {
			value = " <" + value + ">"
		}
		fmt.Fprintf(out, "  %s%-*s %s\n", s.Name("--"+name), max(0, 22-len(name)), value, o[1])
	}
}

// meant holds words other tools use for the same thing.
var meant = map[string]string{"validate": "check", "lint": "check", "verify": "check", "start": "serve", "server": "serve", "ui": "serve", "clinic": "demo", "mcp": "agent", "diff": "compare", "generate": "patients", "mock": "practice", "status": "doctor", "diagnose": "doctor"}

func unknown(name string) error {
	name = intake.Clean(name)
	var names []string
	for _, c := range commands {
		names = append(names, c.name)
	}
	best := meant[name]
	if best == "" {
		best = nearest(name, names)
	}
	if best != "" {
		return fmt.Errorf("there is no command %q. Did you mean harmattan %s?", name, best)
	}
	return fmt.Errorf("there is no command %q. See them all with harmattan help", name)
}

// mistake rewrites what the flag package says about an option into something a person can act on.
func mistake(fs *flag.FlagSet, err error) error {
	const missing = "flag provided but not defined: -"
	name, ok := strings.CutPrefix(err.Error(), missing)
	if !ok {
		said := strings.NewReplacer("flag needs an argument: -", "this option needs a value after it: --", "for flag -", "for --").Replace(err.Error())
		return fmt.Errorf("%s. See harmattan %s --help", intake.Clean(said), fs.Name())
	}
	var all []string
	fs.VisitAll(func(f *flag.Flag) { all = append(all, f.Name) })
	hint := ""
	if near := nearest(name, all); near != "" {
		hint = " Did you mean --" + near + "?"
	}
	return fmt.Errorf("harmattan %s has no option --%s.%s It takes --%s", fs.Name(), intake.Clean(name), hint, strings.Join(all, ", --"))
}

// nearest finds the word a person most likely meant, or nothing if none is close.
func nearest(word string, from []string) string {
	best, least := "", 3
	for _, f := range from {
		if d := distance(strings.ToLower(word), strings.ToLower(f)); d < least && d < len(f)-1 {
			best, least = f, d
		}
	}
	return best
}

// distance counts the letters to add, drop or change.
func distance(a, b string) int {
	if len(a) > 64 || len(b) > 64 {
		return 99
	}
	row := make([]int, len(b)+1)
	for i := range row {
		row[i] = i
	}
	for i := range len(a) {
		last := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := last
			if a[i] != b[j] {
				cost = 1 + min(last, row[j], row[j+1])
			}
			last, row[j+1] = row[j+1], cost
		}
	}
	return row[len(b)]
}

// completion prints a script that asks this program for its commands, so the two never disagree.
func completion(args []string, out, errs io.Writer) int {
	if len(args) != 1 {
		return stop(errs, errors.New("name your shell: harmattan completion bash, zsh or fish"))
	}
	var names, described []string
	for _, c := range commands {
		if !c.quiet {
			names = append(names, c.name)
			described = append(described, fmt.Sprintf("    '%s:%s'", c.name, c.does))
		}
	}
	switch args[0] {
	case "bash":
		fmt.Fprintf(out, `_harmattan() {
  local word="${COMP_WORDS[COMP_CWORD]}" cmd="${COMP_WORDS[1]}"
  if [ "$COMP_CWORD" -eq 1 ]; then
    COMPREPLY=($(compgen -W "help %s" -- "$word"))
  elif [ "${word#-}" != "$word" ]; then
    COMPREPLY=($(compgen -W "$(harmattan "$cmd" --help 2>/dev/null | grep -oE '^  --[a-z-]+')" -- "$word"))
  fi
}
complete -o default -F _harmattan harmattan
`, strings.Join(names, " "))
	case "zsh":
		fmt.Fprintf(out, `#compdef harmattan
_harmattan() {
  local -a commands options
  commands=(
%s
  )
  if (( CURRENT == 2 )); then
    _describe command commands
  elif [[ $words[CURRENT] == -* ]]; then
    options=(${(f)"$(harmattan $words[2] --help 2>/dev/null | grep -oE '^  --[a-z-]+' | tr -d ' ')"})
    compadd -- $options
  else
    _files
  fi
}
if [[ $funcstack[1] == _harmattan ]]; then _harmattan "$@"; else compdef _harmattan harmattan; fi
`, strings.Join(described, "\n"))
	case "fish":
		for _, c := range commands {
			if c.quiet {
				continue
			}
			fmt.Fprintf(out, "complete -c harmattan -n __fish_use_subcommand -f -a %s -d '%s'\n", c.name, c.does)
			for _, o := range c.options {
				fmt.Fprintf(out, "complete -c harmattan -n '__fish_seen_subcommand_from %s' -l %s -d '%s'\n", c.name, strings.Fields(o[0])[0], o[1])
			}
		}
	default:
		return stop(errs, errors.New("name your shell: harmattan completion bash, zsh or fish"))
	}
	return passed
}
