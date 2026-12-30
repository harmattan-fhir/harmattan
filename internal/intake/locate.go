package intake

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Spot is a place in a file. Lines and columns count from 1; a column is one UTF-16 unit.
type Spot struct{ Line, Column, EndLine, EndColumn int }

// Locate finds each path, such as entry[2].resource.name[0], in the text of the document.
// A part that is missing gives the nearest part around it that is there.
func (d Doc) Locate(paths []string) []Spot {
	root := &part{}
	ends := make([]*part, len(paths))
	for i, p := range paths {
		ends[i] = root.at(p)
	}
	if d.lines != nil {
		plain := make([]*part, len(paths))
		for i, p := range paths { // JSON keeps what is said about a plain value apart, as _birthDate; other files do not
			plain[i] = root.at(strings.ReplaceAll(strings.TrimPrefix(p, "_"), "._", "."))
		}
		return d.origin(root, ends, plain)
	}
	dec := json.NewDecoder(bytes.NewReader(d.Raw))
	dec.UseNumber()
	root.to = min(1, len(d.Raw))
	root.seen = true
	l := locator{raw: d.Raw, dec: dec}
	l.value(root)
	want := make([]int, 0, 2*len(paths))
	for i, e := range ends {
		for !e.seen {
			e = e.up
		}
		ends[i] = e
		want = append(want, e.from, e.to)
	}
	spots, at := make([]Spot, len(paths)), d.positions(want)
	for i, e := range ends {
		a, b := at[e.from], at[e.to]
		spots[i] = Spot{a[0], a[1], b[0], b[1]}
	}
	return spots
}

// origin is Locate for a document made from another kind of file: the line in that file, and no column.
func (d Doc) origin(root *part, ends, plain []*part) []Spot {
	d.lines(func(path string, line int) {
		p := root
		for _, step := range strings.FieldsFunc(strings.ReplaceAll(path, "[", ".["), func(r rune) bool { return r == '.' }) {
			if p = p.member(step); p == nil {
				return
			}
		}
		p.seen, p.from = true, line
	})
	spots := make([]Spot, len(ends))
	for i, e := range ends {
		e, deep := e.near()
		if other, more := plain[i].near(); more > deep {
			e = other
		}
		spots[i] = Spot{e.from, 1, e.from, 2}
	}
	return spots
}

// part is one step of a wanted path, and where the document has it.
type part struct {
	up       *part
	kids     map[string]*part
	seen     bool
	from, to int
}

// near is the closest part the file has, from this one outwards, and how deep it is.
func (p *part) near() (*part, int) {
	for !p.seen {
		p = p.up
	}
	deep := 0
	for up := p.up; up != nil; up = up.up {
		deep++
	}
	return p, deep
}

func (p *part) at(path string) *part {
	for _, step := range strings.FieldsFunc(strings.ReplaceAll(path, "[", ".["), func(r rune) bool { return r == '.' }) {
		if name, _, ok := strings.Cut(step, ":"); ok && step[0] != '[' {
			step = name // a slice name is the guide's, not the record's
		}
		k := p.kids[step]
		if k == nil {
			k = &part{up: p}
			if p.kids == nil {
				p.kids = map[string]*part{}
			}
			p.kids[step] = k
		}
		p = k
	}
	return p
}

// forget clears an earlier copy of a repeated field: the last one is the one that was checked.
func (p *part) forget() {
	p.seen = false
	for _, k := range p.kids {
		k.forget()
	}
}

// member finds the wanted part for a field. The standard writes occurrence for occurrenceDateTime.
func (p *part) member(key string) *part {
	if k := p.kids[key]; k != nil {
		return k
	}
	for name, k := range p.kids {
		if rest, ok := strings.CutPrefix(key, name); ok && !k.seen && rest[0] >= 'A' && rest[0] <= 'Z' {
			return k
		}
	}
	return nil
}

type locator struct {
	raw []byte
	dec *json.Decoder
}

func (l locator) next() int {
	i := int(l.dec.InputOffset())
	for i < len(l.raw) && strings.IndexByte(" \t\r\n,:", l.raw[i]) >= 0 {
		i++
	}
	return i
}

// value reads one value. It reports false when the text ends early, which intake has already ruled out.
func (l locator) value(p *part) bool {
	if p == nil || (len(p.kids) == 0 && l.opens()) {
		var skip json.RawMessage
		return l.dec.Decode(&skip) == nil
	}
	t, err := l.dec.Token()
	if err != nil {
		return false
	}
	switch t {
	case json.Delim('{'):
		for l.dec.More() {
			from := l.next()
			t, err := l.dec.Token()
			key, ok := t.(string)
			if err != nil || !ok {
				return false
			}
			k := p.member(key)
			if k != nil {
				k.forget()
				k.seen, k.from, k.to = true, from, int(l.dec.InputOffset())
			}
			if !l.value(k) {
				return false
			}
		}
	case json.Delim('['):
		for i := 0; l.dec.More(); i++ {
			k := p.kids["["+strconv.Itoa(i)+"]"]
			if k != nil {
				k.seen, k.from = true, l.next()
				k.to = k.from + 1
			}
			if !l.value(k) {
				return false
			}
		}
	default:
		p.to = int(l.dec.InputOffset()) // a plain value is marked whole
		return true
	}
	_, err = l.dec.Token()
	return err == nil
}

func (l locator) opens() bool {
	i := l.next()
	return i < len(l.raw) && (l.raw[i] == '{' || l.raw[i] == '[')
}

// positions turns offsets into lines and columns in one pass, however long the lines are.
func (d Doc) positions(offsets []int) map[int][2]int {
	slices.Sort(offsets)
	line, col := 1+bytes.Count(d.Before, []byte("\n")), 1
	col += width(d.Before[bytes.LastIndexByte(d.Before, '\n')+1:])
	out, from := make(map[int][2]int, len(offsets)), 0
	for _, to := range offsets {
		step := d.Raw[from:to]
		if n := bytes.Count(step, []byte("\n")); n > 0 {
			line, col = line+n, 1
			step = step[bytes.LastIndexByte(step, '\n')+1:]
		}
		col += width(step)
		out[to], from = [2]int{line, col}, to
	}
	return out
}

func width(b []byte) (n int) {
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if n++; r > 0xffff {
			n++
		}
		b = b[size:]
	}
	return n
}
