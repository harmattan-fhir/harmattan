// Package site makes Harmattan's documentation and public website from the documents in this project.
// The same pages open from "harmattan serve", where examples can be changed, and as plain files on the web.
package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/harmattan-fhir/harmattan/api"
	"github.com/harmattan-fhir/harmattan/deploy"
	"github.com/harmattan-fhir/harmattan/docs"
	"github.com/harmattan-fhir/harmattan/internal/changes"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/insights"
	"github.com/harmattan-fhir/harmattan/internal/issues"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/plans"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Site is one build.
type Site struct {
	Engine   *engine.Engine
	Version  string
	Base     string // the public address, such as https://harmattan.example.org. Empty when served by the program
	Source   string // where the code is, once it is public
	Menu     func(here, root string) []look.Link
	Side     func(root string) []look.Link // the buttons at the end of the website's bar
	Proof    *Proof                        // logos, numbers and quotes, shown only when given
	Pictures map[string][]byte             // the Screens, by name
	Catalog  string                        // the address of the MCP catalogue, for the site that has one
	Live     bool                          // examples can be changed and checked, because the program is running

	cases    []patients.Situation
	pages    []*page
	files    map[string]string  // a source file, and the page or file it becomes under docs/
	Changes  []changes.Release  // from CHANGELOG.md
	Roadmap  plans.Roadmap      // from ROADMAP.md
	Insights []insights.Article // from insights/, newest first
	People   map[string][]byte  // the authors' pictures, by file name
	Plain    []string           // links that lead to nothing public, shown as plain text
}

// page is one document. Its Markdown is the only source, for people and for agents.
type page struct {
	Slug, Group, Title, About string
	From                      string // the file it was written in, or "" when it is made from a rule
	Icon                      string // a line drawing, 24 by 24
	Text                      string
	Heads                     []heading
	Body                      string
	Pack                      bool // a rule that came from a rule pack, and not from Harmattan
}

