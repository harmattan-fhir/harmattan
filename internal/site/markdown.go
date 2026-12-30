package site

import (
	"bytes"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// heading is one entry of "on this page".
type heading struct {
	ID, Text string
	Level    int
}

// markdown turns our own documents into HTML. It knows only what they use, escapes everything, and
// refuses what it does not know, so a page can never come out quietly broken.
type markdown struct {
	out   bytes.Buffer
	heads []heading
	ids   map[string]int
	link  func(string) (string, bool) // where a link leads, or false to show plain text
	try   func([]example) (string, error)
	rule  func(string) (string, bool) // the page of a rule, or false when it has none here
	size  func(string) [2]string      // how wide and high a picture is, so the page does not jump
	calm  bool                        // inside a link or a heading, where a second link would be wrong
}

var (
	bullet  = regexp.MustCompile(`^[-*] +`)
	counted = regexp.MustCompile(`^\d+\. +`)
	rule    = regexp.MustCompile(`^\|?[\s:|-]+\|[\s:|-]*$`)
	fence   = regexp.MustCompile("^```([a-z]*) *(.*)$")
	titled  = regexp.MustCompile(`^try "([^"]+)"$`)
	codes   = regexp.MustCompile(`\bNG-[A-Z]+-\d{3}\b`)
	picture = regexp.MustCompile(`^!\[([^\]]+)\]\(([^)\s]+\.svg)\)$`)
	option  = regexp.MustCompile(`(^| )(--?[A-Za-z][A-Za-z-]{1,22})`) // kept on one line inside a longer command
	byCase  = regexp.MustCompile(`^case=([a-z0-9-]+)$`)
)

func (md *markdown) render(src string) error {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); {
		l := lines[i]
		switch {
		case strings.TrimSpace(l) == "" || strings.HasPrefix(l, "<!--") && strings.HasSuffix(l, "-->"):
			i++
		case strings.HasPrefix(l, "```"):
			next, err := md.code(lines, i)
			if err != nil {
				return err
			}
			i = next
		case strings.HasPrefix(l, "#"):
			level := len(l) - len(strings.TrimLeft(l, "#"))
			md.heading(level, strings.TrimSpace(l[level:]))
			i++
		case strings.HasPrefix(l, "> "):
			var part []string
			for ; i < len(lines) && strings.HasPrefix(lines[i], ">"); i++ {
				part = append(part, strings.TrimSpace(lines[i][1:]))
			}
			fmt.Fprintf(&md.out, "<blockquote><p>%s</p></blockquote>\n", md.inline(strings.Join(part, " ")))
		case picture.MatchString(l):
			if md.size == nil {
				return fmt.Errorf("line %d: this page cannot show a picture. Describe it in words, or link to it", i+1)
			}
			m := picture.FindStringSubmatch(l)
			to, ok := md.link(m[2])
			size := md.size(m[2])
			if !ok || size[0] == "" {
				return fmt.Errorf("line %d: the picture %s is missing, or has no size", i+1, m[2])
			}
			fmt.Fprintf(&md.out, `<div class="scroll picture" tabindex="0" role="region" aria-label="Diagram"><img src="%s" alt="%s" width="%s" height="%s"></div>`+"\n", html.EscapeString(to), html.EscapeString(m[1]), size[0], size[1])
			i++
		case strings.HasPrefix(l, "|") && i+1 < len(lines) && rule.MatchString(lines[i+1]):
			i = md.table(lines, i)
		case bullet.MatchString(l):
			i = md.list(lines, i, "ul", bullet)
		case counted.MatchString(l):
			i = md.list(lines, i, "ol", counted)
		case strings.HasPrefix(l, "  ") || strings.HasPrefix(l, "\t"):
			return fmt.Errorf("line %d is indented, which the pages do not support", i+1)
		default:
			var part []string
			for ; i < len(lines) && !starts(lines[i]); i++ {
				part = append(part, strings.TrimSpace(lines[i]))
			}
			if len(part) == 0 {
				return fmt.Errorf("line %d is not understood", i+1)
			}
			fmt.Fprintf(&md.out, "<p>%s</p>\n", md.inline(strings.Join(part, " ")))
		}
	}
	return nil
}

// starts says whether a line ends the paragraph before it.
func starts(l string) bool {
	return strings.TrimSpace(l) == "" || strings.HasPrefix(l, "```") || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "|") || strings.HasPrefix(l, "> ") || bullet.MatchString(l) || counted.MatchString(l)
}

