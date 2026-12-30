// Package files turns the other files health records are kept in into FHIR JSON: FHIR XML, and registers
// kept as CSV or Excel. It changes how a record is written, never what it says: a value it does not
// understand is passed on as it is, so that the check finds it. Errors never repeat what a file holds.
package files

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// Doc is one JSON document made from part of a file.
type Doc struct {
	Label string // which part, such as "row 5", or "" for the whole file
	Raw   []byte
	Lines func(see func(path string, line int)) // tells where in the file each part came from
}

// File is what was read. JSON has no Docs: it needs no change.
type File struct {
	JSON bool
	Docs []Doc
	Note string // what a person should know about how it was read, or ""
}

// ErrOther is a file that is fine but holds no health records, as far as anyone can tell.
var ErrOther = errors.New("not a health record")

// other is an ErrOther that says more.
type other string

func (o other) Error() string        { return string(o) }
func (o other) Is(target error) bool { return target == ErrOther }

const (
	maxParts   = 2_000_000 // cells, or parts of an XML file
	maxPeople  = 200_000
	maxCell    = 32_767   // characters, as in Excel
	maxText    = 50 << 20 // in all cells: an Excel file can use one long text many times
	maxHeading = 100
)

var errParts = errors.New("made of too many small parts to be a health record")

// Read works out what a file is from what it holds; its name only helps. Errors finish "The file is".
func Read(name string, raw []byte) (File, error) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	text := bytes.TrimLeft(raw, " \t\r\n")
	has := func(starts ...string) bool {
		for _, s := range starts {
			if bytes.HasPrefix(text, []byte(s)) {
				return true
			}
		}
		return false
	}
	switch {
	case len(text) == 0, has("{", "["):
		return File{JSON: true}, nil
	case has("<"):
		return fromXML(raw)
	case has("PK\x03\x04"):
		return fromExcel(raw)
	case has("\xd0\xcf\x11\xe0"):
		return File{}, errors.New("an older or locked Excel file; save it as .xlsx without a password, or as CSV")
	case has("%PDF"):
		return File{}, errors.New("a PDF, which holds a picture of a record and not the record; export FHIR, CSV or Excel from the software that made it")
	case has("\x89PNG", "\xff\xd8\xff", "GIF8"):
		return File{}, errors.New("a picture; type the records into a register and save it as CSV or Excel")
	case has("\x1f\x8b"):
		return File{}, errors.New("compressed; unpack it first")
	case has("MSH|", "FHS|", "BHS|"):
		return File{}, errors.New("an HL7 version 2 message, not FHIR; turn it into FHIR with your integration engine, then check what comes out")
	case has("@prefix", "@base", "PREFIX "):
		return File{}, errors.New("FHIR in Turtle; save it as FHIR JSON or XML")
	case has("\xff\xfe", "\xfe\xff"), !utf8.Valid(raw):
		return File{}, errors.New("not saved as UTF-8, so names could be read wrongly; in Excel, choose \"CSV UTF-8\"")
	}
	top := bytes.SplitN(text, []byte("\n"), 11) // a register may have a title above its headings
	top = top[:min(len(top), 10)]
	name = strings.ToLower(name)
	if strings.HasSuffix(name, ".csv") || strings.HasSuffix(name, ".tsv") || bytes.ContainsAny(bytes.Join(top, nil), ",;\t") {
		return fromCSV(raw)
	}
	return File{JSON: true}, nil // the JSON reader says what is wrong with it
}

func pretty(v any) []byte {
	var b, out bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err) // only text, numbers and lists are ever put in
	}
	if err := json.Indent(&out, bytes.TrimSpace(b.Bytes()), "", "  "); err != nil {
		panic(err)
	}
	return out.Bytes()
}
