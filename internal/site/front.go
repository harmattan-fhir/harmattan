package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/issues"
	"github.com/harmattan-fhir/harmattan/internal/look"
)

// Menu is the website's own bar. The program has a shorter one.
func Menu(here, root string) []look.Link {
	d := root + "docs/"
	bar := []look.Link{{Text: "Documentation", Href: d, Here: here == "docs"}}
	for _, l := range [][2]string{{"Rules", "rules"}, {"Commands", "commands"}, {"API", "api"}, {"Agents", "agents"}} {
		bar = append(bar, look.Link{Text: l[0], Href: d + l[1], Here: here == "docs/"+l[1]})
	}
	return append(bar, look.Link{Text: "Resources", Sub: []look.Link{{Text: "Insights", Href: root + "insights", Here: here == "insights"}, {Text: "Changelog", Href: root + "changelog", Here: here == "changelog"}, {Text: "Roadmap", Href: root + "roadmap", Here: here == "roadmap"}, {Text: "Support", Href: root + "support", Here: here == "support"}, {Text: "Exercises", Href: d + "exercises"}, {Text: "Demo clinic", Href: d + "demo-clinic"}, {Text: "Practice server", Href: d + "practice-server"}, {Text: "Clinic simulator", Href: d + "clinic-simulator"}}})
}

// Proof is what other people say about Harmattan. The published site shows none until its owners agree to it.
type Proof struct {
	Names, Words string // the line under each heading
	Logos        [][]block
	Crowd        []block
	Quotes       [][]block
}

