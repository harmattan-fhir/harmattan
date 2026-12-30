package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/changes"
)

// TestOneVersion fails when any file names a version of Harmattan that differs from the top of the changelog.
func TestOneVersion(t *testing.T) {
	r := read(t, "../..")
	if err := agree("../..", r.Version); err != nil {
		t.Error(err)
	}
	// A file that names a release and is not in the list would be forgotten by the next one.
	// An article keeps the version it was written about.
	out, err := exec.Command("git", "-C", "../..", "ls-files", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		t.Skip("not a git checkout")
	}
	named := regexp.MustCompile(`harmattan[:_](?:[1-9]\d*\.\d+|0\.[1-9]\d*)\.\d+`) // 0.0.1 is the tests' stand-in
	for _, f := range strings.Fields(string(out)) {
		if strings.HasSuffix(f, "_test.go") || strings.HasPrefix(f, "docs/research/") || strings.HasPrefix(f, "insights/") || slices.Contains(files, f) {
			continue
		}
		if b, err := os.ReadFile(filepath.Join("../..", f)); err == nil && named.Match(b) {
			t.Errorf("%s names a release but is not in the list that cmd/release updates", f)
		}
	}
}

func TestPrepareAndNotes(t *testing.T) {
	root := t.TempDir()
	was := read(t, "../..").Version
	for _, f := range append([]string{"CHANGELOG.md"}, files...) {
		b, err := os.ReadFile(filepath.Join("../..", f))
		if err != nil {
			t.Fatal(err)
		}
		if f == "CHANGELOG.md" {
			b = []byte("# Changelog\n\n## Unreleased\n\n### Fixed\n- A thing.\n\n## " + was + " - 2027-01-01\n\n### Added\n- All.\n")
		}
		os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o755)
		if err := os.WriteFile(filepath.Join(root, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := notes(root, "9.1.0"); err == nil {
		t.Error("wrote notes for a release nobody prepared")
	}
	if err := prepare(root, "9.1.0", "2027-02-01"); err != nil {
		t.Fatal(err)
	}
	if err := agree(root, "9.1.0"); err != nil {
		t.Error(err)
	}
	for _, f := range files {
		if b, _ := os.ReadFile(filepath.Join(root, f)); regexp.MustCompile(`(^|[^\d.])` + regexp.QuoteMeta(was) + `($|[^\d.])`).Match(b) {
			t.Errorf("%s still names %s", f, was)
		}
	}
	text, err := notes(root, "9.1.0")
	if err != nil || !strings.HasPrefix(text, "### Fixed\n- A thing.") || !strings.Contains(text, "gh attestation verify") || strings.Contains(text, "- All.") {
		t.Errorf("%v\n%s", err, text)
	}
	if err := os.WriteFile(filepath.Join(root, "server.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := notes(root, "9.1.0"); err == nil || !strings.Contains(err.Error(), "server.json") {
		t.Error("missed a file that names another version:", err)
	}
}

func read(t *testing.T, root string) changes.Release {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := changes.Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	return r[0]
}
