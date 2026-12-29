package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/report"
)

func TestHelpIsAlwaysThere(t *testing.T) {
	_, whole, _ := call("help")
	for _, args := range [][]string{nil, {"--help"}, {"-h"}} {
		if code, out, errs := call(args...); code != passed || out != whole || errs != "" {
			t.Errorf("%v: %d %s", args, code, errs)
		}
	}
	for _, c := range commands {
		_, page, _ := call("help", c.name)
		if !strings.Contains(page, "harmattan "+c.name) || len(c.examples) == 0 {
			t.Errorf("%s has no page", c.name)
		}
		if !c.quiet && !strings.Contains(whole, "\n  "+c.name+" ") {
			t.Errorf("%s is not on the first page", c.name)
		}
		for _, args := range [][]string{{c.name, "--help"}, {c.name, "-h"}, {c.name, "anything", "--help"}} {
			if code, out, errs := call(args...); code != passed || out != page || errs != "" {
				t.Errorf("%v: %d %s", args, code, errs)
			}
		}
	}
	for i, l := range strings.Split(whole, "\n") {
		if len(l) > 80 {
			t.Errorf("line %d is wider than a small terminal: %s", i+1, l)
		}
	}
}

// The options a command takes and the options its help lists must be the same ones.
func TestHelpListsEveryOption(t *testing.T) {
	for _, c := range commands {
		if len(c.options) == 0 {
			continue
		}
		code, _, errs := call(c.name, "--zzzz")
		_, list, ok := strings.Cut(errs, "It takes ")
		if code != unable || !ok {
			t.Errorf("%s: %d %s", c.name, code, errs)
			continue
		}
		got := regexp.MustCompile(`--[a-z-]+`).FindAllString(list, -1)
		var want []string
		for _, o := range c.options {
			want = append(want, "--"+strings.Fields(o[0])[0])
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s takes %v, its help lists %v", c.name, got, want)
		}
	}
}

func TestMistakesGetASuggestion(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"chek"}, "harmattan check"}, {[]string{"docter"}, "harmattan doctor"}, {[]string{"check", "--jsn"}, "--json"}, {[]string{"explain", "NG-PLACE-02"}, "NG-PLACE-002"},
		{[]string{"help", "simulat"}, "harmattan simulate"}, {[]string{"validate"}, "harmattan check"}, {[]string{"zzzzzzzz"}, "harmattan help"},
	} {
		if code, out, errs := call(c.args...); code != unable || out != "" || !strings.Contains(errs, c.want) || !strings.HasPrefix(errs, "Error: ") {
			t.Errorf("%v: %d %s%s", c.args, code, out, errs)
		}
	}
}

func TestColourIsOnlyForPeople(t *testing.T) {
	bad := write(t, map[string]any{"resourceType": "Patient", "birthDate": "2031-01-01"})
	for _, args := range [][]string{{"help"}, {"help", "check"}, {"check", bad}, {"rules"}, {"chek"}} {
		if _, out, errs := call(args...); strings.Contains(out+errs, "\x1b") || strings.ContainsAny(out+errs, "✓✗") {
			t.Errorf("%v: colour in a file", args)
		}
	}
	if !strings.Contains(report.Style(true).Word("reject"), "REJECT") {
		t.Error("colour must not replace the word")
	}
}

func TestLongLinesWrap(t *testing.T) {
	text := strings.Repeat("a long reason ", 20)
	lines := strings.Split(report.Style(true).Wrap(text, 9), "\n")
	if len(lines) < 3 || len(lines[0]) > 71 {
		t.Errorf("%q", lines)
	}
	for _, l := range lines[1:] {
		if len(l) > 80 || !strings.HasPrefix(l, "         ") || l[9] == ' ' {
			t.Errorf("%q", l)
		}
	}
	if got := report.Style(false).Wrap(text, 9); got != text {
		t.Error("a file must keep one line for each reason, so that search finds it")
	}
}

func TestCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		_, out, errs := call("completion", shell)
		for _, c := range commands {
			if !c.quiet && !strings.Contains(out, c.name) {
				t.Errorf("%s does not offer %s %s", shell, c.name, errs)
			}
		}
	}
	if code, _, errs := call("completion", "tcsh"); code != unable || !strings.Contains(errs, "bash") {
		t.Error(code, errs)
	}
}

// The commands page must have every command the program has.
func TestCommandsPageIsComplete(t *testing.T) {
	raw, err := os.ReadFile("../../docs/commands.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range commands {
		if !strings.Contains(string(raw), "harmattan "+c.name) {
			t.Errorf("docs/commands.md leaves out %s", c.name)
		}
		for _, o := range c.options {
			if name := "--" + strings.Fields(o[0])[0]; !strings.Contains(string(raw), name) {
				t.Errorf("docs/commands.md leaves out %s %s", c.name, name)
			}
		}
	}
}