// front builds the pages about the project itself.
func (s *Site) front(out Files) error {
	help := []block{
		{Title: "Explore the docs", Text: "Guides for every reader, with examples you can try.", Link: "Open the documentation", Href: "docs/", Code: "M6 3h9l4 4v14H6zM9 11h7M9 15h7M9 7h3"},
		{Title: "Fix a flagged record", Text: "See what each answer means, and what to do next.", Link: "Read the answers", Href: "docs/answers", Code: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM8.500 12l2.500 2.500 4.500-5"},
		{Title: "Disagree with an answer", Text: "Harmattan writes a short report with an invented example. You read it, then share it yourself.", Link: "See how to write one", Href: "docs/answers#if-you-disagree", Code: "M5 21V4h11l-2 4 2 4H5"},
		{Title: "Learn by doing", Text: "Eight short exercises on Nigerian records, for students and new developers.", Link: "Start the exercises", Href: "docs/exercises", Code: "M12 4 2 9l10 5 10-5zM6 11.500V17c3 2.500 9 2.500 12 0v-5.500"},
	}
	if s.Source != "" {
		help[3] = block{Title: "Report a problem or ask for something", Text: "Pick the form that fits: something is broken, a page is unclear, or an idea. You need a free GitHub account.", Link: "Choose a form on GitHub", Href: issues.All(strings.TrimSuffix(s.Source, "/")), Code: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 8v5M12 16v.500"}
	}
	plans, err := s.plans()
	if err != nil {
		return err
	}
	for _, p := range []struct {
		name, title, about string
		view               *template.Template
		with               any
	}{
		{"insights", "Insights | Harmattan", "Articles about checking health records in Nigeria: what Harmattan does, what was tested and what we learned.", insightList, map[string]any{"All": s.Insights, "Write": s.guide()}},
		{"changelog", "Changelog | Harmattan", "What changed in Harmattan, and when: new rules for Nigerian health records, commands and pages.", changelog, s.log()},
		{"roadmap", "Roadmap | Harmattan", "What Harmattan builds next for Nigerian FHIR testing, the evidence for it, and what each plan waits for.", roadmap, plans},
		{"support", "Support | Harmattan", "Get help with Harmattan: search the documentation, understand an answer or report a problem.", support, map[string]any{"Help": help, "Questions": questions}},
	} {
		var body bytes.Buffer
		if err := p.view.Execute(&body, p.with); err != nil {
			return err
		}
		if err := s.put(out, p.name, "", look.Page{Title: p.title, Description: p.about, Body: template.HTML(body.String()), Menu: s.Menu(p.name, ""), Class: "front", Styles: []string{"home.css"}, Scripts: []string{"docs.js"}}); err != nil {
			return err
		}
	}
	return s.articles(out)
}

// log turns the changelog's releases into the page's words and links.
func (s *Site) log() any {
	type group struct {
		Name string
		News []template.HTML
	}
	type release struct {
		Title, When, Link, About string
		Groups                   []group
	}
	var all []release
	md := &markdown{link: func(to string) (string, bool) { return to, true }}
	for _, r := range s.Changes {
		one := release{Title: "Version " + r.Version, When: r.When(), About: r.About}
		if s.Source != "" && r.Date != "" {
			one.Link = s.Source + "/releases/tag/v" + r.Version
		}
		for _, g := range r.Groups {
			next := group{Name: g.Name}
			for _, n := range g.News {
				next.News = append(next.News, template.HTML(md.inline(n)))
			}
			one.Groups = append(one.Groups, next)
		}
		all = append(all, one)
	}
	return all
}

// plans turns the roadmap into the page's words and links.
func (s *Site) plans() (any, error) {
	type card struct {
		Title                   string
		Text, Why, Starts, Help template.HTML
	}
	type lane struct {
		Title, About string
		Cards        []card
	}
	md := &markdown{link: func(to string) (string, bool) { return to, true }}
	say := func(text string) template.HTML { return template.HTML(md.inline(text)) }
	var lanes []lane
	for _, l := range s.Roadmap.Lanes {
		one := lane{Title: l.Title, About: l.About}
		for _, c := range l.Cards {
			one.Cards = append(one.Cards, card{Title: c.Title, Text: say(c.Text), Why: say(c.Why), Starts: say(c.Starts), Help: say(c.Help)})
		}
		lanes = append(lanes, one)
	}
	if err := md.render(s.Roadmap.Rest); err != nil {
		return nil, err
	}
	return map[string]any{"Lead": s.Roadmap.Lead, "Checked": s.Roadmap.Checked, "Lanes": lanes, "Rest": template.HTML(md.out.String())}, nil
}

// guide is where someone learns to write an article. Without public code there is nowhere to send one.
func (s *Site) guide() string {
	if s.Source == "" {
		return ""
	}
	return s.Source + "/blob/main/CONTRIBUTING.md#write-an-article"
}

// articles writes a page for each article.
func (s *Site) articles(out Files) error {
	for i, a := range s.Insights {
		md := &markdown{link: func(to string) (string, bool) { return to, true }}
		if err := md.render(a.Text); err != nil {
			return fmt.Errorf("insights/%s.md: %w", a.Slug, err)
		}
		v := map[string]any{"A": a, "Body": template.HTML(md.out.String()), "Write": s.guide(), "Fix": ""}
		if s.Source != "" {
			v["Fix"] = issues.Page(s.Source, a.Title)
		}
		if i > 0 {
			v["Newer"] = s.Insights[i-1]
		}
		if i+1 < len(s.Insights) {
			v["Older"] = s.Insights[i+1]
		}
		var body bytes.Buffer
		if err := insight.Execute(&body, v); err != nil {
			return err
		}
		var people []any
		for _, p := range a.By {
			one := map[string]any{"@type": "Person", "name": p.Name}
			if p.Handle != "" {
				one["url"] = "https://github.com/" + p.Handle
			}
			people = append(people, one)
			if p.Picture != "" {
				picture, ok := s.People[p.Picture]
				if !ok {
					return fmt.Errorf("the picture %s is missing", p.Picture)
				}
				out["img/people/"+p.Picture] = picture
			}
		}
		ld, err := json.Marshal(map[string]any{"@context": "https://schema.org", "@type": "BlogPosting", "headline": a.Title, "description": a.About, "datePublished": a.Date.Format("2006-01-02"), "url": s.Base + "/insights/" + a.Slug, "image": s.Base + "/card.png", "author": people, "publisher": map[string]any{"@type": "Organization", "name": "Harmattan", "url": s.Base + "/"}})
		if err != nil {
			return err
		}
		if err := s.put(out, "insights/"+a.Slug, "", look.Page{Title: a.Title + " | Harmattan", Description: a.About, Root: "../", Body: template.HTML(body.String()), Menu: s.Menu("insights", "../"), Class: "front", Styles: []string{"home.css"}, Scripts: []string{"docs.js"}, Head: template.HTML(`<script type="application/ld+json">` + string(ld) + `</script>`)}); err != nil {
			return err
		}
	}
	return nil
}

// authors shows who wrote an article: small in a list, and with a link to each person on the article itself.
const authors = `{{define "by"}}<div class="by small"><span class="faces" aria-hidden="true">{{range .By}}{{if .Picture}}<img src="img/people/{{.Picture}}" width="30" height="30" alt="">{{else}}<i>{{.Initials}}</i>{{end}}{{end}}</span><span>{{.Names}}</span></div>{{end}}
{{define "people"}}<div class="by"><ul>{{range .By}}<li>{{if .Picture}}<img src="../img/people/{{.Picture}}" width="44" height="44" alt="">{{else}}<i aria-hidden="true">{{.Initials}}</i>{{end}}<span><strong>{{.Name}}</strong>{{with .Handle}}<a href="https://github.com/{{.}}">@{{.}}</a>{{end}}</span></li>{{end}}</ul><time datetime="{{.Date.Format "2006-01-02"}}">{{.When}}</time></div>{{end}}`

func parse(text string) *template.Template {
	return template.Must(template.Must(template.New("front").Parse(strings.TrimSpace(text))).Parse(authors))
}

var changelog = parse(`
<main id="main"><header class="title"><h1>Changelog</h1><p class="lead">New rules, new commands and fixes, newest first.</p><p class="strip"><span>Looking for what comes next?</span><a href="roadmap">See the roadmap</a></p></header>
<ol class="log">{{range .}}<li><div class="when"><h2>{{.Title}}</h2><p>{{.When}}</p>{{with .Link}}<p><a href="{{.}}">Download it</a></p>{{end}}</div><span class="knot" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M12 3v5M12 16v5M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8z"/></svg></span><div class="news">{{with .About}}<p>{{.}}</p>{{end}}{{range .Groups}}<h3>{{.Name}}</h3><ul>{{range .News}}<li>{{.}}</li>{{end}}</ul>{{end}}</div></li>{{end}}</ol></main>`)

var roadmap = parse(`
<main id="main"><header class="title"><h1>Roadmap</h1><p class="lead">{{.Lead}}</p><p class="strip"><span>Sources checked on {{.Checked}}</span><a href="changelog">See what is done</a></p></header>
<div class="lanes">{{range .Lanes}}<section><h2>{{.Title}} <span>{{len .Cards}}</span></h2><p>{{.About}}</p><ul>{{range .Cards}}<li><h3>{{.Title}}</h3><p>{{.Text}}</p><dl><dt>Why</dt><dd>{{.Why}}</dd>{{with .Starts}}<dt>Starts when</dt><dd>{{.}}</dd>{{end}}{{with .Help}}<dt>How to help</dt><dd>{{.}}</dd>{{end}}</dl></li>{{end}}</ul></section>{{end}}</div>
<div class="after">{{.Rest}}</div></main>`)

var support = parse(`
<main id="main"><header class="title"><h1>Need some help?</h1><p class="lead">Search the documentation, <a href="docs/#ask">ask AI</a>, understand an answer, or tell us an answer is wrong.</p>
<div class="search" role="search"><label class="hide" for="q">Search guides, rules and commands</label><input type="search" id="q" data-at="docs/" placeholder="Search guides, rules and commands" autocomplete="off"><p id="found" role="status" class="soft"></p><ul id="hits"></ul></div></header>
<ul class="help">{{range .Help}}<li><svg viewBox="0 0 24 24" aria-hidden="true"><path d="{{.Code}}"/></svg><h2>{{.Title}}</h2><p>{{.Text}}</p><a href="{{.Href}}">{{.Link}}</a></li>{{end}}</ul>
<section class="middle"><h2>Frequently asked questions</h2><div class="asked">{{range $i, $q := .Questions}}<details name="faq"{{if eq $i 0}} open{{end}}><summary>{{.Title}}</summary><p>{{.Text}}</p></details>{{end}}</div></section></main>`)

var insightList = parse(`
<main id="main"><header class="title"><h1>Insights</h1><p class="lead">What we build, what we test and what we learn about health records in Nigeria.</p></header>
<ul class="posts">{{range .All}}<li><p>{{.When}}</p><h2><a href="insights/{{.Slug}}">{{.Title}}</a></h2><p>{{.About}}</p>{{template "by" .}}</li>{{end}}</ul>
{{with .Write}}<section class="invite"><h2>Write for Insights</h2><p>Have you connected a clinic, tested a system or taught a class with Harmattan? Share what you learned. You don’t need to be a developer.</p><a class="quiet" href="{{.}}">How to write an article</a></section>{{end}}</main>`)

var insight = parse(`
<main id="main"><article class="post"><header><p class="back"><a href="../insights">Insights</a></p><h1>{{.A.Title}}</h1><p class="lead">{{.A.About}}</p>{{template "people" .A}}</header>
<div class="text">{{.Body}}</div></article>
{{if or .Newer .Older}}<nav class="turn" aria-label="More articles">{{with .Newer}}<a href="{{.Slug}}"><span>Newer</span>{{.Title}}</a>{{end}}{{with .Older}}<a href="{{.Slug}}"><span>Older</span>{{.Title}}</a>{{end}}</nav>{{end}}
{{with .Write}}<p class="after-post"><a href="{{.}}">Write an article</a><a href="{{$.Fix}}">Suggest a correction</a></p>{{end}}</main>`)