func (md *markdown) heading(level int, text string) {
	plain := bare(text)
	id := slug(plain)
	if md.ids == nil {
		md.ids = map[string]int{}
	}
	md.ids[id]++
	if n := md.ids[id]; n > 1 {
		id = fmt.Sprintf("%s-%d", id, n-1)
	}
	if level == 1 {
		fmt.Fprintf(&md.out, "<h1>%s</h1>\n", md.inline(text))
		return
	}
	md.heads = append(md.heads, heading{id, plain, level})
	fmt.Fprintf(&md.out, `<h%d id="%s">%s<a class="anchor" href="#%s" aria-label="Link to %s">#</a></h%d>`+"\n", level, id, md.inline(text), id, html.EscapeString(plain), level)
}

// slug matches the way code hosts name headings, so one link works in both places.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// linked is a link whose text holds no other link.
var linked = regexp.MustCompile("\\[(?:`[^`]*`|[^\\]])+\\]\\([^)\\s]+\\)")

var marks = regexp.MustCompile("\\*\\*|`|\\[([^\\]]*)\\]\\([^)]*\\)")

// bare is the text without its marks.
func bare(s string) string { return marks.ReplaceAllString(s, "$1") }

func (md *markdown) list(lines []string, i int, tag string, mark *regexp.Regexp) int {
	fmt.Fprintf(&md.out, "<%s>", tag)
	for i < len(lines) && mark.MatchString(lines[i]) {
		item := mark.ReplaceAllString(lines[i], "")
		for i++; i < len(lines) && strings.HasPrefix(lines[i], "  ") && strings.TrimSpace(lines[i]) != ""; i++ {
			item += " " + strings.TrimSpace(lines[i])
		}
		fmt.Fprintf(&md.out, "<li>%s</li>", md.inline(item))
	}
	fmt.Fprintf(&md.out, "</%s>\n", tag)
	return i
}

// table names its parts itself, because on a phone each row becomes a block and browsers then forget it is a table.
func (md *markdown) table(lines []string, i int) int {
	heads := cells(lines[i])
	class := "rows"
	if len(heads) == 2 {
		class = "rows pair" // the first part reads as a title, so the second needs no label
	}
	fmt.Fprintf(&md.out, `<div class="scroll" tabindex="0" role="region" aria-label="Table"><table role="table" class="%s"><thead role="rowgroup"><tr role="row">`, class)
	for _, c := range heads {
		fmt.Fprintf(&md.out, `<th scope="col" role="columnheader">%s</th>`, md.inline(c))
	}
	md.out.WriteString(`</tr></thead><tbody role="rowgroup">`)
	for i += 2; i < len(lines) && strings.HasPrefix(lines[i], "|"); i++ {
		md.out.WriteString(`<tr role="row">`)
		for n, c := range cells(lines[i]) {
			label := ""
			if n > 0 && n < len(heads) && len(heads) > 2 {
				label = strings.NewReplacer("`", "", "*", "").Replace(heads[n])
			}
			text := md.inline(c)
			if x, ok := verdicts[strings.ToLower(c)]; ok {
				text = `<span class="verdict">` + string(shapes[x]) + strings.ToUpper(c[:1]) + c[1:] + `</span>`
			}
			fmt.Fprintf(&md.out, `<td role="cell" data-label="%s">%s</td>`, html.EscapeString(label), text)
		}
		md.out.WriteString("</tr>")
	}
	md.out.WriteString("</tbody></table></div>\n")
	return i
}

var verdicts = map[string]rules.Answer{"accept": rules.Accept, "flag": rules.Flag, "reject": rules.Reject}

func cells(l string) []string {
	l = strings.ReplaceAll(strings.Trim(strings.TrimSpace(l), "|"), `\|`, "\x00")
	out := strings.Split(l, "|")
	for i := range out {
		out[i] = strings.TrimSpace(strings.ReplaceAll(out[i], "\x00", "|"))
	}
	return out
}

