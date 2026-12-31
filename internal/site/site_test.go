package site

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/changes"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/insights"
	"github.com/harmattan-fhir/harmattan/internal/layer"
	"github.com/harmattan-fhir/harmattan/internal/look"
	"github.com/harmattan-fhir/harmattan/internal/plans"
)

func build(t *testing.T, proof *Proof) (*Site, Files) {
	t.Helper()
	e, err := engine.Load()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../ROADMAP.md")
	if err != nil {
		t.Fatal(err)
	}
	next, err := plans.Parse(string(b))
	if err != nil {
		t.Fatal(err)
	}
	articles, err := insights.Read(os.DirFS("../../insights"))
	if err != nil {
		t.Fatal(err)
	}
	people := map[string][]byte{}
	for _, a := range articles {
		for _, p := range a.By {
			if p.Picture != "" {
				if people[p.Picture], err = os.ReadFile("../../insights/people/" + p.Picture); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	s := &Site{Engine: e, Insights: articles, People: people, Version: "test", Roadmap: next, Base: "https://example.org/harmattan", Menu: Menu, Proof: proof, Pictures: map[string][]byte{}, Changes: []changes.Release{{Version: "1.2.0", Date: "2027-02-03", About: "Hello.", Groups: []changes.Group{{Name: "Fixed", News: []string{"A `thing` & more."}}}}}, Side: func(root string) []look.Link {
		return []look.Link{{Text: "Get started", Href: root + "docs/start"}}
	}}
	for _, n := range Screens {
		if s.Pictures[n], err = os.ReadFile("../../brand/screens/" + n); err != nil {
			t.Fatal(err)
		}
	}
	f, err := s.Public()
	if err != nil {
		t.Fatal(err)
	}
	f["card.png"] = []byte("x")
	return s, f
}

var (
	href  = regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	ids   = regexp.MustCompile(` id="([^"]+)"`)
	about = regexp.MustCompile(`<meta name="description" content="([^"]*)">`)
	title = regexp.MustCompile(`<title>([^<]*)</title>`)
	mdTo  = regexp.MustCompile(`\]\(([^)\s]+)\)`)
)

func TestWebsite(t *testing.T) {
	s, f := build(t, nil)
	open := func(at string) ([]byte, bool) {
		w := httptest.NewRecorder()
		f.ServeHTTP(w, httptest.NewRequest("GET", at, nil))
		return w.Body.Bytes(), w.Code == 200
	}
	titles, abouts := map[string]string{}, map[string]string{}
	for name, b := range f {
		if path.Ext(name) != ".html" {
			continue
		}
		page := string(b)
		if !strings.Contains(page, policy) {
			t.Errorf("%s has no content policy", name)
		}
		for _, bad := range []string{"ZgotmplZ", "<no value>", ` style="`, "onclick="} {
			if strings.Contains(page, bad) {
				t.Errorf("%s holds %q", name, bad)
			}
		}
		if n := strings.Count(page, "<h1"); n != 1 {
			t.Errorf("%s has %d main headings", name, n)
		}
		if n := strings.Count(page, `<main id="main"`); n != 1 {
			t.Errorf("%s has %d main parts", name, n)
		}
		if name != "404.html" {
			for what, seen := range map[*regexp.Regexp]map[string]string{title: titles, about: abouts} {
				m := what.FindStringSubmatch(page)
				if m == nil || m[1] == "" {
					t.Errorf("%s has no title or description", name)
				} else if other, ok := seen[m[1]]; ok {
					t.Errorf("%s and %s share %q", name, other, m[1])
				} else {
					seen[m[1]] = name
				}
			}
		}
		own := map[string]bool{}
		for _, m := range ids.FindAllStringSubmatch(page, -1) {
			if own[m[1]] {
				t.Errorf("%s uses the id %s twice", name, m[1])
			}
			own[m[1]] = true
		}
		here := "/" + strings.TrimSuffix(strings.TrimSuffix(name, ".html"), "index")
		for _, m := range href.FindAllStringSubmatch(page, -1) {
			to := m[1]
			if strings.HasPrefix(to, "https://") {
				if strings.HasPrefix(m[0], "src") {
					t.Errorf("%s loads %s from outside", name, to)
				}
				continue
			}
			to, at, _ := strings.Cut(to, "#")
			target := page
			if to != "" {
				full := to
				if !strings.HasPrefix(to, "/") {
					full = path.Join(path.Dir("/harmattan"+here+"x"), to)
					if strings.HasSuffix(to, "/") && full != "/" {
						full += "/"
					}
				}
				full, ok := strings.CutPrefix(full, "/harmattan")
				if !ok || !strings.HasPrefix(full, "/") {
					t.Errorf("%s leads to %s, outside the site's folder", name, to)
					continue
				}
				got, ok := open(full)
				if !ok {
					t.Errorf("%s leads to %s, which is not there", name, m[1])
				}
				target = string(got)
			}
			if at != "" && !strings.Contains(target, ` id="`+at+`"`) {
				t.Errorf("%s leads to %s, but that part is not there", name, m[1])
			}
		}
	}
	if b, ok := open("/docs/files/architecture.svg"); !ok || !bytes.Contains(f["docs/architecture.html"], []byte(`src="files/architecture.svg"`)) || bytes.Contains(b, []byte("href=")) {
		t.Error("the architecture picture is missing, or loads something")
	}
	slices.Sort(s.Plain)
	if len(s.Plain) > 0 {
		t.Errorf("links that became plain text: %v", s.Plain)
	}
	for name, b := range f { // agents must be able to follow every link too
		if path.Ext(name) != ".md" {
			continue
		}
		for _, m := range mdTo.FindAllStringSubmatch(string(b), -1) {
			to, _, _ := strings.Cut(m[1], "#")
			if to == "" || strings.HasPrefix(to, "https://") {
				continue
			}
			if _, ok := f[path.Join(path.Dir(name), to)]; !ok {
				t.Errorf("%s leads to %s, which is not there", name, m[1])
			}
		}
	}
	for _, r := range s.Engine.Pack.Rules {
		if b := f["docs/rules/"+strings.ToLower(r.Code)+".html"]; !bytes.Contains(b, []byte(`class="try"`)) || !bytes.Contains(b, []byte(">"+r.Code+"</a>")) {
			t.Errorf("%s has no page with an example that sets it off", r.Code)
		}
	}
	for l := range strings.Lines(string(f["sitemap.xml"])) {
		if at, ok := strings.CutPrefix(l, "<url><loc>"+s.Base); ok {
			if _, ok := open(strings.TrimSuffix(at, "</loc></url>\n")); !ok {
				t.Errorf("the sitemap names %s", at)
			}
		}
	}
	if !bytes.HasPrefix(f["install.sh"], []byte("#!/bin/sh\n")) || !bytes.Contains(f["install.ps1"], []byte("Install-Harmattan")) {
		t.Error("the one-line installers are not served")
	}
	if !json.Valid(f["docs/search.json"]) || !bytes.HasPrefix(f["llms.txt"], []byte("# Harmattan\n\n> ")) {
		t.Error("search.json or llms.txt is broken")
	}
	size := len(f["archivo.woff2"]) + len(f["img/check-phone.webp"]) // already compressed; the rest of the pictures load as they are reached
	for _, n := range []string{"index.html", "tokens.css", "app.css", "docs.css", "site.css", "home.css", "theme.js", "ui.js", "site.js", "docs.js", "favicon.svg"} {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		_, _ = z.Write(f[n])
		_ = z.Close()
		size += b.Len()
	}
	t.Logf("a first visit on a phone is about %d KB; the site is %d files", size>>10, len(f))
	if size > 250<<10 {
		t.Errorf("a first visit on a phone is %d KB; the limit is 250", size>>10)
	}
	if n := len(f["img/check.webp"]); n > 200<<10 {
		t.Errorf("the first picture is %d KB; the limit is 200", n>>10)
	}
}

// Only the site that has an MCP catalogue says where it is.
func TestCatalogLink(t *testing.T) {
	s, f := build(t, nil)
	for name, b := range f {
		if bytes.Contains(b, []byte("ai-catalog")) {
			t.Errorf("%s names a catalogue this site does not have", name)
		}
	}
	s.Catalog, s.pages = s.Base+"/ai-catalog.json", nil
	f, err := s.Public()
	if err != nil {
		t.Fatal(err)
	}
	want := `<link rel="ai-catalog" href="https://example.org/harmattan/ai-catalog.json" type="application/ai-catalog+json">`
	for name, b := range f {
		if path.Ext(name) == ".html" && bytes.Count(b, []byte(want)) != 1 {
			t.Errorf("%s does not say where the catalogue is", name)
		}
	}
}

// Every documentation page carries search, Ask AI and the version. Report and edit links wait for a public repository.
func TestDocsTools(t *testing.T) {
	s, f := build(t, nil)
	for name, b := range f {
		if path.Ext(name) != ".html" {
			continue
		}
		docs := strings.HasPrefix(name, "docs/")
		for _, id := range []string{`id="finder"`, `id="asker"`, `class="menu ver"`} {
			if bytes.Contains(b, []byte(id)) != docs {
				t.Errorf("%s: %s should be there only on documentation", name, id)
			}
		}
		if strings.HasPrefix(name, "docs/") && name != "docs/index.html" && bytes.Count(b, []byte(`data-open="asker" data-page`)) != 2 {
			t.Errorf("%s does not offer to ask about itself", name)
		}
		if tries, asks := bytes.Count(b, []byte(`<div class="out">`)), bytes.Count(b, []byte("data-about>")); tries != asks {
			t.Errorf("%s has %d answers and %d ways to ask about them", name, tries, asks)
		}
		if bytes.Contains(b, []byte("Suggest edits")) {
			t.Errorf("%s offers edits with no repository to edit", name)
		}
		if n := bytes.Count(b, []byte(`<details name="faq" open>`)); bytes.Contains(b, []byte(`class="asked"`)) && n != 1 {
			t.Errorf("%s opens %d questions, not one", name, n)
		}
	}

	if got := look.Short("1.12.3"); got != "v1.12" {
		t.Errorf("the version reads %s", got)
	}
	s.Source, s.pages, s.Proof = "https://code.example.org/harmattan", nil, nil
	f, err := s.Public()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Version 1.2.0", "3 February 2027", "<h3>Fixed</h3>", "<code>thing</code> &amp; more.", "https://code.example.org/harmattan/releases/tag/v1.2.0"} {
		if !bytes.Contains(f["changelog.html"], []byte(want)) {
			t.Errorf("the changelog page lacks %s", want)
		}
	}
	if !bytes.Contains(f["docs/openmrs.html"], []byte(`href="https://code.example.org/harmattan/edit/main/deploy/openmrs.md"`)) || !bytes.Contains(f["docs/rules/ng-id-001.html"], []byte("/issues/new?rule=NG-ID-001&amp;template=2-wrong-rule.yml")) || bytes.Contains(f["docs/rules/ng-id-001.html"], []byte("Suggest edits")) {
		t.Error("the report and edit links are wrong")
	}
}

// A developer can copy the first run straight from the top of the home page.
func TestHomeShowsTheFirstRun(t *testing.T) {
	_, f := build(t, nil)
	home := string(f["index.html"])
	run := regexp.MustCompile(`docker run --rm --network none ghcr\.io/harmattan-fhir/harmattan:[\d.]+ try`).FindString(home)
	if at := strings.Index(home, run); run == "" || at > strings.Index(home, `class="app-shot"`) {
		t.Error("the first run is not in the opening section")
	}
	if !strings.Contains(string(f["docs/start.md"]), run) {
		t.Errorf("the quick start does not have %q", run)
	}
}

// Open source sites link to their code with GitHub's logo, and the name says where the link goes.
func TestInsights(t *testing.T) {
	s, f := build(t, nil)
	if len(s.Insights) == 0 {
		t.Fatal("no articles")
	}
	a := s.Insights[0]
	to := "insights/" + a.Slug
	for name, want := range map[string]string{"index.html": to, "insights.html": to, to + ".html": `property="og:type" content="article"`, "sitemap.xml": s.Base + "/" + to + "<", "llms.txt": s.Base + "/" + to + ")"} {
		if !strings.Contains(string(f[name]), want) {
			t.Errorf("%s has no %q", name, want)
		}
	}
	if strings.Contains(string(f["insights.html"]), "CONTRIBUTING.md") {
		t.Error("the page asks for articles with nowhere to send them")
	}
	s.Source = "https://example.org/code"
	s.Insights = []insights.Article{{Slug: "vaccine-index", Title: "Where vaccines go", About: "About it.", Text: "Words.", By: []insights.Author{{Name: "Musa Bello", Handle: "musa", Picture: "musa.jpg"}, {Name: "Ada Okafor", Handle: "ada"}}}}
	s.People = map[string][]byte{"musa.jpg": []byte("x")}
	to = "insights/vaccine-index"
	f, err := s.Public()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`src="../img/people/musa.jpg"`, `href="https://github.com/ada"`, `>AO</i>`, `template=6-page.yml`, `<link rel="canonical" href="` + s.Base + "/" + to + `"`} {
		if !strings.Contains(string(f[to+".html"]), want) {
			t.Errorf("the article has no %q", want)
		}
	}
	if strings.Contains(string(f[to+".html"]), "/edit/main/") {
		t.Error("a correction should start with the form, not a pull request")
	}
	if len(f["img/people/musa.jpg"]) == 0 {
		t.Error("the author's picture is missing")
	}
	if !strings.Contains(string(f["sitemap.xml"]), s.Base+"/"+to+"<") {
		t.Error("the sitemap has the wrong address for an article")
	}
	for name, text := range map[string]string{"picture": "![A map](https://example.org/map.svg)", "example": "```json case=ordinary\n{}\n```"} {
		s.Insights[0].Text = text
		if _, err := s.Public(); err == nil || !strings.Contains(err.Error(), "insights/vaccine-index.md: line 1: this page cannot") {
			t.Errorf("%s: the writer should hear what to change, not %v", name, err)
		}
	}
	b, err := os.ReadFile("../../CONTRIBUTING.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(f["insights.html"]), "CONTRIBUTING.md#write-an-article") || !strings.Contains(string(b), "\n## Write an article\n") {
		t.Error("the invitation should lead to the guide for writers")
	}
}

func TestTheRepositoryButton(t *testing.T) {
	s, _ := build(t, nil)
	s.Side = func(string) []look.Link {
		return []look.Link{{Text: "Star", Href: "https://code.example.org/harmattan", Repo: true}}
	}
	s.pages = nil
	f, err := s.Public()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(f["index.html"]), `<a class="pill repo" href="https://code.example.org/harmattan" aria-label="Star Harmattan on GitHub"><svg `) {
		t.Error("the repository button has no logo or no clear name")
	}
}

