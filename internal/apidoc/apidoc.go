// Package apidoc turns the OpenAPI contracts into something people read, so there is only one source.
package apidoc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/harmattan-fhir/harmattan/api"
	"github.com/harmattan-fhir/harmattan/internal/look"
)

// Names lists the services, in the order to read them.
var Names = []string{"practice", "receive", "live"}

type schema struct {
	Ref         string            `json:"$ref"`
	Type        string            `json:"type"`
	Format      string            `json:"format"`
	Description string            `json:"description"`
	Enum        []string          `json:"enum"`
	Const       any               `json:"const"`
	Items       *schema           `json:"items"`
	Required    []string          `json:"required"`
	Properties  map[string]schema `json:"properties"`
	More        json.RawMessage   `json:"additionalProperties"`
}

type content map[string]struct {
	Schema  schema          `json:"schema"`
	Example json.RawMessage `json:"example"`
}

type operation struct {
	Summary, Description string
	Security             *[]json.RawMessage
	Parameters           []struct {
		Name, In, Description string
		Required              bool
		Schema                schema
	}
	RequestBody *struct{ Content content }
	Responses   map[string]struct {
		Description string
		Headers     map[string]struct{ Description string }
		Content     content
	}
}

type contract struct {
	Info       struct{ Title, Summary, Description string }
	Servers    []struct{ URL string }
	Paths      map[string]map[string]operation
	Components struct {
		Schemas         map[string]schema
		SecuritySchemes map[string]struct{ Type, Scheme, Description string }
	}
}

// JSON serves one contract.
func JSON(name string) http.HandlerFunc {
	raw := file(name)
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write(raw)
	}
}

// Page serves one contract as a page that needs no internet.
func Page(name string, menu []look.Link) http.HandlerFunc {
	d := read(name)
	var body, b bytes.Buffer
	err := page.Execute(&body, d)
	if err == nil {
		err = look.Page{Title: d.Title + " API | Harmattan", Home: "./", Menu: menu, Body: template.HTML(body.String()), Styles: []string{"docs.css"}}.Write(&b)
	}
	if err != nil {
		panic(err) // a build mistake, caught by the tests
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b.Bytes())
	}
}

// ID is a call's place on its page.
func (c call) ID() string { return slug(c.Method + " " + c.Path) }

// ID is a shape's place on its page.
func (s shape) ID() string { return "shape-" + slug(s.Name) }

func slug(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }), "-")
}

func file(name string) []byte {
	raw, err := api.Files.ReadFile(name + ".json")
	if err != nil {
		panic("missing contract " + name) // a build mistake, caught by the tests
	}
	return raw
}

type field struct{ Name, Kind, Need, About string }

type call struct {
	Method, Path, Summary, About, Open string
	Takes                              []field
	Sends                              []string
	Example                            string
	Gives                              []field
}

type shape struct {
	Name, About string
	Fields      []field
}

type document struct {
	Title, Summary, Address string
	About                   []string
	SignIn                  []string
	Calls                   []call
	Shapes                  []shape
}

