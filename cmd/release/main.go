// Command release keeps one version everywhere. The changelog says what it is; no other file is edited by hand.
//
//	go run ./cmd/release 1.1.0         date the changelog's unreleased changes and write 1.1.0 into every file
//	go run ./cmd/release -notes 1.1.0  check that every file agrees, then print the notes for GitHub
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/changes"
)

// files name the version of Harmattan that people copy or see. A test finds any that is missing here.
var files = []string{
	"cmd/harmattan/main.go", "Dockerfile", "server.json", "CITATION.cff", "README.md", "CONTRIBUTING.md", ".github/SECURITY.md", "docs/install.md",
	"docs/start.md", "docs/agents.md", "docs/demo-clinic.md", "internal/site/home.go",
	"deploy/team.yml", "deploy/compose.yml", "deploy/kubernetes.yml", "deploy/github-actions.yml", "deploy/gitlab-ci.yml",
	"deploy/install.sh", "deploy/install.ps1",
}

func main() {
	log.SetFlags(0)
	only := flag.Bool("notes", false, "check, and print the notes for GitHub")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("name one version, such as 1.1.0")
	}
	version := strings.TrimPrefix(flag.Arg(0), "v")
	if *only {
		text, err := notes(".", version)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Print(text)
		return
	}
	if err := prepare(".", version, time.Now().Format(time.DateOnly)); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Every file now says %s. Look at the changes, then merge them and push the tag v%s.\n", version, version)
}

func latest(root string) (string, changes.Release, error) {
	b, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		return "", changes.Release{}, err
	}
	all, err := changes.Parse(string(b))
	if err != nil {
		return "", changes.Release{}, err
	}
	return string(b), all[0], nil
}

func whole(version string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\d.])` + regexp.QuoteMeta(version) + `($|[^\d.]|\.\D)`)
}

func prepare(root, version, date string) error {
	text, was, err := latest(root)
	if err != nil {
		return err
	}
	if err := agree(root, was.Version); err != nil {
		return err
	}
	if text, err = changes.Start(text, version, date); err != nil {
		return err
	}
	old := whole(was.Version)
	for _, f := range files {
		p := filepath.Join(root, f)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for old.Match(b) && version != was.Version { // twice, when two stand side by side
			b = old.ReplaceAll(b, []byte("${1}"+version+"${2}"))
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(root, "CHANGELOG.md"), []byte(text), 0o644)
}

// agree reports every listed file that doesn't name this version, or that names an image or download of another.
func agree(root, version string) error {
	here, named := whole(version), regexp.MustCompile(`harmattan[:_](\d+\.\d+\.\d+)`)
	var bad []string
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return err
		}
		ok := here.Match(b)
		for _, m := range named.FindAllSubmatch(b, -1) {
			ok = ok && string(m[1]) == version
		}
		if !ok {
			bad = append(bad, f)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("the changelog says %s, but these files say something else: %s", version, strings.Join(bad, ", "))
	}
	return nil
}

func notes(root, version string) (string, error) {
	_, r, err := latest(root)
	if err != nil {
		return "", err
	}
	if r.Version != version || r.Date == "" {
		return "", fmt.Errorf("the changelog's newest release is %s (%s), not %s. Run go run ./cmd/release %s first", r.Version, r.When(), version, version)
	}
	if err := agree(root, version); err != nil {
		return "", err
	}
	return fmt.Sprintf(`%s

### Get it
- Already installed: %[2]sharmattan update%[2]s
- New: [install it](https://harmattan-fhir.github.io/harmattan/docs/install), or pull %[2]sghcr.io/harmattan-fhir/harmattan:%[3]s%[2]s
- Check a file: %[2]sgh attestation verify <file> --repo harmattan-fhir/harmattan%[2]s
`, r.Text, "`", version), nil
}