// The order here is the order readers see.
var written = []page{
	{Slug: "what-is-harmattan", Icon: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.500 9.500a2.500 2.500 0 1 1 3.500 2.300c-.700.300-1 .800-1 1.700M12 16.500v.010", Group: "Start here", From: "docs/what-is-harmattan.md", About: "What Harmattan does, who it is for and the words we use, for readers who are not technical."},
	{Slug: "start", Icon: "M12 3c4 2.500 5.500 6.500 4.500 11.500L14 17h-4l-2.500-2.500C6.500 9.500 8 5.500 12 3zM12 10h.01M7.500 12 5 15v4l3-2M16.500 12l2.500 3v4l-3-2M12 17v4", Group: "Start here", From: "docs/start.md", About: "Go from nothing to your first answer in a few minutes, without an account."},
	{Slug: "demo-clinic", Icon: "M4 20V9l8-5 8 5v11zM12 10v6M9 13h6", Group: "Start here", From: "docs/demo-clinic.md", About: "Watch a pretend clinic use Harmattan all day, with invented patients and a network that fails."},
	{Slug: "install", Icon: "M12 3v12M7 11l5 5 5-5M4 20h16", Group: "Start here", From: "docs/install.md", About: "Put Harmattan on your computer or a server, keep it up to date, or fix an install."},
	{Slug: "answers", Icon: "M4 12l5 5L20 6", Group: "Start here", From: "docs/answers.md", About: "What accept, flag, reject and not fully checked mean, and what to do after each."},
	{Slug: "files", Icon: "M6 3h8l4 4v14H6zM14 3v4h4M9 12h6M9 16h6", Group: "Start here", From: "docs/files.md", About: "Which files you can check, including a patient or vaccine register in Excel."},
	{Slug: "exercises", Icon: "M3 9l9-4 9 4-9 4zM7 11v5c3 2 7 2 10 0v-5", Group: "Start here", From: "docs/exercises/README.md", About: "Learn FHIR with eight short exercises on Nigerian health records."},
	{Slug: "exercise-answers", Group: "Start here", From: "docs/exercises/answers.md", About: "Answers to the Harmattan exercises, with the reason for each."},
	{Slug: "put-to-work", Icon: "M6 4v11M6 21a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM18 9a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM18 9c0 5-4 7-9 8", Group: "Test your software", From: "deploy/README.md", About: "Check every code change in GitHub, GitLab or Jenkins, a running test system, or records as they move."},
	{Slug: "practice-server", Icon: "M4 5h16v6H4zM4 13h16v6H4zM8 8h.01M8 16h.01", Group: "Test your software", From: "docs/practice-server.md", About: "A pretend national exchange that fails on purpose, so you can see what your software does."},
	{Slug: "clinic-simulator", Icon: "M13 3 5 14h6l-1 7 8-11h-6z", Group: "Test your software", From: "docs/clinic-simulator.md", About: "Act out power cuts, repeated records and late changes on your test system."},
	{Slug: "readiness", Icon: "M6 3h9l4 4v14H6zM9 13l2 2 4-4", Group: "Test your software", From: "docs/readiness.md", About: "See what your software can already show for Nigerian certification, and what is missing."},
	{Slug: "openmrs", Icon: "M5 4h14v16H5zM12 8v8M8 12h8", Group: "Test your software", From: "deploy/openmrs.md", About: "Test an OpenMRS system with unusual patients, power cuts and repeated records."},
	{Slug: "agents", Icon: "M7 8h10v9H7zM12 8V4M9.500 12h.01M14.500 12h.01M4 12v2M20 12v2", Group: "Test your software", From: "docs/agents.md", About: "Let an AI coding assistant check its own work, with rules it cannot change."},
	{Slug: "shared", Icon: "M9 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM3 19c0-3 3-5 6-5s6 2 6 5M16 5a3 3 0 0 1 0 6M18 14c2 1 3 3 3 5", Group: "Test your software", From: "docs/shared.md", About: "One page for everyone on a team, with sign-in, history and backup."},
	{Slug: "rule-packs", Icon: "M12 3l8 4v10l-8 4-8-4V7zM4 7l8 4 8-4M12 11v10", Group: "Rules", From: "docs/rule-packs.md", About: "Add rules for your programme or state, without writing a program."},
	{Slug: "medicines-and-insurance", Icon: "M9 4h6a4 4 0 0 1 4 4v8a4 4 0 0 1-4 4H9a4 4 0 0 1-4-4V8a4 4 0 0 1 4-4zM12 9v6M9 12h6", Group: "Rules", From: "docs/medicines-and-insurance.md", About: "Find a medicine given to the wrong patient, or a claim for cover that has ended."},
	{Slug: "places-and-names", Icon: "M12 21c5-6 7-9 7-12a7 7 0 0 0-14 0c0 3 2 6 7 12zM12 11.500a2.500 2.500 0 1 0 0-5 2.500 2.500 0 0 0 0 5z", Group: "Rules", From: "docs/places-and-names.md", About: "Find a ward in the wrong local government area, and a patient registered twice."},
	{Slug: "commands", Icon: "M5 7l5 5-5 5M12 18h7", Group: "Reference", From: "docs/commands.md", About: "Every Harmattan command and its options."},
	{Slug: "api", Icon: "M8 7l-5 5 5 5M16 7l5 5-5 5M14 5l-4 14", Group: "Reference", From: "docs/api.md", About: "How other software can call Harmattan over HTTP, with OpenAPI 3.1 files."},
	{Slug: "library", Icon: "M5 4h11a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3zM5 17a3 3 0 0 1 3-3h11", Group: "Reference", From: "docs/library.md", About: "How to check FHIR records from your own Go program or tests."},
	{Slug: "architecture", Icon: "M9 4h6v5H9zM3 15h6v5H3zM15 15h6v5h-6zM12 9v3M6 15v-3h12v3", Group: "How it is made", From: "docs/architecture.md", About: "How the parts of Harmattan fit together, and why."},
	{Slug: "security", Icon: "M12 3l8 3v6c0 5-4 8-8 9-4-1-8-4-8-9V6zM9 12l2 2 4-4", Group: "How it is made", From: "docs/security.md", About: "What happens to your records, and the Nigerian law we considered."},
	{Slug: "usage-counts", Icon: "M5 20V10M12 20V4M19 20v-7", Group: "How it is made", From: "docs/usage-counts.md", About: "What Harmattan counts on your computer, and what it never keeps."},
}

// Groups of rules, by the start of the code.
var sections = []struct{ Title, About, Prefix string }{
	{"Vaccines", "Doses, dates, lots and vaccine names.", "NG-VAX-"},
	{"Medicines", "Prescriptions and medicine handed over.", "NG-MED-"},
	{"Insurance", "Cover and claims.", "NG-INS-"},
	{"Diagnoses", "The code lists used for diagnoses.", "NG-DIAG-"},
	{"Lab results", "The code lists used for laboratory tests.", "NG-LAB-"},
	{"The FHIR standard", "What the health standard itself asks.", "FHIR-"},
	{"Patients and places", "IDs, phones, names, dates and addresses.", "NG-"},
}

func section(code string) int {
	return slices.IndexFunc(sections, func(s struct{ Title, About, Prefix string }) bool { return strings.HasPrefix(code, s.Prefix) })
}

// Files is a finished site: each path and what it holds.
type Files map[string][]byte

// Docs builds the documentation only, for the program to serve.
func (s *Site) Docs() (Files, error) {
	out := Files{}
	if err := s.prepare(out); err != nil {
		return nil, err
	}
	for i, p := range s.pages {
		if err := s.write(out, i, p); err != nil {
			return nil, err
		}
	}
	return out, s.index(out)
}

func (s *Site) prepare(out Files) error {
	s.cases = patients.Situations()
	s.files = map[string]string{}
	for _, dir := range []struct {
		at string
		in fs.FS
	}{{"docs", docs.Files}, {"deploy", deploy.Files}, {"api", api.Files}} {
		err := fs.WalkDir(dir.in, ".", func(name string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			from := path.Join(dir.at, name)
			b, err := fs.ReadFile(dir.in, name)
			if err != nil {
				return err
			}
			if path.Ext(name) != ".md" {
				s.files[from] = "files/" + path.Base(name)
				out["docs/files/"+path.Base(name)] = b
				return nil
			}
			if i := slices.IndexFunc(written, func(p page) bool { return p.From == from }); i >= 0 {
				s.files[from] = written[i].Slug
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for _, p := range written {
		var in fs.FS = docs.Files
		if strings.HasPrefix(p.From, "deploy/") {
			in = deploy.Files
		}
		b, err := fs.ReadFile(in, strings.SplitN(p.From, "/", 2)[1])
		if err != nil {
			return err
		}
		p.Text = string(b)
		if len(s.pages) > 0 && s.pages[len(s.pages)-1].Group != p.Group && p.Group == "Rules" {
			s.pages = append(s.pages, s.ruleList())
		}
		s.pages = append(s.pages, &p)
	}
	for _, set := range [][]rules.Rule{s.Engine.Pack.Rules, s.Engine.FHIR().Rules} {
		for _, r := range set {
			s.pages = append(s.pages, s.rulePage(r))
		}
	}
	for _, p := range s.pages {
		if p.Title = first(p.Text); p.Title == "" {
			return fmt.Errorf("%s has no title", p.Slug)
		}
	}
	return nil
}

func first(text string) string {
	for l := range strings.Lines(text) {
		if strings.HasPrefix(l, "# ") {
			return bare(strings.TrimSpace(l[2:]))
		}
	}
	return ""
}

var said = map[rules.Answer]string{rules.Reject: "Reject", rules.Flag: "Accept with a flag", rules.NotChecked: "Not fully checked"}

func (s *Site) ruleList() *page {
	var b strings.Builder
	b.WriteString("# Every rule\n\nEach rule has its own page: why it exists, how to fix what it found, its source, and an invented record that sets it off.\n")
	order := []int{4, 0, 1, 2, 3}
	for _, n := range order {
		fmt.Fprintf(&b, "\n## %s\n%s\n\n| Rule | Answer | Code |\n|---|---|---|\n", sections[n].Title, sections[n].About)
		for _, set := range [][]rules.Rule{s.Engine.Pack.Rules, s.Engine.FHIR().Rules} {
			for _, r := range set {
				if section(r.Code) == n {
					fmt.Fprintf(&b, "| [%s](rules/%s) | %s | `%s` |\n", r.Title, strings.ToLower(r.Code), said[r.Answer], r.Code)
				}
			}
		}
	}
	return &page{Slug: "rules", Group: "Rules", Icon: "M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2", Text: b.String(), About: fmt.Sprintf("All %d Harmattan rules for Nigerian health records, and the FHIR checks beside them.", len(s.Engine.Pack.Rules))}
}

func (s *Site) rulePage(r rules.Rule) *page {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n**Fix:** %s\n\n", r.Title, r.Why, r.Fix)
	best := -1
	for i, c := range s.cases {
		if slices.Contains(c.Rules, r.Code) && (best < 0 || len(c.Rules) < len(s.cases[best].Rules)) {
			best = i
		}
	}
	if best >= 0 {
		fmt.Fprintf(&b, "## See it happen\n%s. The marked lines are the ones the rule is about.\n\n```json case=%s\n```\n\n", s.cases[best].Title, s.cases[best].Code)
	}
	review := map[string]string{"reviewed": r.ReviewedBy}[r.Review]
	fmt.Fprintf(&b, "## About this rule\n| | |\n|---|---|\n| Code | `%s` |\n| Answer | %s |\n| Source | %s |\n", r.Code, said[r.Answer], r.Source)
	if review != "" {
		fmt.Fprintf(&b, "| Reviewed by | %s |\n", review)
	}
	if r.Date != "" {
		fmt.Fprintf(&b, "| Last changed | %s |\n", r.Date)
	}
	fmt.Fprintf(&b, "\n```bash\nharmattan explain %s\n```\n", r.Code)
	if r.From != "" {
		b.WriteString("\nThis rule comes from a rule pack. If you disagree with it, tell whoever gave you the pack.\n")
	} else if strings.HasPrefix(r.Code, "NG-") {
		b.WriteString("\nThink it is wrong? [Write it up](commands.md#wrong) with an invented example.\n")
	}
	return &page{Pack: r.From != "", Slug: "rules/" + strings.ToLower(r.Code), Group: "Rules", Text: b.String(), About: r.Code + ": " + r.Why + " How to fix it, its source, and an example."}
}

var drawn = regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`)

// root leads from a page back to the top of the site, and up leads back to docs/.
func (p *page) root() string { return "../" + p.up() }
func (p *page) up() string   { return strings.Repeat("../", strings.Count(p.Slug, "/")) }

// find turns a link in a document into one between pages. ext is ".md" for the plain copies.
func (s *Site) find(p *page, to, ext string) (string, bool) {
	if strings.HasPrefix(to, "#") || strings.HasPrefix(to, "https://") {
		return to, true
	}
	name, at, _ := strings.Cut(to, "#")
	if at != "" {
		at = "#" + at
	}
	if name == "rules/" || strings.HasPrefix(name, "rules/") { // written by us, above
		return p.up() + strings.TrimSuffix(name, "/") + ext + at, true
	}
	from := "docs"
	if p.From != "" {
		from = path.Dir(p.From)
	}
	if there, ok := s.files[path.Join(from, name)]; ok {
		if strings.HasPrefix(there, "files/") {
			ext = ""
		}
		return p.up() + there + ext + at, true
	}
	if !slices.Contains(s.Plain, to) {
		s.Plain = append(s.Plain, to)
	}
	return "", false
}

func (s *Site) write(out Files, i int, p *page) error {
	n := 0
	md := markdown{link: func(to string) (string, bool) { return s.find(p, to, "") }, try: func(set []example) (string, error) {
		n++
		return s.try(fmt.Sprintf("try%d", n), p.up()+"rules/", set)
	}, rule: func(code string) (string, bool) {
		slug := "rules/" + strings.ToLower(code)
		known := slices.ContainsFunc(s.Engine.Pack.Rules, func(r rules.Rule) bool { return r.Code == code })
		return p.up() + slug, known && p.Slug != slug
	}, size: func(to string) (out [2]string) {
		b, _ := docs.Files.ReadFile(to)
		if m := drawn.FindSubmatch(b); m != nil {
			out = [2]string{string(m[1]), string(m[2])}
		}
		return out
	}}
	if err := md.render(p.Text); err != nil {
		return fmt.Errorf("%s: %w", p.Slug, err)
	}
	p.Heads, p.Body = md.heads, md.out.String()
	plain, err := s.plain(p)
	if err != nil {
		return fmt.Errorf("%s: %w", p.Slug, err)
	}
	out["docs/"+p.Slug+".md"] = []byte(plain)
	var body bytes.Buffer
	v := map[string]any{"P": p, "Body": template.HTML(p.Body), "Nav": s.contents(p), "Up": p.up(), "Live": s.Live, "File": path.Base(p.Slug) + ".md", "Rule": strings.HasPrefix(p.Slug, "rules/"), "Edit": "", "Report": "", "Disagree": ""}
	if s.Source != "" {
		if p.From != "" {
			v["Edit"] = s.Source + "/edit/main/" + p.From
		}
		if !p.Pack { // Harmattan did not write it, and its title may be private
			v["Report"] = issues.Page(s.Source, p.Title)
		}
		if code, ok := strings.CutPrefix(p.Slug, "rules/"); ok && !p.Pack {
			v["Disagree"] = issues.Rule(s.Source, strings.ToUpper(code))
		}
	}
	if !strings.HasPrefix(p.Slug, "rules/") {
		main := slices.DeleteFunc(slices.Clone(s.pages), func(x *page) bool { return strings.HasPrefix(x.Slug, "rules/") })
		at := slices.Index(main, p)
		if at > 0 {
			v["Before"] = main[at-1]
		}
		if at+1 < len(main) {
			v["After"] = main[at+1]
		}
	}
	if err := docView.Execute(&body, v); err != nil {
		return err
	}
	return s.put(out, "docs/"+p.Slug, "docs/"+p.Slug+".md", look.Page{Title: p.Title + " | Harmattan", Description: p.About, Root: p.root(), Body: template.HTML(body.String()), Version: look.Short(s.Version), Menu: s.Menu(here(p), p.root()), Scripts: []string{"docs.js"}})
}

func here(p *page) string {
	at, _, _ := strings.Cut(p.Slug, "/")
	return "docs/" + at
}

// put writes one HTML page and tells search engines and agents what it needs.
func (s *Site) put(out Files, name, plain string, p look.Page) error {
	p.Home = p.Root
	if p.Home == "" {
		p.Home = "./"
	}
	var head strings.Builder
	if plain != "" {
		fmt.Fprintf(&head, `<link rel="alternate" type="text/markdown" href="%s" title="This page as Markdown">`, p.Root+plain)
	}
	if s.Base != "" {
		head.WriteString(policy)
		if name != "404" {
			at := template.HTMLEscapeString(s.Base + address(name))
			fmt.Fprintf(&head, `<link rel="canonical" href="%s"><meta property="og:url" content="%s">`, at, at)
		}
		if s.Catalog != "" {
			fmt.Fprintf(&head, `<link rel="ai-catalog" href="%s" type="application/ai-catalog+json">`, template.HTMLEscapeString(s.Catalog))
		}
		kind := "website"
		if strings.HasPrefix(name, "insights/") {
			kind = "article"
		}
		title, about := template.HTMLEscapeString(strings.TrimSuffix(p.Title, " | Harmattan")), template.HTMLEscapeString(p.Description)
		fmt.Fprintf(&head, `<meta property="og:type" content="%s"><meta property="og:site_name" content="Harmattan"><meta property="og:title" content="%s"><meta property="og:description" content="%s"><meta property="og:image" content="%s/card.png"><meta property="og:image:width" content="1200"><meta property="og:image:height" content="630"><meta property="og:image:alt" content="Harmattan"><meta name="twitter:card" content="summary_large_image">`, kind, title, about, s.Base)
		p.Side = s.Side(p.Root)
		p.Changes = p.Root + "changelog"
		p.Styles = append([]string{"site.css"}, p.Styles...)
		p.Scripts = append([]string{"site.js"}, p.Scripts...)
	}
	p.Foot = s.foot(p.Root)
	p.Head = template.HTML(head.String()) + p.Head
	p.Styles = append([]string{"docs.css"}, p.Styles...)
	p.Data = map[string]string{"root": p.Root}
	if s.Base != "" {
		p.Data["asks"], p.Data["base"] = "yes", s.Base
	}
	if s.Live {
		p.Data["live"] = "yes"
	}
	var b bytes.Buffer
	if err := p.Write(&b); err != nil {
		return err
	}
	out[name+".html"] = b.Bytes()
	return nil
}

// policy lets a page load only the site's own files. It is in the page because GitHub Pages can't send it as a header.
const policy = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; upgrade-insecure-requests">`

// top is the site's first folder, such as "/harmattan/". The page for a missing address needs it, since it is shown anywhere.
func (s *Site) top() string {
	u, err := url.Parse(s.Base)
	if err != nil {
		return "/"
	}
	return strings.TrimSuffix(u.Path, "/") + "/"
}

// address is the path people and search engines see: no ".html", and "docs/index" is "docs/".
func address(name string) string {
	if name == "index" || strings.HasSuffix(name, "/index") {
		name = strings.TrimSuffix(name, "index")
	}
	return "/" + name
}

func (s *Site) foot(root string) []look.Group {
	d := root + "docs/"
	project := []look.Link{{Text: "How it works", Href: d + "architecture"}, {Text: "Add your own rules", Href: d + "rule-packs"}, {Text: "Go library", Href: d + "library"}}
	trust := []look.Link{{Text: "Security and privacy", Href: d + "security"}, {Text: "What it counts", Href: d + "usage-counts"}}
	if s.Base != "" { // pages that only the website has
		project = []look.Link{{Text: "Insights", Href: root + "insights"}, {Text: "Changelog", Href: root + "changelog"}, {Text: "Roadmap", Href: root + "roadmap"}, {Text: "Support", Href: root + "support"}, {Text: "How it works", Href: d + "architecture"}}
		trust = append(trust, look.Link{Text: "For agents: llms.txt", Href: root + "llms.txt"})
	}
	if s.Source != "" {
		project = append(project, look.Link{Text: "Source code", Href: s.Source}, look.Link{Text: "Report a problem", Href: issues.All(s.Source)})
	}
	return []look.Group{
		{Title: "Product", Links: []look.Link{{Text: "What is Harmattan?", Href: d + "what-is-harmattan"}, {Text: "Quick start", Href: d + "start"}, {Text: "CI pipelines", Href: d + "put-to-work"}, {Text: "Practice server", Href: d + "practice-server"}, {Text: "Clinic simulator", Href: d + "clinic-simulator"}, {Text: "AI agents", Href: d + "agents"}}},
		{Title: "Learn", Links: []look.Link{{Text: "Documentation", Href: d}, {Text: "Every rule", Href: d + "rules"}, {Text: "What the answers mean", Href: d + "answers"}, {Text: "Commands", Href: d + "commands"}, {Text: "Exercises", Href: d + "exercises"}}},
		{Title: "Project", Links: project},
		{Title: "Trust", Links: trust},
	}
}

type menu struct {
	Title string
	Links []look.Link
}

// contents is the list on the left. Rule pages sit under "Every rule", so the list stays short.
func (s *Site) contents(now *page) []menu {
	var out []menu
	for _, p := range s.pages {
		if strings.HasPrefix(p.Slug, "rules/") && p != now {
			continue
		}
		text := p.Title
		if strings.HasPrefix(p.Slug, "rules/") {
			text = strings.ToUpper(path.Base(p.Slug))
		}
		at := slices.IndexFunc(out, func(m menu) bool { return m.Title == p.Group })
		if at < 0 {
			at, out = len(out), append(out, menu{Title: p.Group})
		}
		l := look.Link{Text: text, Href: now.up() + p.Slug, Here: p == now}
		if p == now && strings.HasPrefix(p.Slug, "rules/") { // right after "Every rule"
			out[at].Links = slices.Insert(out[at].Links, 1, l)
			continue
		}
		out[at].Links = append(out[at].Links, l)
	}
	return out
}

// index is the documentation's first page, with search, and the list that search reads.
func (s *Site) index(out Files) error {
	type entry struct {
		Title string   `json:"t"`
		Href  string   `json:"u"`
		About string   `json:"a"`
		Group string   `json:"g"`
		Heads []string `json:"h"`
		Words string   `json:"k"` // every word on the page, once
	}
	var list []entry
	for _, p := range s.pages {
		e := entry{p.Title, p.Slug, p.About, p.Group, []string{}, words(p.Text)}
		for _, h := range p.Heads {
			e.Heads = append(e.Heads, h.Text)
		}
		list = append(list, e)
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	out["docs/search.json"] = b
	var body bytes.Buffer
	top := &page{Slug: "index"}
	var groups []map[string]any
	for _, m := range s.contents(top) {
		var in []*page
		for _, p := range s.pages {
			if p.Group == m.Title && !strings.HasPrefix(p.Slug, "rules/") && p.Slug != "exercise-answers" {
				in = append(in, p)
			}
		}
		groups = append(groups, map[string]any{"Title": m.Title, "Pages": in})
	}
	if err := docHome.Execute(&body, map[string]any{"Groups": groups, "Live": s.Live}); err != nil {
		return err
	}
	return s.put(out, "docs/index", "", look.Page{Title: "Documentation | Harmattan", Description: "Guides, rules and reference for testing health software on Nigerian situations with Harmattan.", Root: "../", Body: template.HTML(body.String()), Version: look.Short(s.Version), Menu: s.Menu("docs", "../"), Scripts: []string{"docs.js"}})
}

var word = regexp.MustCompile(`[\p{L}\p{N}]{2,}`)

func words(text string) string {
	all := word.FindAllString(strings.ToLower(text), -1)
	slices.Sort(all)
	return strings.Join(slices.Compact(all), " ")
}

// plain is the page as Markdown, with working links and the answers written out.
func (s *Site) plain(p *page) (string, error) {
	var b strings.Builder
	lines, code := strings.Split(p.Text, "\n"), false
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if f := fence.FindStringSubmatch(l); f != nil && !code && f[2] != "" {
			var body []string
			for i++; i < len(lines) && lines[i] != "```"; i++ {
				body = append(body, lines[i])
			}
			x := example{Record: strings.Join(body, "\n")}
			if c := byCase.FindStringSubmatch(f[2]); c != nil {
				x.Case = c[1]
			} else if t := titled.FindStringSubmatch(f[2]); t != nil {
				x.Title = t[1]
				fmt.Fprintf(&b, "%s:\n\n", x.Title)
			}
			x, err := s.run(x)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "```json\n%s\n```\n\n%s\n\n", x.Record, x.told())
			continue
		}
		if strings.HasPrefix(l, "```") {
			code = !code
		}
		if !code {
			l = linked.ReplaceAllStringFunc(l, func(m string) string {
				at := strings.LastIndex(m, "](")
				if to, ok := s.find(p, m[at+2:len(m)-1], ".md"); ok {
					return m[:at+2] + to + ")"
				}
				return m[1:at]
			})
		}
		b.WriteString(l + "\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n", nil
}

// ServeHTTP answers the way the public host does: no ".html" in addresses.
func (f Files) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if strings.HasSuffix(r.URL.Path, "/") {
		name = strings.TrimPrefix(name+"/index", "/")
	}
	for _, n := range []string{name + ".html", name} {
		if b, ok := f[n]; ok && !strings.HasPrefix(name, "_") {
			w.Header().Set("Content-Type", look.Kind(n))
			_, _ = w.Write(b)
			return
		}
	}
	if name == "docs" {
		w.Header().Set("Location", "docs/") // from here, so it holds in any folder
		w.WriteHeader(http.StatusMovedPermanently)
		return
	}
	b, ok := f["404.html"]
	if !ok {
		b = []byte("There is no page here.")
	}
	w.Header().Set("Content-Type", map[bool]string{true: "text/html; charset=utf-8", false: "text/plain; charset=utf-8"}[ok])
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(b)
}
