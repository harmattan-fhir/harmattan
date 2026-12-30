package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"slices"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/look"
)

// Screens are the real product pictures the pages use, taken by brand/src/screens.mjs.
var Screens = []string{"check.webp", "check-phone.webp", "rule-line.webp", "rule-answer.webp", "terminal.webp", "exchange.webp"}

const (
	promise = "FHIR testing, built for Nigeria."
	summary = "Harmattan is a free, open source tool that checks health records for mistakes. It tests FHIR R4 patient, vaccine, medicine and insurance records against real Nigerian situations."
)

// shown are the cases on the home page.
var shown = []string{"unnamed-baby", "wrong-state", "twins", "wrong-patient", "wrong-total", "ordinary"}

type block struct{ Title, Text, Code, Link, Href string }

var ways = []block{
	{"On your computer", "Check a file or a folder. For each problem you see the line, the reason and the fix.", "harmattan check my-records", "What the answers mean", "docs/answers"},
	{"On every code change", "Let GitHub, GitLab or Jenkins run Harmattan each time your software changes, and see problems on the lines that caused them.", "harmattan check test-records --github", "Files ready to copy", "docs/put-to-work"},
	{"Against your test server", "Save invented patients on your test server, read them back, and see what it lost, changed or should have refused.", "harmattan test https://test.example.org/fhir --test-system", "Test a running system", "docs/put-to-work#2-against-a-running-test-system"},
	{"Against a practice exchange", "Connect your software to a pretend national exchange, then take it down, slow it or lose its answers.", "harmattan practice", "Use the practice server", "docs/practice-server"},
	{"With an AI agent", "Give an AI coding assistant a way to check its own work. Fixed rules decide, never a model.", "harmattan agent", "Connect an agent", "docs/agents"},
}

var limits = []block{
	{Title: "It never says a record is certified.", Text: "An answer is a practice check, not a government certificate."},
	{Title: "It never repairs a record.", Text: "It tells you what to fix. Changing a patient's record is for the people responsible for it."},
	{Title: "It never calls “we couldn't tell” a pass.", Text: "What it can't check, it says it can't check."},
	{Title: "It never decides care.", Text: "An answer is advice about a record. People decide what happens to a patient."},
}

var questions = []block{
	{Title: "What is FHIR?", Text: "FHIR, said “fire”, is the format that health software around the world uses to share patient records. Nigeria's plan for national health systems names it. Harmattan reads release 4, called R4."},
	{Title: "Do I need to be technical to use it?", Text: "Not to understand it or to help. You can try examples on this page, read what each answer means, and tell us what software gets wrong in your clinic. Connecting it to health software is a job for a developer."},
	{Title: "Do my records leave my computer?", Text: "No. Harmattan checks them on your own computer, and works with no internet. Only the commands that test another system send anything, and they send invented patients."},
	{Title: "What does it check against?", Text: "The FHIR standard, then Harmattan's own rules for Nigeria. If a record names one of Nigeria's two draft national guides (Nigeria Core and Immunisation 0.9.0), it is checked against that too. Each rule names its source."},
	{Title: "Does my software need to use FHIR?", Text: "To test the software, yes, at the point where it sends or saves records. Harmattan can also check a patient or vaccine register kept in Excel or CSV."},
	{Title: "Can I add rules for my state or programme?", Text: "Yes. You write them in one file, called a rule pack. It can add rules or make ours stricter. Making one gentler needs a written reason."},
	{Title: "Is it approved by NPHCDA, NAFDAC or NHIA?", Text: "No. Harmattan is an independent open-source project."},
	{Title: "What will it never do?", Text: "It never certifies a record, repairs one or decides care. When it can't check something it says so, and never calls that a pass."},
	{Title: "What if a rule is wrong?", Text: "Open “Disagree with this answer?” under the answer. Harmattan writes a short report and links to the GitHub form to post it on. It sends nothing itself."},
}

