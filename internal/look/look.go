// Package look holds the one look every page shares: styles, brand files, menu and footer.
package look

import (
	"bytes"
	"embed"
	"html/template"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
)

//go:embed static
var files embed.FS

// Files are the shared files a page may ask for.
var Files = []string{"tokens.css", "app.css", "theme.js", "ui.js", "docs.css", "docs.js", "archivo.woff2", "favicon.svg"}

// Public are the files only the website needs: its header, footer, notice and front pages.
var Public = []string{"site.css", "home.css", "site.js"}

// Asset returns one of the built-in files.
func Asset(name string) []byte {
	b, err := files.ReadFile("static/" + name)
	if err != nil {
		panic("missing built-in file " + name) // a build mistake, caught by the tests
	}
	return b
}

// Kind is a file's content type. Images without a mime table, such as ours, would otherwise guess.
func Kind(name string) string {
	switch path.Ext(name) {
	case ".woff2":
		return "font/woff2"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".txt", ".yml", ".service", ".sh", ".ps1":
		return "text/plain; charset=utf-8"
	}
	return mime.TypeByExtension(path.Ext(name))
}

// Mount serves the shared files at the top of mux.
func Mount(mux *http.ServeMux) {
	for _, name := range Files {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", Kind(name))
			_, _ = w.Write(Asset(name))
		})
	}
}

// ReportStyle is the look for a saved report, which carries no font file.
func ReportStyle() []byte {
	css := string(Asset("tokens.css")) + string(Asset("app.css"))
	if i := strings.Index(css, "@font-face"); i >= 0 {
		css = css[:i] + css[i+strings.Index(css[i:], "}")+1:]
	}
	return []byte(css)
}

// Link is one entry in a menu.
type Link struct {
	Text, Href string
	Here       bool
	Repo       bool   // the link to the code, shown with GitHub's logo
	ID         string // set, and hidden, when a script decides whether to show it
	Sub        []Link // a menu that opens under this entry
}

// Group is a list of links in the footer.
type Group struct {
	Title string
	Links []Link
}

// Page is everything a page needs around its own content.
type Page struct {
	Title, Description string
	Root               string // the way back to the top, such as "../"
	Home               string // where the logo leads
	Class              string
	Menu               []Link
	Side               []Link // buttons at the end of the bar. When set, the page is part of the website
	Foot               []Group
	Styles, Scripts    []string
	Head, Body         template.HTML // written by us, never by a visitor
	Data               map[string]string
	Version            string // set on the checker and documentation pages, which carry search, Ask AI and the version
	Changes            string // where the version menu leads, when there is a changelog
}

// Short is the version readers choose by: "v1.0" for 1.0.0-dev.
func Short(version string) string {
	if n := strings.SplitN(version, ".", 3); len(n) == 3 {
		return "v" + n[0] + "." + n[1]
	}
	return version
}

// Write sends the whole page.
func (p Page) Write(w io.Writer) error {
	return shell.Execute(w, map[string]any{"P": p, "Logo": template.HTML(bytes.TrimSpace(plain(Asset("logo.svg")))), "Mark": Mark()})
}

// Own marks a page body that we wrote ourselves, never one a visitor sent.
func Own(b []byte) template.HTML { return template.HTML(b) }

// Mark is the brand's mark alone, cut from the logo so that it can never differ from it.
func Mark() template.HTML {
	logo := string(plain(Asset("logo.svg")))
	i := strings.Index(logo, "<path")
	return template.HTML(`<svg class="mark-only" viewBox="0 0 100 109.29" aria-hidden="true">` + logo[i:i+strings.Index(logo[i:], ">")+1] + `</svg>`)
}

// plain drops the logo's fixed colours, so the style sheet can use the approved pair for light and dark.
func plain(svg []byte) []byte { return bytes.ReplaceAll(svg, []byte(` fill="#46216D"`), nil) }

// Logo is the white logo, for reports.
func Logo() []byte { return Asset("logo-white.svg") }

