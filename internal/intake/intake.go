// Package intake turns untrusted files into records, within firm limits.
package intake

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/files"
	"github.com/harmattan-fhir/harmattan/internal/privacy"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Limits that keep a hostile or broken file from using up the computer.
const (
	MaxFile    = 20 << 20
	MaxTotal   = 200 << 20
	MaxRecords = 200_000
	SharedFile = 5 << 20 // the most in one request to a server that others share; reading it takes about 30 times the room
	SharedMost = 5_000   // records in that request
	maxDepth   = 64
	maxParts   = 2_000_000 // a full 20 MB of real records holds well under this
)

// Batch is everything read, and whether all of it is marked as invented.
type Batch struct {
	Records  []rules.Record
	Docs     []Doc
	Places   []Place // where each record sits
	Invented bool
	Most     int      // the most records to take; 0 means MaxRecords
	Notes    []string // what a person should know about how a file was read
	Left     []string // files in a folder that hold no health records
}

// Place is a record's document and its path inside it.
type Place struct {
	Doc int
	At  string
}

// Doc is one JSON document exactly as it arrived, and the records found in it.
type Doc struct {
	Name    string
	Path    string // the file as it was opened, or "" when it was not a file
	Raw     []byte
	Before  []byte // what came earlier in the same file
	Bundle  bool
	First   int   // the record, when it is not a bundle
	Entries []int // the record for each entry of a bundle

	lines func(see func(path string, line int)) // for one made from another kind of file: where its parts came from
}

// Paths reads files and folders. Links and special files are never followed.
func Paths(paths []string) (Batch, error) {
	b := Batch{Invented: true}
	var total int64
	for _, root := range paths {
		info, err := os.Lstat(root)
		if err != nil {
			return b, fmt.Errorf("cannot open %s", Clean(root))
		}
		err = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("cannot open %s", Clean(path))
			}
			ext := strings.ToLower(filepath.Ext(path))
			if e.IsDir() || (info.IsDir() && !slices.Contains(Kinds, ext)) {
				return nil
			}
			if !e.Type().IsRegular() {
				return fmt.Errorf("%s is a link or special file; give the real file instead", Clean(path))
			}
			f, err := os.Open(path)
			if err != nil {
				return fmt.Errorf("cannot open %s", Clean(path))
			}
			defer f.Close()
			raw, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
			if err != nil {
				return fmt.Errorf("cannot read %s", Clean(path))
			}
			if total += int64(len(raw)); total > MaxTotal {
				return errors.New("these files are over 200 MB together; check them in smaller groups")
			}
			name, relErr := filepath.Rel(filepath.Dir(root), path)
			if relErr != nil {
				name = filepath.Base(path)
			}
			had := len(b.Docs)
			if err := b.File(name, raw); errors.Is(err, files.ErrOther) && info.IsDir() {
				b.Left = append(b.Left, Clean(name))
			} else if err != nil {
				return err
			}
			for i := range b.Docs[had:] {
				b.Docs[had+i].Path = path
			}
			return nil
		})
		if err != nil {
			return b, err
		}
	}
	return b, nil
}

// Kinds are the files looked for in a folder.
var Kinds = []string{".json", ".ndjson", ".xml", ".csv", ".tsv", ".xlsx"}

// File is Add for a file of any kind Harmattan reads: FHIR in JSON or XML, or a register in CSV or Excel.
func (b *Batch) File(name string, raw []byte) error {
	if len(raw) > MaxFile {
		return b.Add(name, raw) // which refuses it
	}
	f, err := files.Read(name, raw)
	if err != nil {
		return fmt.Errorf("%s is %w", Clean(name), err)
	}
	if f.JSON {
		return b.Add(name, raw)
	}
	if f.Note != "" {
		b.Notes = append(b.Notes, Clean(name)+": "+f.Note)
	}
	for _, d := range f.Docs {
		label, had := name, len(b.Docs)
		if d.Label != "" {
			label += ", " + d.Label
		}
		if err := b.Add(label, d.Raw); err != nil {
			return err
		}
		for i := range b.Docs[had:] {
			b.Docs[had+i].lines = d.Lines
		}
	}
	return nil
}