// Public builds the whole website.
func (s *Site) Public() (Files, error) {
	out, err := s.Docs()
	if err != nil {
		return nil, err
	}
	for _, name := range look.Files {
		out[name] = look.Asset(name)
	}
	for _, name := range look.Public {
		out[name] = look.Asset(name)
	}
	for _, name := range Screens {
		b, ok := s.Pictures[name]
		if !ok {
			return nil, fmt.Errorf("the picture %s is missing; see brand/src/screens.mjs", name)
		}
		out["img/"+name] = b
	}
	if err := putLogos(out); err != nil {
		return nil, err
	}
	set := make([]example, len(shown))
	for i, c := range shown {
		set[i].Case = c
	}
	window, err := s.try("case", "docs/rules/", set)
	if err != nil {
		return nil, err
	}
	type catch struct {
		Title string
		Count int
		Href  string
	}
	var catches []catch
	for _, g := range []struct {
		n     int
		title string
		code  string
	}{
		{4, "Patients and places", "NG-NAME-001"},
		{0, "Vaccines", "NG-VAX-004"},
		{1, "Medicines", "NG-MED-001"},
		{2, "Insurance", "NG-INS-001"},
	} {
		c := catch{Title: g.title}
		for _, r := range s.Engine.Pack.Rules {
			if section(r.Code) == g.n {
				c.Count++
			}
		}
		if _, ok := s.Engine.Pack.Find(g.code); !ok {
			return nil, fmt.Errorf("the home page names %s, which is not a rule", g.code)
		}
		c.Href = "docs/rules/" + strings.ToLower(g.code)
		catches = append(catches, c)
	}
	var body bytes.Buffer
	data := map[string]any{"Mark": look.Mark(), "Proof": s.Proof, "Promise": promise, "Source": s.Source, "Window": template.HTML(window), "Catches": catches, "Rules": len(s.Engine.Pack.Rules), "Cases": len(s.cases), "Questions": questions, "Kinds": kinds}
	if err := home.Execute(&body, data); err != nil {
		return nil, err
	}
	ld, err := json.Marshal(map[string]any{"@context": "https://schema.org", "@graph": []any{
		map[string]any{"@type": "WebSite", "name": "Harmattan", "url": s.Base + "/", "inLanguage": "en"},
		map[string]any{"@type": "SoftwareApplication", "name": "Harmattan", "description": summary, "url": s.Base + "/", "applicationCategory": "DeveloperApplication", "operatingSystem": "Linux, macOS, Windows", "license": "https://www.apache.org/licenses/LICENSE-2.0", "isAccessibleForFree": true},
	}})
	if err != nil {
		return nil, err
	}
	err = s.put(out, "index", "index.md", look.Page{Title: "Harmattan: FHIR testing and validation for Nigeria", Description: summary, Body: template.HTML(body.String()), Menu: s.Menu("home", ""), Class: "front", Styles: []string{"home.css"}, Scripts: []string{"docs.js"}, Head: template.HTML(`<script type="application/ld+json">` + string(ld) + `</script>`)})
	if err != nil {
		return nil, err
	}
	err = s.put(out, "404", "", look.Page{Title: "Page not found | Harmattan", Root: "/", Class: "front", Styles: []string{"home.css"}, Menu: s.Menu("", "/"), Body: `<main id="main"><section class="hero dots lone"><h1>There is no page here</h1><p class="lead">The address may be old, or mistyped.</p><p class="go"><a class="main" href="/docs/">Search the documentation</a></p></section></main>`})
	if err != nil {
		return nil, err
	}
	if err := s.front(out); err != nil {
		return nil, err
	}
	s.machines(out)
	return out, nil
}