// The published site says nothing about who uses Harmattan until there is proof to show.
func TestNoProofUnlessGiven(t *testing.T) {
	_, plain := build(t, nil)
	for name, b := range plain {
		for _, m := range []string{"data-proof", "Trusted by", "our word for it"} {
			if bytes.Contains(b, []byte(m)) {
				t.Errorf("%s holds %q", name, m)
			}
		}
	}
	_, given := build(t, &Proof{Names: "Shown with permission.", Logos: [][]block{{{Title: "Clinic A"}}}, Crowd: []block{{Title: "12", Text: "stars"}}, Quotes: [][]block{{{Title: "Ada", Text: "It found it."}}}})
	for _, m := range []string{"Shown with permission.", "Clinic A", "<strong>12</strong>", "It found it."} {
		if !bytes.Contains(given["index.html"], []byte(m)) {
			t.Errorf("the home page lacks %q", m)
		}
	}
}

// A reader of the public pages cannot act on a working note.
func TestNoWorkingNotes(t *testing.T) {
	_, f := build(t, nil)
	notes := regexp.MustCompile(`(?i)\*\*Status:|<strong>Status:|clinician has|not (yet )?reviewed|awaiting (review|a clinician)|lawyer|founder|not (yet )?released|being prepared|not (yet )?built|not published|to be confirmed|\bTODO\b|docs/research`)
	for name, b := range f {
		if ext := path.Ext(name); ext == ".html" || ext == ".md" || ext == ".txt" || ext == ".json" {
			for _, hit := range notes.FindAllIndex(b, 3) {
				t.Errorf("%s holds a working note: %s", name, b[max(0, hit[0]-40):min(len(b), hit[1]+40)])
			}
		}
	}
}

