package files

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	fhirSpace  = "http://hl7.org/fhir"
	xhtmlSpace = "http://www.w3.org/1999/xhtml"
	maxDepth   = 64
)

// r4 lists every field in FHIR R4 with its type; "*" marks one that repeats and "@" leads to its parts.
// XML does not show either, and JSON needs both.
//
//go:embed r4.txt
var r4 string

type field struct {
	kind string
	many bool
}

var types = sync.OnceValue(func() map[string]map[string]field {
	all := map[string]map[string]field{}
	for line := range strings.Lines(r4) {
		parts := strings.Fields(line)
		fields := map[string]field{}
		for _, p := range parts[1:] {
			name, kind, _ := strings.Cut(p, ":")
			kind, many := strings.CutSuffix(kind, "*")
			stem, choice := strings.CutSuffix(name, "[x]")
			if !choice {
				fields[name] = field{kind, many}
				continue
			}
			for k := range strings.SplitSeq(kind, ",") { // value[x] is written valueString, valueCode and so on
				fields[stem+strings.ToUpper(k[:1])+k[1:]] = field{k, many}
			}
		}
		all[parts[0]] = fields
	}
	return all
})

// object is one part of a record, with its fields in the order the file has them.
type object struct {
	names []string
	is    map[string]*values
}

// values is everything one field holds. More is the ids and extensions of plain values, which JSON keeps apart.
type values struct {
	many     bool
	all      []any
	more     []any
	has, too bool
}

func (o *object) at(name string, many bool) *values {
	if o.is == nil {
		o.is = map[string]*values{}
	}
	v := o.is[name]
	if v == nil {
		v = &values{many: many}
		o.is[name] = v
		o.names = append(o.names, name)
	}
	return v
}

func (o *object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	put := func(name string, v any) error {
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		var one bytes.Buffer
		e := json.NewEncoder(&one)
		e.SetEscapeHTML(false)
		if err := e.Encode(name); err != nil {
			return err
		}
		b.Write(bytes.TrimSpace(one.Bytes()))
		b.WriteByte(':')
		one.Reset()
		if err := e.Encode(v); err != nil {
			return err
		}
		b.Write(bytes.TrimSpace(one.Bytes()))
		return nil
	}
	b.WriteByte('{')
	for _, n := range o.names {
		v := o.is[n]
		list := func(all []any) any {
			if v.many || len(all) > 1 { // a field given twice stays twice, so the check finds it
				return all
			}
			return all[0]
		}
		if v.has {
			if err := put(n, list(v.all)); err != nil {
				return nil, err
			}
		}
		if v.too {
			if err := put("_"+n, list(v.more)); err != nil {
				return nil, err
			}
		}
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

type reader struct {
	raw   []byte
	d     *xml.Decoder
	see   func(path string, line int)
	parts int
}

func fromXML(raw []byte) (File, error) {
	record, err := (&reader{raw: raw}).record()
	if err != nil {
		return File{}, err
	}
	return File{Docs: []Doc{{Raw: pretty(record), Lines: func(see func(string, int)) { _, _ = (&reader{raw: raw, see: see}).record() }}}}, nil
}

func (x *reader) bad(what string) error {
	line, _ := x.d.InputPos()
	return fmt.Errorf("%s, near line %d", what, line)
}

// next gives the next start or end of an element. Text has no place in a FHIR record outside its narrative.
func (x *reader) next() (xml.Token, int, error) {
	for {
		from := int(x.d.InputOffset())
		t, err := x.d.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, 0, io.EOF
			}
			return nil, 0, x.bad("not valid XML")
		}
		switch t := t.(type) {
		case xml.StartElement, xml.EndElement:
			if x.parts++; x.parts > maxParts {
				return nil, 0, errParts
			}
			return t, from, nil
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return nil, 0, x.bad("not a FHIR record in XML: it has text where a value should be")
			}
		case xml.Directive:
			return nil, 0, x.bad("XML with a document type, which FHIR does not allow")
		}
	}
}

