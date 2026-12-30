package issues

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The script runs with the right to close pull requests, so each way through it is tried against a stand-in for gh.
func TestAnArticleNeedsAnAgreedOutline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script runs on Linux")
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("needs jq")
	}
	const gh = `#!/bin/sh
echo "$*" >> "$CALLS"
case "$*" in
  *collaborators/ada/permission*) test "$ROLE" != fails && echo "$ROLE" ;;
  *pulls/7/files*) printf "$FILES" ;;
  "issue list --assignee ada"*) for q; do :; done; printf '%s' "$ISSUES" | jq -r "$q" ;;
  "pr close 7 "*) ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac
`
	for name, c := range map[string]struct {
		role, files, issues string
		closed, stopped     bool
	}{
		"no outline":              {"read", `insights/a.md\n`, `[]`, true, false},
		"moved out of insights":   {"read", `docs/a.md\ninsights/a.md\n`, `[]`, true, false},
		"only a bug is assigned":  {"read", `insights/a.md\n`, `[{"number":3,"body":"### What did you do?"}]`, true, false},
		"GitHub does not say who": {"fails", `insights/a.md\n`, `[]`, false, true},
		"outline agreed":          {"read", `insights/a.md\n`, `[{"number":3,"body":"a bug"},{"number":12,"body":"### Title\n\nA day\n\n### What will it say?\n\nWords"}]`, false, false},
		"code only":               {"read", `internal/insights/a.go\n`, `[]`, false, false},
		"written by a maintainer": {"admin", `insights/a.md\n`, `[]`, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			calls := filepath.Join(dir, "calls")
			if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", filepath.Join(root, ".github", "articles.sh"), "7", "ada")
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "GH_REPO=example/code", "CALLS="+calls, "ROLE="+c.role, "FILES="+c.files, "ISSUES="+c.issues)
			if out, err := cmd.CombinedOutput(); (err != nil) != c.stopped {
				t.Fatalf("%v: %s", err, out)
			}
			b, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(string(b), "pr close 7"); got != c.closed {
				t.Errorf("closed is %v, want %v:\n%s", got, c.closed, b)
			}
		})
	}
	if !strings.Contains(fields(t, "7-article.yml"), "label: What will it say?\n") {
		t.Error("the script looks for a question the form no longer asks")
	}
	b, err := os.ReadFile(filepath.Join(root, ".github", "articles.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"6-page.yml", "7-article.yml"} {
		fields(t, file)
		if !strings.Contains(string(b), "template="+file) {
			t.Errorf("the reply does not lead to %s", file)
		}
	}
}