// machines writes what search engines, agents and the host read.
func (s *Site) machines(out Files) {
	var b strings.Builder
	fmt.Fprintf(&b, "# Harmattan\n\n> %s %s\n\n", promise, summary)
	b.WriteString("Fixed rules decide every answer: accept, flag, reject or not checked. Only accept and flag are usable. Use invented patients only. An answer is a practice check, not a government certificate.\n")
	sum := b.String()
	group := ""
	for _, p := range s.pages {
		if strings.HasPrefix(p.Slug, "rules/") {
			continue
		}
		if p.Group != group {
			group = p.Group
			fmt.Fprintf(&b, "\n## %s\n", group)
		}
		fmt.Fprintf(&b, "- [%s](%s/docs/%s.md): %s\n", p.Title, s.Base, p.Slug, p.About)
	}
	b.WriteString("\n## Contracts\n")
	for _, n := range []string{"practice", "receive", "live"} {
		fmt.Fprintf(&b, "- [%s.json](%s/docs/files/%s.json): OpenAPI 3.1\n", n, s.Base, n)
	}
	fmt.Fprintf(&b, "\n## Project\n- [Changelog](%[1]s/changelog): what changed, and when\n- [Roadmap](%[1]s/roadmap): what comes next\n- [Support](%[1]s/support): where to get help\n", s.Base)
	b.WriteString("\n## Optional\n")
	for _, p := range s.pages {
		if strings.HasPrefix(p.Slug, "rules/") {
			fmt.Fprintf(&b, "- [%s](%s/docs/%s.md): %s\n", strings.ToUpper(strings.TrimPrefix(p.Slug, "rules/")), s.Base, p.Slug, p.Title)
		}
	}
	for _, name := range []string{"install.sh", "install.ps1"} {
		out[name] = out["docs/files/"+name] // short addresses for the one-line installers
	}
	out["llms.txt"] = []byte(b.String())

	b.Reset()
	b.WriteString(sum + "\n## What it checks\n")
	fmt.Fprintf(&b, "%d Nigerian rules and %d built-in cases, beside the FHIR R4 standard. [Every rule](docs/rules.md)\n\n## Ways to use it\n", len(s.Engine.Pack.Rules), len(s.cases))
	for _, w := range ways {
		to, at, _ := strings.Cut(w.Href, "#")
		if at != "" {
			at = "#" + at
		}
		fmt.Fprintf(&b, "- **%s.** %s `%s` [%s](%s.md%s)\n", w.Title, w.Text, w.Code, w.Link, to, at)
	}
	b.WriteString("\n## What it will not do\n")
	for _, l := range limits {
		fmt.Fprintf(&b, "- **%s** %s\n", l.Title, l.Text)
	}
	b.WriteString("\n## Questions\n")
	for _, q := range questions {
		fmt.Fprintf(&b, "### %s\n%s\n\n", q.Title, q.Text)
	}
	b.WriteString("## Start\nRead the [quick start](docs/start.md), or [llms.txt](llms.txt) for every page.\n")
	out["index.md"] = []byte(b.String())

	b.Reset()
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	var names []string
	for n := range out {
		if strings.HasSuffix(n, ".html") && n != "404.html" {
			names = append(names, strings.TrimSuffix(n, ".html"))
		}
	}
	slices.Sort(names)
	for _, n := range names {
		fmt.Fprintf(&b, "<url><loc>%s</loc></url>\n", s.Base+address(n))
	}
	b.WriteString("</urlset>\n")
	out["sitemap.xml"] = []byte(b.String())
	out["robots.txt"] = []byte("User-agent: *\nAllow: /\n\nSitemap: " + s.Base + "/sitemap.xml\n")
	out["_headers"] = []byte(headers)
}

// headers is read by Cloudflare Pages. The Markdown copies stay out of search results, so they do not compete with the pages.
const headers = `/*
  Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; upgrade-insecure-requests
  Strict-Transport-Security: max-age=31536000
  X-Content-Type-Options: nosniff
  Referrer-Policy: strict-origin-when-cross-origin
  Permissions-Policy: camera=(), geolocation=(), microphone=()
  Cross-Origin-Opener-Policy: same-origin

/*.md
  Content-Type: text/markdown; charset=utf-8
  X-Robots-Tag: noindex

/img/*
  ! Cache-Control
  Cache-Control: public, max-age=86400

/archivo.woff2
  ! Cache-Control
  Cache-Control: public, max-age=31536000, immutable

https://:project.pages.dev/*
  X-Robots-Tag: noindex

https://:version.:project.pages.dev/*
  X-Robots-Tag: noindex
`