func (x *reader) record() (*object, error) {
	x.d = xml.NewDecoder(bytes.NewReader(x.raw))
	t, _, err := x.next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("not valid XML")
		}
		return nil, err
	}
	root, ok := t.(xml.StartElement)
	switch {
	case !ok:
		return nil, errors.New("not valid XML")
	case root.Name.Space == "urn:hl7-org:v3":
		return nil, errors.New("a CDA or HL7 version 3 document, not FHIR; turn it into FHIR first, then check what comes out")
	case root.Name.Space != fhirSpace:
		return nil, other("XML, but not a FHIR record")
	}
	o, err := x.resource(root, "", 0)
	if err != nil {
		return nil, err
	}
	if _, _, err := x.next(); err == nil {
		return nil, x.bad("more than one record in one XML file; put them in a Bundle")
	} else if !errors.Is(err, io.EOF) {
		return nil, err
	}
	return o, nil
}

func (x *reader) resource(from xml.StartElement, path string, depth int) (*object, error) {
	o := &object{}
	kind := o.at("resourceType", false)
	kind.has, kind.all = true, []any{from.Name.Local}
	return o, x.fill(o, from.Name.Local, true, from, path, depth)
}

// attribute says whether FHIR writes a field as an attribute: the id of a part, the address of an extension and a
// plain value. Everything else is an element. Reading one as the other would turn a wrong record into a right one.
func attribute(def string, record bool, name string) bool {
	return name == "id" && !record || name == "url" && def == "Extension" || name == "value" && def == "Element"
}

// about says whether an attribute is about the file and not the record: a namespace, or where its schema is.
func about(a xml.Attr) bool {
	return a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" ||
		a.Name.Space == "http://www.w3.org/2001/XMLSchema-instance" && (a.Name.Local == "schemaLocation" || a.Name.Local == "noNamespaceSchemaLocation")
}

// fill reads everything up to the end of an element.
func (x *reader) fill(o *object, def string, record bool, from xml.StartElement, path string, depth int) error {
	if depth > maxDepth {
		return errors.New("nested too deeply to be a health record")
	}
	if x.see != nil {
		line, _ := x.d.InputPos()
		x.see(path, line)
	}
	for _, a := range from.Attr {
		if about(a) {
			continue
		}
		if a.Name.Space != "" || !attribute(def, record, a.Name.Local) {
			return x.bad("not a FHIR record in XML: it has an attribute that FHIR does not")
		}
		v := o.at(a.Name.Local, false)
		if v.has {
			return x.bad("not valid XML: it gives one attribute twice")
		}
		v.has, v.all = true, []any{a.Value}
	}
	for {
		t, start, err := x.next()
		if errors.Is(err, io.EOF) {
			return x.bad("not valid XML")
		}
		if err != nil {
			return err
		}
		el, ok := t.(xml.StartElement)
		if !ok {
			return nil
		}
		if attribute(def, record, el.Name.Local) {
			return x.bad("not a FHIR record in XML: it has an element where FHIR has an attribute")
		}
		if err := x.child(o, def, el, start, path, depth+1); err != nil {
			return err
		}
	}
}

// narrative gives the text of a record as it stands in the file. When its names depend on something declared further
// out, which would be lost with the rest of the file, it is written again so that it stands by itself.
func (x *reader) narrative(el xml.StartElement, start int) (string, error) {
	var again strings.Builder
	var names []xml.Name // every name in it, as the whole file means them
	plain := true
	open := func(e xml.StartElement) {
		names = append(names, e.Name)
		plain = plain && e.Name.Space == xhtmlSpace
		again.WriteString("<" + e.Name.Local)
		if len(names) == 1 {
			again.WriteString(` xmlns="` + xhtmlSpace + `"`)
		}
		for _, a := range e.Attr {
			if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
				continue
			}
			names = append(names, a.Name)
			name := a.Name.Local
			if a.Name.Space == xmlSpace {
				name = "xml:" + name
			} else if a.Name.Space != "" {
				plain = false
			}
			again.WriteString(" " + name + `="` + inValue.Replace(a.Value) + `"`)
		}
		again.WriteString(">")
	}
	open(el)
	for deep := 1; deep > 0; {
		t, err := x.d.Token()
		if err != nil {
			return "", x.bad("not valid XML")
		}
		switch t := t.(type) {
		case xml.StartElement:
			if deep++; deep > 10*maxDepth {
				return "", errors.New("nested too deeply to be a health record")
			}
			open(t)
		case xml.EndElement:
			deep--
			again.WriteString("</" + t.Name.Local + ">")
		case xml.Directive, xml.ProcInst: // writing it again would lose this and mend the record
			plain = false
		case xml.CharData:
			again.WriteString(escape.Replace(string(t)))
		}
	}
	text := x.raw[start:x.d.InputOffset()]
	if slices.Equal(names, namesIn(text)) {
		return string(text), nil
	}
	if !plain {
		return "", x.bad("not a FHIR record in XML: its narrative is not XHTML")
	}
	return again.String(), nil
}

