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
	const gh = `#!/bin/sh
echo "$*" >> "$CALLS"
case "$*" in
  *collaborators/ada/permission*) echo "$ROLE" ;;
  *pulls/7/files*) printf "$FILES" ;;
  "issue list --assignee ada"*) printf "$AGREED" ;;
  "pr close 7 "*) ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac
`
	for name, c := range map[string]struct {
		role, files, agreed string
		closed              bool
	}{
		"no outline":              {"read", `insights/a.md\n`, "", true},
		"moved out of insights":   {"read", `docs/a.md\ninsights/a.md\n`, "", true},
		"outline agreed":          {"read", `insights/a.md\n`, `12\n`, false},
		"code only":               {"read", `internal/insights/a.go\n`, "", false},
		"written by a maintainer": {"admin", `insights/a.md\n`, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			calls := filepath.Join(dir, "calls")
			if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("sh", filepath.Join(root, ".github", "articles.sh"), "7", "ada")
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "GH_REPO=example/code", "CALLS="+calls, "ROLE="+c.role, "FILES="+c.files, "AGREED="+c.agreed)
			if out, err := cmd.CombinedOutput(); err != nil {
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