var home = template.Must(template.New("home").Parse(strings.TrimSpace(`
<main id="main"><section class="hero dots"><h1>{{.Promise}}</h1><p class="lead">Harmattan is a free tool that checks health records for mistakes. <br>It shows what is wrong, why it matters and how to fix it.</p>
<p class="go"><a class="main" href="docs/start">Run your first check</a><a class="quiet" href="docs/what-is-harmattan">What is Harmattan?</a></p>
<div class="code first" data-copy><pre tabindex="0">{{with .Source}}git clone {{.}} harmattan &amp;&amp; cd harmattan
{{end}}docker build -t harmattan:dev .
docker run --rm --network none harmattan:dev try</pre></div><p class="beneath">{{if .Source}}You need Docker.{{else}}Run it in the project folder. You need Docker.{{end}} It checks {{.Cases}} situations with invented patients, and the internet off.</p></section>
<div class="app-shot"><div class="chrome" aria-hidden="true"><i></i><i></i><i></i><span>localhost:4880</span>{{.Mark}}<b>Harmattan</b></div><picture><source media="(max-width:760px)" srcset="img/check-phone.webp" width="780" height="1169"><img src="img/check.webp" width="2600" height="1480" fetchpriority="high" alt="The Harmattan checker with a small sample register opened. 6 records checked: 3 accepted, 2 flagged, 1 rejected. An invented child's address puts Aninri, an Enugu area, in Kaduna, so the line is marked and the fix is to correct the state or the local government area."></picture></div>
{{with .Proof}}<section class="part mid" data-proof><h2>Trusted by <b>teams that test first</b></h2><p class="under">{{.Names}}</p><div class="belt">{{range $i, $row := .Logos}}<div class="run{{if $i}} back{{end}}"><ul>{{range $row}}<li><svg viewBox="0 0 24 24" aria-hidden="true"><path d="{{.Code}}"/></svg>{{.Title}}</li>{{end}}</ul><ul aria-hidden="true">{{range $row}}<li><svg viewBox="0 0 24 24"><path d="{{.Code}}"/></svg>{{.Title}}</li>{{end}}</ul></div>{{end}}</div></section>{{end}}
<section class="part mid" id="product"><h2>What is <b>Harmattan?</b></h2><p class="under">When a patient moves between clinics, their record should move too. Health software shares records in one agreed format, called FHIR. Harmattan checks that a record follows the format, and that it makes sense for a real patient in Nigeria.</p></section>
<div class="sheet">
<section class="tale"><div class="tell"><p class="tag">Nigerian rules</p><h3>It finds what a format check misses</h3><p>A record can be written perfectly and still say that a child was vaccinated <em>before being born</em>. Harmattan has {{.Rules}} rules for mistakes like this. Each one gives its reason, its fix and its source.</p><ul class="ticks">{{range .Catches}}<li><a href="{{.Href}}">{{.Title}}</a>, {{.Count}} rules</li>{{end}}</ul></div>
<figure><div class="scene dots"><img class="under-shot" src="img/rule-line.webp" width="1073" height="744" loading="lazy" alt="Line 67 of a record is marked: the date of a vaccine dose."><img class="over-shot" src="img/rule-answer.webp" width="979" height="462" loading="lazy" alt="Reject. The dose is dated before the child was born. Fix: check the birth date and the dose date."></div><figcaption>Rule <a href="docs/rules/ng-vax-004">NG-VAX-004</a>, on an invented child</figcaption></figure></section>
<section class="tale flip"><div class="tell"><p class="tag">For developers</p><h3>Find mistakes before a clinic does</h3><p>Harmattan can check your test records <em>each time your software changes</em>. If something is wrong, it stops the change and shows where.</p><p>It works with GitHub, GitLab and Jenkins, and with software in any language.</p><p class="to"><a href="docs/put-to-work">Add it to your project</a></p></div>
<figure><div class="term"><div class="chrome" aria-hidden="true"><i></i><i></i><i></i><span>Terminal</span></div><img src="img/terminal.webp" width="1400" height="1040" loading="lazy" alt="harmattan check records. 2 things to fix. 4 records checked: 1 accept, 1 flag, 2 reject. Each problem lists where, why and the fix."></div></figure></section>
<section class="tale centre"><p class="tag">Private by design</p><h3>Your records stay on your computer</h3><p>There is no account and nothing to upload, and it works without internet. <em>The records you check are not kept</em>, and patient details stay out of every report.</p><a class="badge" href="docs/security"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 4.500 6v5.500c0 4.600 3.100 8 7.500 9.500 4.400-1.500 7.500-4.900 7.500-9.500V6z"/><path d="m8.700 12 2.300 2.300 4.300-4.600"/></svg><span><strong>Works with the internet off</strong>See what happens to your records</span></a></section>
<section class="tale"><div class="tell"><p class="tag">Practice exchange</p><h3>Practise for a bad network day</h3><p>Clinics will send records to a national exchange, so that other clinics can find them. Harmattan includes a pretend one. Take it down, slow it, or <em>lose its answer</em>, and see whether your software loses a patient.</p><ul class="ticks"><li>Seven problems, one click each</li><li>A log of what your software did next</li><li>Works with your own test server too</li></ul><p class="to"><a href="docs/practice-server">Use the practice server</a></p></div>
<figure><img class="flat" src="img/exchange.webp" width="2560" height="1860" loading="lazy" alt="The practice exchange. An app's record was saved but the answer never came back. The log says it was not guarded, so sending it again could keep it twice."></figure></section>
<section class="tale centre tools"><p class="tag">Your tools</p><h3>Works with the tools you have</h3><p>The same rules answer everywhere, so everyone on your team <em>gets the same answer</em>, whichever way they ask.</p>
<div class="kinds">{{range .Kinds}}<a href="{{.Href}}"><strong>{{.Title}}</strong><span>{{.Text}}</span><ul>{{range .Tools}}<li><i><img src="img/tools/{{.Logo}}" width="26" height="26" loading="lazy" alt=""></i>{{.Name}}</li>{{end}}</ul></a>{{end}}</div>
<div class="cells"><p>Built in for teams</p><div class="four"><a href="docs/shared"><strong>Sign-in and roles</strong>One page for the whole team.</a><a href="docs/shared#the-team-page"><strong>Team page</strong>Who checked what, and the most common mistakes.</a><a href="docs/rule-packs"><strong>Your own rules</strong>For a state or a programme.</a><a href="docs/library"><strong>Your own programs</strong>A library for software written in Go.</a></div></div></section>
</div>
<section class="part mid" id="try"><h2>See it <b>in action</b></h2><p class="under">Choose a record to see the answer, the reason and the fix. Every patient is invented.</p></section><div class="window">{{.Window}}</div>
<section class="part mid"><h2>Why does it <b>matter?</b></h2><p class="under">We tested HAPI FHIR 9.0.0, a widely used server for health records, with its default settings. It kept most of the wrong records we sent. It isn’t broken: nobody had given it Nigeria’s rules.</p></section>
<div class="stats dots"><div><strong>10 of 11</strong><span>wrong records it kept</span></div><div><strong>{{.Rules}}</strong><span>Nigerian rules in Harmattan</span></div><div><strong>{{.Cases}}</strong><span>situations to test with</span></div></div><p class="beneath"><a href="docs/put-to-work#2-against-a-running-test-system">Run the same test on your server</a></p>
{{with .Proof}}<section class="part mid" data-proof><h2>Don’t take <b>our word for it</b></h2><p class="under">{{.Words}}</p></section><div class="stats dots" data-proof>{{range .Crowd}}<div><strong>{{.Title}}</strong><span>{{.Text}}</span></div>{{end}}</div><div class="belt wide" data-proof>{{range $i, $row := .Quotes}}<div class="run{{if $i}} back{{end}}"><ul>{{range $row}}<li class="quote{{if .Code}} night{{end}}"><div><i></i><strong>{{.Title}}</strong><span>{{.Link}}</span></div><p>{{.Text}}</p></li>{{end}}</ul><ul aria-hidden="true">{{range $row}}<li class="quote{{if .Code}} night{{end}}"><div><i></i><strong>{{.Title}}</strong><span>{{.Link}}</span></div><p>{{.Text}}</p></li>{{end}}</ul></div>{{end}}</div>{{end}}
<section class="last">{{.Mark}}<h2>Would your software accept a baby with no name yet?</h2><p>Many Nigerian babies are vaccinated before their naming day. Find out in a few minutes.</p><p><a class="main" href="docs/start">Run your first check</a></p><p class="small">Free and open source. Linux, macOS and Windows. No account needed.</p></section>
<section class="asks"><div><h2>Frequently asked questions</h2><p>Quick answers for developers and health teams.</p><div class="still"><h3>Still have questions?</h3><p>Search the documentation, <a href="docs/#ask">ask AI</a>, or tell us what went wrong.</p><a class="pill night" href="support">Get support</a></div></div><div class="asked">{{range $i, $q := .Questions}}<details name="faq"{{if eq $i 0}} open{{end}}><summary>{{.Title}}</summary><p>{{.Text}}</p></details>{{end}}</div></section></main>
`)))