func TestMarkdown(t *testing.T) {
	md := markdown{link: func(s string) (string, bool) { return s, s != "gone.md" }}
	md.rule = func(c string) (string, bool) { return "rules/" + strings.ToLower(c), c == "NG-A-001" }
	src := "# Title\nOne **bold** and `a|b <x>`.\n- [`f`](f.md) then [old](gone.md)\n1. first\n\n| A | B |\n|---|---|\n| `x\\|y` | <script> |\n\n| 1 | 2 | 3 |\n|---|---|---|\n| NG-A-001 | reject | [NG-A-001](f.md), NG-B-002 |\n\n## Two words!\n## Two words!\n> said\n"
	if err := md.render(src); err != nil {
		t.Fatal(err)
	}
	got := md.out.String()
	for _, want := range []string{"<h1>Title</h1>", "<strong>bold</strong>", "<code>a|b &lt;x&gt;</code>", `<li><a href="f.md"><code>f</code></a> then old</li>`, "<ol><li>first</li></ol>", "<code>x|y</code>", "&lt;script&gt;", `id="two-words"`, `id="two-words-1"`, "<blockquote><p>said</p></blockquote>",
		`data-label=""><a class="whole" href="rules/ng-a-001">NG-A-001</a></td>`, `data-label="2"><span class="verdict">`, `</svg>Reject</span>`,
		`<a href="f.md"><span class="whole">NG-A-001</span></a>, <span class="whole">NG-B-002</span>`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	for _, bad := range []string{"  - nested", "```json what\n{}\n```", "```\nnever ends", "![A picture](gone.svg)"} {
		if err := (&markdown{link: md.link, size: func(string) [2]string { return [2]string{} }}).render(bad); err == nil {
			t.Errorf("%q was let through", bad)
		}
	}
}

// The website and the app share app.css. A bare name in both would let a change for the app move things on the home page.
func TestTheAppsStylesLeaveTheHomePageAlone(t *testing.T) {
	rule, bare := regexp.MustCompile(`(?:^|[{};\n])([^{}@;]+)\{`), regexp.MustCompile(`^\s*\.[\w-]+\s*$`)
	comment := regexp.MustCompile(`(?s)/\*.*?\*/`)
	names := func(css string) map[string]bool {
		all := map[string]bool{}
		for _, m := range rule.FindAllStringSubmatch(comment.ReplaceAllString(css, ""), -1) {
			for _, one := range strings.Split(m[1], ",") {
				if bare.MatchString(one) {
					all[strings.TrimSpace(one)] = true
				}
			}
		}
		return all
	}
	if !names("/* a, b */\n.window{}")[".window"] {
		t.Error("a comment hides the name after it")
	}
	app, home := names(string(look.Asset("app.css"))), names(string(look.Asset("home.css")))
	if len(app) < 20 || len(home) < 5 {
		t.Fatal("too few names were read:", len(app), len(home))
	}
	for name := range home {
		if app[name] {
			t.Errorf("%s is styled on its own in both files; name what it belongs to in app.css", name)
		}
	}
}

// Harmattan did not write the rules in a pack, so their pages never send people to its own forms.
func TestARuleFromAPackLeadsToItsOwner(t *testing.T) {
	raw, err := os.ReadFile("../../packs/example/outreach.json")
	if err != nil {
		t.Fatal(err)
	}
	l, err := layer.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	e, err := engine.Load(l)
	if err != nil {
		t.Fatal(err)
	}
	f, err := (&Site{Engine: e, Version: "test", Source: "https://github.com/a/b", Menu: Menu}).Docs()
	if err != nil {
		t.Fatal(err)
	}
	theirs, ours := 0, 0
	for _, r := range e.Pack.Rules {
		page := string(f["docs/rules/"+strings.ToLower(r.Code)+".html"])
		if page == "" {
			t.Fatal("no page for ", r.Code)
		}
		if leads := strings.Contains(page, "a/b/issues/new?"); leads == (r.From != "") {
			t.Error(r.Code, r.From, leads)
		}
		if r.From != "" {
			theirs++
		} else {
			ours++
		}
	}
	if theirs == 0 || ours == 0 {
		t.Error("the pack has nothing to show", theirs, ours)
	}
}