var shell = template.Must(template.New("page").Parse(strings.TrimSpace(`
<!DOCTYPE html>
<html lang="en"{{with .P.Class}} class="{{.}}"{{end}}><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.P.Title}}</title>
{{with .P.Description}}<meta name="description" content="{{.}}">
{{end}}<meta name="color-scheme" content="light"><meta name="theme-color" content="#46216D">
<link rel="icon" href="{{.P.Root}}favicon.svg" type="image/svg+xml"><link rel="preload" href="{{.P.Root}}archivo.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="{{.P.Root}}tokens.css"><link rel="stylesheet" href="{{.P.Root}}app.css">{{range .P.Styles}}<link rel="stylesheet" href="{{$.P.Root}}{{.}}">{{end}}
<script src="{{.P.Root}}theme.js"></script>{{.P.Head}}</head>
<body{{range $k, $v := .P.Data}} data-{{$k}}="{{$v}}"{{end}}><a class="skip" href="#main">Skip to the content</a>
<header class="sitebar{{if .P.Side}} public{{end}}"><a class="home" href="{{.P.Home}}">{{.Logo}}</a>{{if .P.Version}}{{if .P.Changes}}<details class="menu ver"><summary aria-label="Version {{.P.Version}}">{{.P.Version}}<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 4.5 6 8l3.5-3.5"/></svg></summary><div><a href="{{.P.Root}}docs/" aria-current="true">{{.P.Version}} <small>Latest</small></a><a href="{{.P.Changes}}">What changed</a></div></details>{{else}}<span class="ver">{{.P.Version}}</span>{{end}}{{end}}{{if .P.Side}}<button class="burger" id="burger" type="button" aria-label="Menu" aria-expanded="false" aria-controls="links" hidden><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M2 6h16M2 14h16"/></svg></button>{{end}}<nav id="links" aria-label="Main">{{range $i, $l := .P.Menu}}{{if .Sub}}<div class="drop"><button type="button" aria-expanded="false" aria-controls="drop-{{$i}}">{{.Text}}<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 4.5 6 8l3.5-3.5"/></svg></button><div class="list" id="drop-{{$i}}">{{range .Sub}}<a href="{{.Href}}"{{if .Here}} aria-current="page"{{end}}>{{.Text}}</a>{{end}}</div></div>{{else}}<a href="{{.Href}}"{{if .Here}} aria-current="page"{{end}}{{with .ID}} id="{{.}}" hidden{{end}}>{{.Text}}</a>{{end}}{{end}}</nav>
<div class="ends">{{if .P.Version}}<button class="tool ask" id="ask" type="button" data-open="asker" aria-label="Ask AI" aria-expanded="false" aria-controls="asker" hidden><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M8 3.500 9.600 8 14 9.600 9.600 11.200 8 15.700 6.400 11.200 2 9.600 6.400 8zM15.200 2.500v4M13.200 4.500h4M15.700 14v3M14.200 15.500h3"/></svg><span>Ask AI</span></button><button class="tool seek" type="button" data-open="finder" aria-label="Search the documentation" hidden><svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="9" cy="9" r="5.500"/><path d="m13.200 13.200 4 4"/></svg><span>Search</span><kbd data-key="K"></kbd></button>{{end}}<button class="theme" id="theme" type="button" aria-label="Change colours" hidden><svg viewBox="0 0 20 20" aria-hidden="true"><g class="light"><circle cx="10" cy="10" r="3.600"/><path d="M10 1.800v2.200M10 16v2.200M1.800 10H4M16 10h2.200M4.200 4.200l1.600 1.600M14.200 14.200l1.600 1.600M15.800 4.200l-1.600 1.600M5.800 14.200l-1.600 1.600"/></g><path class="dark" d="M16.800 11.900A7.200 7.200 0 1 1 8.100 3.200a5.800 5.800 0 0 0 8.700 8.700z"/><g class="auto"><circle cx="10" cy="10" r="7.200"/><path class="half" d="M10 2.800a7.200 7.200 0 0 1 0 14.400z"/></g></svg></button>{{range .P.Side}}{{if .Repo}}<a class="pill repo" href="{{.Href}}" aria-label="{{.Text}} Harmattan on GitHub"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>{{.Text}}</a>{{else}}<a class="pill{{if .Here}} night{{end}}" href="{{.Href}}">{{.Text}}</a>{{end}}{{end}}</div></header>
{{.P.Body}}
{{if .P.Foot}}<footer class="sitefoot"><div class="foot"><div class="says"><p>Every child, every patient, every claim in Nigeria should survive the trip between two systems.</p></div>{{range .P.Foot}}<div class="col"><strong>{{.Title}}</strong>{{range .Links}}<a href="{{.Href}}">{{.Text}}</a>{{end}}</div>{{end}}</div>
<div class="sign"><p>Use invented patients only. An answer is a practice check, not a government certificate.{{if .P.Side}} HL7® and FHIR® are registered trademarks of Health Level Seven International, and their use does not mean HL7 endorses Harmattan.{{end}}</p>{{.Mark}}<p class="right">Free and open source, Apache 2.0{{if .P.Side}}<button type="button" id="choices" hidden>Cookie choices</button>{{end}}</p></div><div class="giant" aria-hidden="true">{{.Logo}}</div></footer>{{end}}
{{if .P.Side}}<section class="notice" id="notice" aria-label="Cookie notice" hidden><p><strong>We don’t track you.</strong> This site has no analytics and no advertising cookies. <a href="{{.P.Root}}docs/security#this-website">Learn more</a></p>
<p>Accept, and this browser remembers your light or dark colours. Decline, and it forgets them when you close the tab.</p>
<div class="more" id="more" hidden><label class="tick"><input type="checkbox" id="keep"> Remember my colours</label><p>Tracking: none, so there is nothing to switch off.</p></div>
<div class="acts"><button type="button" class="link" id="set" aria-expanded="false" aria-controls="more">Cookie settings</button><button type="button" class="yes" id="yes">Accept</button><button type="button" class="no" id="no">Decline</button></div></section>{{end}}
{{if .P.Version}}<dialog class="finder" id="finder" aria-label="Search the documentation"><div class="head"><span>{{.Logo}}</span><button class="tool" type="button" id="turn"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M8 3.500 9.600 8 14 9.600 9.600 11.200 8 15.700 6.400 11.200 2 9.600 6.400 8zM15.200 2.500v4M13.200 4.500h4"/></svg><span>Ask AI</span></button><button class="shut" type="button" aria-label="Close search"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 5 10 10M15 5 5 15"/></svg><span>Close</span></button></div><div class="line"><svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="9" cy="9" r="5.500"/><path d="m13.200 13.200 4 4"/></svg><input type="search" id="seek" aria-label="Search guides, rules and commands" placeholder="Search the documentation" autocomplete="off" role="combobox" aria-expanded="true" aria-controls="seen" aria-autocomplete="list"></div><p role="status" id="count"></p><ul id="seen" role="listbox" aria-label="Pages"></ul></dialog>
<aside class="asker" id="asker" aria-labelledby="asker-t" hidden><header><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M8 3.500 9.600 8 14 9.600 9.600 11.200 8 15.700 6.400 11.200 2 9.600 6.400 8zM15.200 2.500v4M13.200 4.500h4M15.700 14v3M14.200 15.500h3"/></svg><strong>Ask AI</strong><button class="shut" type="button" aria-label="Close"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 5 10 10M15 5 5 15"/></svg></button></header>
<div class="talk"><h2 id="asker-t">Ask about Harmattan</h2><p>Type a question. We find the pages that answer it, then your own AI assistant reads them.</p><div class="starts" id="starts"></div><div id="fits" hidden><h3>Pages that go with your question</h3><ul id="fit"></ul></div></div>
<div class="send"><p class="about" id="about" hidden><span>About <strong></strong></span><button class="shut" type="button" aria-label="Stop asking about this"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="m5 5 10 10M15 5 5 15"/></svg></button></p><label class="sr" for="question">Your question</label><textarea id="question" rows="3" maxlength="600" placeholder="Why was my record rejected?"></textarea><div class="to"><a class="main" id="claude" target="_blank" rel="noopener noreferrer" href="https://claude.ai/new">Ask Claude</a><a class="quiet" id="gpt" target="_blank" rel="noopener noreferrer" href="https://chatgpt.com/">Ask ChatGPT</a><button class="quiet" type="button" id="carry">Copy</button></div><p id="went" role="status"></p><p>Nothing leaves this page until you choose. Never include a real patient’s details. AI can be wrong, so check its answer on the page.</p></div></aside>
{{end}}<script src="{{.P.Root}}ui.js"></script>{{range .P.Scripts}}<script src="{{$.P.Root}}{{.}}"></script>{{end}}</body></html>
`)))