func read(name string) document {
	var c contract
	if err := json.Unmarshal(file(name), &c); err != nil {
		panic(err) // a build mistake, caught by the tests
	}
	d := document{Title: c.Info.Title, Summary: c.Info.Summary, Address: c.Servers[0].URL, About: strings.Split(c.Info.Description, "\n\n")}
	for _, k := range slices.Sorted(maps.Keys(c.Components.SecuritySchemes)) {
		x := c.Components.SecuritySchemes[k]
		d.SignIn = append(d.SignIn, x.Scheme+": "+x.Description)
	}
	for _, path := range slices.Sorted(maps.Keys(c.Paths)) {
		for _, method := range []string{"get", "post", "put", "delete"} {
			o, ok := c.Paths[path][method]
			if !ok {
				continue
			}
			x := call{Method: strings.ToUpper(method), Path: path, Summary: o.Summary, About: o.Description}
			if len(d.SignIn) > 0 && o.Security != nil && len(*o.Security) == 0 {
				x.Open = "Needs no sign-in."
			}
			for _, p := range o.Parameters {
				x.Takes = append(x.Takes, field{p.Name, p.In + ", " + kind(p.Schema), need(p.Required), p.Description})
			}
			if o.RequestBody != nil {
				for _, t := range slices.Sorted(maps.Keys(o.RequestBody.Content)) {
					b := o.RequestBody.Content[t]
					x.Sends = append(x.Sends, kind(b.Schema)+" as "+t)
					if len(b.Example) > 0 {
						var tidy bytes.Buffer
						_ = json.Compact(&tidy, b.Example)
						x.Example = tidy.String()
					}
				}
			}
			for _, status := range slices.Sorted(maps.Keys(o.Responses)) {
				r := o.Responses[status]
				g := field{Name: status, About: r.Description}
				for _, t := range slices.Sorted(maps.Keys(r.Content)) {
					g.Kind = kind(r.Content[t].Schema)
					if t == "text/html" || t == "text/plain" {
						g.Kind = t
					}
				}
				for _, h := range slices.Sorted(maps.Keys(r.Headers)) {
					g.About += " Header " + h + ": " + r.Headers[h].Description
				}
				x.Gives = append(x.Gives, g)
			}
			d.Calls = append(d.Calls, x)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(c.Components.Schemas)) {
		x := c.Components.Schemas[k]
		s := shape{Name: k, About: x.Description}
		if len(x.Enum) > 0 {
			s.About = "One of " + strings.Join(x.Enum, ", ") + ". " + s.About
		}
		for _, f := range slices.Sorted(maps.Keys(x.Properties)) {
			p := x.Properties[f]
			about := p.Description
			if len(p.Enum) > 0 {
				about = strings.TrimSpace("One of " + strings.Join(p.Enum, ", ") + ". " + about)
			}
			s.Fields = append(s.Fields, field{f, kind(p), need(slices.Contains(x.Required, f)), about})
		}
		d.Shapes = append(d.Shapes, s)
	}
	return d
}

func need(yes bool) string {
	if yes {
		return "always"
	}
	return "sometimes"
}

func kind(s schema) string {
	switch {
	case s.Ref != "":
		return s.Ref[strings.LastIndex(s.Ref, "/")+1:]
	case s.Type == "array" && s.Items != nil:
		return "list of " + kind(*s.Items)
	case s.Const != nil:
		return fmt.Sprint(s.Const)
	case s.Format != "":
		return s.Format
	}
	return s.Type
}

// Markdown writes every contract as one document for docs/api.md.
func Markdown() []byte {
	var w bytes.Buffer
	cell := strings.NewReplacer("|", `\|`, "\n", " ").Replace
	table := func(heads string, fields []field, all bool) {
		n := strings.Count(heads, "|") + 1
		fmt.Fprintf(&w, "| %s |\n|%s\n", heads, strings.Repeat("---|", n))
		for _, f := range fields {
			if all {
				fmt.Fprintf(&w, "| `%s` | %s | %s | %s |\n", f.Name, cell(f.Kind), f.Need, cell(f.About))
			} else {
				fmt.Fprintf(&w, "| %s | %s | %s |\n", f.Name, cell(f.Kind), cell(f.About))
			}
		}
		fmt.Fprintln(&w)
	}
	fmt.Fprint(&w, "<!-- Made from the files in api/. Change those, then run: go test ./internal/apidoc -update -->\n# API\n\nHarmattan has three small HTTP services. Each has an OpenAPI 3.1 contract, which you can load into Postman, Insomnia or a code generator. While `harmattan serve` or `harmattan receive` runs, the same pages are at `/api.html` and `/openapi.json`.\n\n")
	for _, n := range Names {
		d := read(n)
		fmt.Fprintf(&w, "- [%s](#%s): %s Contract: [`api/%s.json`](../api/%s.json)\n", d.Title, strings.ReplaceAll(strings.ToLower(d.Title), " ", "-"), d.Summary, n, n)
	}
	fmt.Fprint(&w, "\nTo use Harmattan from Go without HTTP, see [the library](library.md). For AI agents, see [AI agents](agents.md).\n\n**What stays the same:** `schemaVersion` goes up when a field is removed or changes meaning. New fields can appear at any time, so ignore ones you don't know.\n")
	for _, n := range Names {
		d := read(n)
		fmt.Fprintf(&w, "\n## %s\nAddress: `%s`\n\n%s\n\n", d.Title, d.Address, strings.Join(d.About, "\n\n"))
		if len(d.SignIn) > 0 {
			fmt.Fprint(&w, "**Sign-in**\n")
			for _, s := range d.SignIn {
				fmt.Fprintf(&w, "- %s\n", s)
			}
			fmt.Fprintln(&w)
		}
		for _, c := range d.Calls {
			fmt.Fprintf(&w, "### %s\n`%s %s`\n\n", c.Summary, c.Method, c.Path)
			if s := strings.TrimSpace(c.About + " " + c.Open); s != "" {
				fmt.Fprintf(&w, "%s\n\n", s)
			}
			if len(c.Takes) > 0 {
				table("Name | Where and kind | Needed | What it is", c.Takes, true)
			}
			if len(c.Sends) > 0 {
				fmt.Fprintf(&w, "Send: %s\n\n", strings.Join(c.Sends, ", or "))
			}
			if c.Example != "" {
				fmt.Fprintf(&w, "```bash\ncurl -s '%s%s' -H 'Content-Type: application/json' -d '%s'\n```\n\n", d.Address, c.Path, c.Example)
			}
			table("Status | Gives | Meaning", c.Gives, false)
		}
		fmt.Fprint(&w, "### Shapes\n")
		for _, s := range d.Shapes {
			fmt.Fprintf(&w, "**%s.** %s\n\n", s.Name, s.About)
			if len(s.Fields) > 0 {
				table("Field | Kind | There | What it is", s.Fields, true)
			}
		}
	}
	return append(bytes.TrimRight(w.Bytes(), "\n"), '\n')
}

var page = template.Must(template.New("api").Funcs(template.FuncMap{"plain": strings.NewReplacer("**", "", "`", "").Replace}).Parse(strings.TrimSpace(`
<div class="docs"><nav class="contents" aria-label="Calls"><strong>Calls</strong>{{range .Calls}}<a href="#{{.ID}}">{{.Summary}}</a>{{end}}<strong>Shapes</strong>{{range .Shapes}}<a href="#{{.ID}}">{{.Name}}</a>{{end}}</nav>
<main id="main" class="text wide"><h1>{{.Title}} API</h1><p class="lead">{{.Summary}}</p>{{range .About}}<p>{{plain .}}</p>{{end}}<p>Address: <code>{{.Address}}</code>. <a href="openapi.json">Get the OpenAPI file</a></p>
{{range .Calls}}<section class="call" id="{{.ID}}"><h2>{{.Summary}}</h2><p><code class="route"><b>{{.Method}}</b> {{.Path}}</code></p>{{with .About}}<p>{{plain .}}</p>{{end}}{{with .Open}}<p>{{.}}</p>{{end}}
{{with .Takes}}<div class="scroll" tabindex="0" role="region" aria-label="What it takes"><table><thead><tr><th scope="col">Name</th><th scope="col">Where and kind</th><th scope="col">Needed</th><th scope="col">What it is</th></tr></thead><tbody>{{range .}}<tr><td><code>{{.Name}}</code></td><td>{{.Kind}}</td><td>{{.Need}}</td><td>{{.About}}</td></tr>{{end}}</tbody></table></div>{{end}}
{{range .Sends}}<p>Send: {{.}}</p>{{end}}{{with .Example}}<div class="code" data-copy><pre tabindex="0">{{.}}</pre></div>{{end}}
<div class="scroll" tabindex="0" role="region" aria-label="What it gives"><table><thead><tr><th scope="col">Status</th><th scope="col">Gives</th><th scope="col">Meaning</th></tr></thead><tbody>{{range .Gives}}<tr><td>{{.Name}}</td><td>{{.Kind}}</td><td>{{.About}}</td></tr>{{end}}</tbody></table></div></section>{{end}}
<h2>Shapes</h2>{{range .Shapes}}<section id="{{.ID}}"><h3>{{.Name}}</h3><p>{{plain .About}}</p>{{with .Fields}}<div class="scroll" tabindex="0" role="region" aria-label="Fields"><table><thead><tr><th scope="col">Field</th><th scope="col">Kind</th><th scope="col">There</th><th scope="col">What it is</th></tr></thead><tbody>{{range .}}<tr><td><code>{{.Name}}</code></td><td>{{.Kind}}</td><td>{{.Need}}</td><td>{{plain .About}}</td></tr>{{end}}</tbody></table></div>{{end}}</section>{{end}}</main></div>`)))