// code writes a block. Records next to each other that can be tried become one set of tabs.
func (md *markdown) code(lines []string, i int) (int, error) {
	var set []example
	for {
		at := i
		f := fence.FindStringSubmatch(lines[i])
		if f == nil {
			return 0, fmt.Errorf("line %d: a block nobody understands", at+1)
		}
		var body []string
		for i++; i < len(lines) && lines[i] != "```"; i++ {
			body = append(body, lines[i])
		}
		if i == len(lines) {
			return 0, fmt.Errorf("line %d: the block never ends", at+1)
		}
		i++
		text := strings.Join(body, "\n")
		x := example{Record: text}
		if t := titled.FindStringSubmatch(f[2]); t != nil {
			x.Title = t[1]
		} else if c := byCase.FindStringSubmatch(f[2]); c != nil {
			x.Case = c[1]
		} else if f[2] != "" {
			return 0, fmt.Errorf("line %d: %q is not understood", at+1, f[2])
		} else {
			fmt.Fprintf(&md.out, `<div class="code" data-copy><pre tabindex="0"><code>%s</code></pre></div>`+"\n", paint(f[1], text))
			return i, nil
		}
		set = append(set, x)
		next := i
		for next < len(lines) && strings.TrimSpace(lines[next]) == "" {
			next++
		}
		if next < len(lines) && strings.HasPrefix(lines[next], "```json try") {
			i = next
			continue
		}
		if md.try == nil {
			return 0, fmt.Errorf("line %d: this page cannot run an example. Start the block with ```json alone", at+1)
		}
		s, err := md.try(set)
		if err != nil {
			return 0, fmt.Errorf("line %d: %w", at+1, err)
		}
		md.out.WriteString(s)
		return i, nil
	}
}

var token = regexp.MustCompile(`"(?:[^"\\]|\\.)*"(\s*:)?|\b(?:true|false|null)\b|-?\b\d+(?:\.\d+)?\b`)

// paint colours JSON. Everything else is only escaped.
func paint(kind, text string) string {
	if kind != "json" {
		return html.EscapeString(text)
	}
	var b strings.Builder
	last := 0
	for _, m := range token.FindAllStringSubmatchIndex(text, -1) {
		b.WriteString(html.EscapeString(text[last:m[0]]))
		t, class, tail := text[m[0]:m[1]], "n", ""
		if m[2] >= 0 {
			class, tail, t = "k", text[m[2]:m[3]], text[m[0]:m[2]]
		} else if t[0] == '"' {
			class = "s"
		}
		fmt.Fprintf(&b, `<span class="%s">%s</span>%s`, class, html.EscapeString(t), tail)
		last = m[1]
	}
	b.WriteString(html.EscapeString(text[last:]))
	return b.String()
}

var inner = regexp.MustCompile("`([^`]+)`|\\*\\*(.+?)\\*\\*|\\[((?:`[^`]*`|[^\\]])+)\\]\\(([^)\\s]+)\\)|(https?://[^\\s<>()|,`]+[^\\s<>()|,.;:`])")

func (md *markdown) inline(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range inner.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(md.words(s[last:m[0]]))
		switch {
		case m[2] >= 0:
			code, class := s[m[2]:m[3]], ""
			if len(code) <= 24 && (strings.HasPrefix(code, "--") || strings.Contains(code, "-") && !strings.Contains(code, " ")) {
				class = ` class="whole"` // an option such as --stop-if-real stays on one line
			}
			text := html.EscapeString(code)
			if class == "" {
				text = option.ReplaceAllString(text, `$1<span class="whole">$2</span>`)
			}
			fmt.Fprintf(&b, "<code%s>%s</code>", class, text)
		case m[4] >= 0:
			fmt.Fprintf(&b, "<strong>%s</strong>", md.inline(s[m[4]:m[5]]))
		case m[6] >= 0:
			was := md.calm
			md.calm = true
			text := md.inline(s[m[6]:m[7]])
			md.calm = was
			if to, ok := md.link(s[m[8]:m[9]]); ok {
				fmt.Fprintf(&b, `<a href="%s">%s</a>`, html.EscapeString(to), text)
			} else {
				b.WriteString(text)
			}
		default:
			u := html.EscapeString(s[m[10]:m[11]])
			if strings.Contains(u, "://localhost") {
				b.WriteString("<code>" + u + "</code>")
			} else {
				fmt.Fprintf(&b, `<a href="%s">%s</a>`, u, u)
			}
		}
		last = m[1]
	}
	b.WriteString(md.words(s[last:]))
	return b.String()
}

// words is plain text, where the code of a rule leads to its page and never breaks over two lines.
func (md *markdown) words(s string) string {
	return codes.ReplaceAllStringFunc(html.EscapeString(s), func(code string) string {
		if md.rule != nil && !md.calm {
			if to, ok := md.rule(code); ok {
				return `<a class="whole" href="` + html.EscapeString(to) + `">` + code + `</a>`
			}
		}
		return `<span class="whole">` + code + `</span>`
	})
}