const xmlSpace = "http://www.w3.org/XML/1998/namespace"

var (
	escape  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\r", "&#13;")
	inValue = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\r", "&#13;", "\n", "&#10;", "\t", "&#9;")
)

// namesIn lists every name in a piece of XML read by itself, or nothing when it cannot be.
func namesIn(text []byte) (names []xml.Name) {
	d := xml.NewDecoder(bytes.NewReader(text))
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return names
		}
		if err != nil {
			return nil
		}
		if e, ok := t.(xml.StartElement); ok {
			names = append(names, e.Name)
			for _, a := range e.Attr {
				if a.Name.Space != "xmlns" && (a.Name.Space != "" || a.Name.Local != "xmlns") {
					names = append(names, a.Name)
				}
			}
		}
	}
}

func (x *reader) child(o *object, def string, el xml.StartElement, start int, path string, depth int) error {
	name := el.Name.Local
	f := types()[def][name]
	v := o.at(name, f.many)
	if path != "" {
		path += "."
	}
	path += name
	if f.many {
		path += "[" + strconv.Itoa(len(v.all)) + "]"
	}
	add := func(value, more any) {
		v.all, v.more = append(v.all, value), append(v.more, more)
		v.has, v.too = v.has || value != nil, v.too || more != nil
	}
	if f.kind == "xhtml" {
		if el.Name.Space != xhtmlSpace {
			return x.bad("not a FHIR record in XML: its narrative is not XHTML")
		}
		if x.see != nil {
			line, _ := x.d.InputPos()
			x.see(path, line)
		}
		text, err := x.narrative(el, start)
		if err != nil {
			return err
		}
		add(text, nil)
		return nil
	}
	if el.Name.Space != fhirSpace {
		return x.bad("not a FHIR record in XML: a part of it belongs to another standard")
	}
	switch {
	case f.kind == "Resource":
		for _, a := range el.Attr {
			if !about(a) {
				return x.bad("not a FHIR record in XML: it has an attribute that FHIR does not")
			}
		}
		t, _, err := x.next()
		inner, ok := t.(xml.StartElement)
		if err != nil || !ok || inner.Name.Space != fhirSpace {
			return x.bad("not a FHIR record in XML: a place for a record has none")
		}
		held, err := x.resource(inner, path, depth)
		if err != nil {
			return err
		}
		if t, _, err := x.next(); err != nil {
			return x.bad("not valid XML")
		} else if _, ok := t.(xml.EndElement); !ok {
			return x.bad("not a FHIR record in XML: a place for one record has two")
		}
		add(held, nil)
	case f.kind == "" || f.kind[0] >= 'a' && f.kind[0] <= 'z': // a plain value, or a field FHIR does not have
		one := &object{}
		if err := x.fill(one, "Element", false, el, path, depth); err != nil {
			return err
		}
		plain := one.is["value"]
		if plain == nil && f.kind == "" {
			add(one, nil)
			return nil
		}
		var value, more any
		if plain != nil {
			value = typed(f.kind, plain.all[0].(string))
			delete(one.is, "value")
			for i, n := range one.names {
				if n == "value" {
					one.names = append(one.names[:i:i], one.names[i+1:]...)
					break
				}
			}
		} else if len(one.names) == 0 {
			value = "" // an empty element is a mistake the check should see
		}
		if len(one.names) > 0 {
			more = one
		}
		add(value, more)
	default:
		one := &object{}
		if err := x.fill(one, strings.TrimPrefix(f.kind, "@"), false, el, path, depth); err != nil {
			return err
		}
		add(one, nil)
	}
	return nil
}

var number = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

var whole = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

// typed writes a value as JSON has it. One that does not fit its type stays text, so the check finds it.
func typed(kind, s string) any {
	switch kind {
	case "boolean":
		if s == "true" || s == "false" {
			return s == "true"
		}
	case "integer", "positiveInt", "unsignedInt":
		if whole.MatchString(s) {
			return json.Number(s)
		}
	case "decimal":
		if number.MatchString(s) {
			return json.Number(s)
		}
	}
	return s
}
