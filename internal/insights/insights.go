// Package insights reads the articles in insights/. Each is one Markdown file, so anyone can propose one in a pull request.
package insights

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Article is one file. Text is what follows its first three lines.
type Article struct {
	Slug, Title, About string
	By                 []Author
	Date               time.Time
	Text               string
}

// Author is one person who wrote an article. Handle is their GitHub name, when they give one.
type Author struct {
	Name, Handle, Picture string // Picture is a file in insights/people/, or "" to show Initials
}

// Initials stand in for a picture.
func (a Author) Initials() string {
	words := strings.Fields(a.Name)
	first := []rune(words[0])[:1]
	if len(words) > 1 {
		first = append(first, []rune(words[len(words)-1])[0])
	}
	return strings.ToUpper(string(first))
}

// Names is every author, as a sentence says it.
func (a Article) Names() string {
	var all []string
	for _, p := range a.By {
		all = append(all, p.Name)
	}
	if n := len(all); n > 1 {
		return strings.Join(all[:n-1], ", ") + " and " + all[n-1]
	}
	return all[0]
}

// When is the date as people read it.
func (a Article) When() string { return a.Date.Format("2 January 2006") }

var (
	named  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	signed = regexp.MustCompile(`^By (.+) on (\d{1,2} [A-Z][a-z]+ \d{4})$`)
	person = regexp.MustCompile(`^([^@()]*[^@()\s])(?: \(@([A-Za-z0-9]+(?:-[A-Za-z0-9]+)*)\))?$`)
	target = regexp.MustCompile(`\]\(([^)\s]*)\)`)
)

// Read returns every article in the folder, newest first.
func Read(folder fs.FS) ([]Article, error) {
	names, err := fs.Glob(folder, "*.md")
	if err != nil {
		return nil, err
	}
	var all []Article
	for _, n := range names {
		b, err := fs.ReadFile(folder, n)
		if err != nil {
			return nil, err
		}
		a, err := Parse(strings.TrimSuffix(path.Base(n), ".md"), string(b))
		if err != nil {
			return nil, fmt.Errorf("insights/%s: %w", n, err)
		}
		for i, p := range a.By {
			for _, kind := range []string{"jpg", "png", "webp"} {
				name := strings.ToLower(p.Handle) + "." + kind
				if f, err := fs.Stat(folder, "people/"+name); p.Handle != "" && err == nil {
					if f.Size() > 60<<10 {
						return nil, fmt.Errorf("insights/people/%s is over 60 KB. Make it 160 by 160", name)
					}
					a.By[i].Picture = name
				}
			}
		}
		all = append(all, a)
	}
	slices.SortFunc(all, func(a, b Article) int { return cmp.Or(b.Date.Compare(a.Date), cmp.Compare(a.Slug, b.Slug)) })
	return all, nil
}

// Parse reads one article and says what is wrong with it, if anything.
func Parse(slug, text string) (Article, error) {
	a := Article{Slug: slug}
	if !named.MatchString(slug) {
		return a, fmt.Errorf("name the file in small letters, numbers and hyphens, such as a-day-at-the-clinic.md")
	}
	lines := strings.SplitN(strings.ReplaceAll(text, "\r\n", "\n"), "\n", 4)
	if len(lines) < 4 || !strings.HasPrefix(lines[0], "# ") || strings.TrimSpace(lines[1]) == "" {
		return a, fmt.Errorf("start with a title after #, then one line that says what the article is about, then its author and date")
	}
	a.Title, a.About, a.Text = strings.TrimSpace(lines[0][2:]), strings.TrimSpace(lines[1]), strings.TrimSpace(lines[3])
	m := signed.FindStringSubmatch(strings.TrimSpace(lines[2]))
	if m == nil {
		return a, fmt.Errorf("write the third line as: By Ada Okafor (@ada-okafor) and Musa Bello on 30 December 2026")
	}
	var err error
	if a.Date, err = time.Parse("2 January 2006", m[2]); err != nil {
		return a, fmt.Errorf("%s is not a date", m[2])
	}
	for _, p := range strings.Split(strings.ReplaceAll(m[1], " and ", ", "), ", ") {
		who := person.FindStringSubmatch(p)
		if who == nil {
			return a, fmt.Errorf("%q is not a name. Write it as Ada Okafor, or Ada Okafor (@ada-okafor) with a GitHub name", p)
		}
		a.By = append(a.By, Author{Name: who[1], Handle: who[2]})
	}
	if a.Text == "" {
		return a, fmt.Errorf("the article has no text")
	}
	var prose []string // a command or an example may hold a # or any link
	code := false
	for _, l := range strings.Split(a.Text, "\n") {
		if strings.HasPrefix(l, "```") {
			code = !code
			continue
		}
		if code {
			continue
		}
		if strings.HasPrefix(l, "# ") {
			return a, fmt.Errorf("%q is a second title. Start a section with ##", l)
		}
		prose = append(prose, l)
	}
	for _, m := range target.FindAllStringSubmatch(strings.Join(prose, "\n"), -1) {
		if !strings.HasPrefix(m[1], "https://") {
			return a, fmt.Errorf("the link %q would break on GitHub or on the website. Write the whole address, starting with https", m[1])
		}
	}
	return a, nil
}
