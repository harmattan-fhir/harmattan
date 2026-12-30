package issues

import (
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const root = "../.."

func fields(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, ".github", "ISSUE_TEMPLATE", file))
	if err != nil {
		t.Fatalf("a link leads to a form that is not there: %s", file)
	}
	return string(b)
}

// GitHub shows an empty chooser for a form it does not know, and drops a field it does not know, both without saying so.
func TestEveryLinkMatchesItsForm(t *testing.T) {
	for _, link := range []string{Rule(Project, ""), Rule(Project, "NG-ID-001"), Page(Project, "Quick start & more"), Situation(Project), Bug(Project), Idea(Project)} {
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		text := fields(t, u.Query().Get("template"))
		for k := range u.Query() {
			if k != "template" && k != "title" && !strings.Contains(text, "\n    id: "+k+"\n") {
				t.Errorf("%s fills in %q, which the form does not have", link, k)
			}
		}
	}
}

// Links written by hand must lead to a form too. A bare list of issues, or a blank issue, leaves people to guess.
func TestLinksInPagesLeadToAForm(t *testing.T) {
	link := regexp.MustCompile(`harmattan-fhir/harmattan/issues[^)\s"'` + "`" + `]*`)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "internal" || d.Name() == "private" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, to := range link.FindAllString(string(b), -1) {
			_, end, _ := strings.Cut(to, "/issues")
			if end == "/new/choose" {
				continue
			}
			file, ok := strings.CutPrefix(end, "/new?template=")
			if !ok {
				t.Errorf("%s: %s does not lead to a form", path, to)
				continue
			}
			fields(t, file)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
