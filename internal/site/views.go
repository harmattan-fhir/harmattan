package site

import (
	"html/template"
	"strings"
)

var docView = template.Must(template.New("doc").Parse(strings.TrimSpace(`
<div class="docs"><nav class="contents" id="contents" aria-label="Documentation">{{range .Nav}}<strong>{{.Title}}</strong>{{range .Links}}<a href="{{.Href}}"{{if .Here}} aria-current="page"{{end}}>{{.Text}}</a>{{end}}{{end}}</nav>
<main id="main" class="text"><div class="over"><a href="{{if .Rule}}{{.Up}}rules{{else}}{{.Up}}./{{end}}">{{.P.Group}}</a><a class="jump" href="#contents">All pages</a><div class="share"><button type="button" id="page" data-file="{{.File}}" hidden><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M7 7h9v10H7zM13 7V3H4v10h3"/></svg><span>Copy page</span></button><details class="menu"><summary aria-label="More ways to use this page"><svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.500 4.500 6 8l3.500-3.500"/></svg></summary><div><a href="{{.File}}">View as Markdown</a><button type="button" data-open="asker" data-page hidden>Ask AI about this page</button><a href="{{.Up}}agents">Connect your agent</a></div></details></div></div>
{{.Body}}
{{if or .Before .After}}<nav class="next" aria-label="Next and previous">{{with .Before}}<a href="{{$.Up}}{{.Slug}}"><span>Previous</span>{{.Title}}</a>{{end}}{{with .After}}<a class="after" href="{{$.Up}}{{.Slug}}"><span>Next</span>{{.Title}}</a>{{end}}</nav>{{end}}
<p class="tell-us"><span>Still have a question?</span><button type="button" data-open="asker" data-page hidden>Ask AI about this page</button>{{with .Disagree}}<a href="{{.}}">Disagree with this rule</a>{{end}}{{with .Report}}<a href="{{.}}">Report a problem with this page</a>{{end}}{{with .Edit}}<a href="{{.}}">Edit this page</a>{{end}}</p></main>
{{if gt (len .P.Heads) 1}}<nav class="onpage" aria-label="On this page"><strong>On this page</strong>{{range .P.Heads}}{{if eq .Level 2}}<a href="#{{.ID}}">{{.Text}}</a>{{end}}{{end}}</nav>{{end}}</div>
`)))

var docHome = template.Must(template.New("docs").Parse(strings.TrimSpace(`
<main id="main" class="dochome"><div class="dochead dots"><h1>Harmattan documentation</h1><p>Learn what Harmattan does, run your first check, and find help for every step after that.</p>
<button class="bigseek" type="button" data-open="finder" hidden><svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="9" cy="9" r="5.500"/><path d="m13.200 13.200 4 4"/></svg><span>Search the documentation</span><kbd data-key="K"></kbd></button></div>
{{range $g, $m := .Groups}}<section><h2>{{.Title}}</h2><ul class="by{{len .Pages}}">{{range $i, $p := .Pages}}<li{{if and (eq $g 0) (eq $i 0)}} class="first"{{end}}><a href="{{.Slug}}"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="{{.Icon}}"/></svg><strong>{{.Title}}</strong><span>{{.About}}</span></a></li>{{end}}</ul></section>{{end}}
{{if .Live}}<p class="soft">Harmattan is running, so you can change the example records in these pages and check them again.</p>{{end}}</main>
`)))