// Add reads one JSON document, a bundle, or many records one after another.
// Errors say where the problem is and never repeat what the file holds.
func (b *Batch) Add(name string, raw []byte) error {
	name = Clean(name)
	if len(raw) > MaxFile {
		return fmt.Errorf("%s is over 20 MB; split it into smaller files", name)
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	if err := Shape(raw); err != nil {
		return fmt.Errorf("%s is %w", name, err)
	}
	most := b.most()
	full := fmt.Errorf("over %s records; check them in smaller groups", thousands(most))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var found []map[string]any
	var raws, before [][]byte
	for {
		from := dec.InputOffset()
		var v any
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			line := 1 + bytes.Count(raw[:min(int(dec.InputOffset()), len(raw))], []byte("\n"))
			return fmt.Errorf("%s is not valid JSON, near line %d", name, line)
		}
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("%s holds something that is not a health record", name)
		}
		one := raw[from:dec.InputOffset()]
		if len(b.Records)+len(found) >= most {
			return full
		}
		from += int64(len(one) - len(bytes.TrimLeft(one, " \t\r\n")))
		found, raws, before = append(found, m), append(raws, raw[from:dec.InputOffset()]), append(before, raw[:from])
	}
	if len(found) == 0 {
		return fmt.Errorf("%s is empty", name)
	}
	for i, m := range found {
		label := name
		if len(found) > 1 {
			label = fmt.Sprintf("%s, record %d", name, i+1)
		}
		if m["resourceType"] != "Bundle" {
			b.Docs = append(b.Docs, Doc{Name: label, Raw: raws[i], Before: before[i], First: b.push(label, "", "", m)})
			continue
		}
		entries, _ := m["entry"].([]any)
		if len(entries) == 0 {
			return fmt.Errorf("%s is a bundle with nothing in it", label)
		}
		doc := Doc{Name: label, Raw: raws[i], Before: before[i], Bundle: true}
		for j, x := range entries {
			e, _ := x.(map[string]any)
			res, ok := e["resource"].(map[string]any)
			if !ok {
				return fmt.Errorf("%s has an entry with no record, number %d", label, j+1)
			}
			url, _ := e["fullUrl"].(string)
			if len(b.Records) >= most {
				return full
			}
			doc.Entries = append(doc.Entries, b.push(fmt.Sprintf("%s, entry %d", label, j+1), url, fmt.Sprintf("entry[%d].resource", j), res))
		}
		b.Docs = append(b.Docs, doc)
	}
	if len(b.Records) > most {
		return full
	}
	return nil
}

func (b *Batch) most() int {
	if b.Most > 0 {
		return b.Most
	}
	return MaxRecords
}

// push adds a record, and any patient or dose held inside it, and says where the record went.
func (b *Batch) push(name, url, place string, m map[string]any) int {
	at := len(b.Records)
	b.Places = append(b.Places, Place{len(b.Docs), place})
	b.Records = append(b.Records, rules.Record{Name: name, URL: url, Data: m, Doc: len(b.Docs)})
	b.Invented = b.Invented && privacy.Marked(m)
	inside, _ := m["contained"].([]any)
	for i, x := range inside {
		if len(b.Records) > b.most() {
			break // Add refuses it all
		}
		if c, _ := x.(map[string]any); c["resourceType"] == "Patient" || c["resourceType"] == "Immunization" {
			b.Records = append(b.Records, rules.Record{Name: fmt.Sprintf("%s, inside %d", name, i+1), Parent: name, Data: c, Doc: len(b.Docs)})
			b.Places = append(b.Places, Place{len(b.Docs), strings.TrimPrefix(fmt.Sprintf("%s.contained[%d]", place, i), ".")})
		}
	}
	return at
}

func thousands(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%d,%03d", n/1000, n%1000)
}

// Shape counts brackets and commas outside text, before anything is parsed: a few bytes of JSON can
// take up fifty times as much memory once they are read.
func Shape(raw []byte) error {
	depth, parts, quoted, skip := 0, 0, false, false
	for _, c := range raw {
		switch {
		case skip:
			skip = false
		case quoted && c == '\\':
			skip = true
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{' || c == '[':
			parts++
			if depth++; depth > maxDepth {
				return errors.New("nested too deeply to be a health record")
			}
		case c == ',':
			parts++
		case c == '}' || c == ']':
			depth--
		}
		if parts > maxParts {
			return errors.New("made of too many small parts to be a health record")
		}
	}
	return nil
}

// Clean removes characters that could change what a terminal shows.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return '?'
		}
		return r
	}, s)
}
