package insights

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const good = "# A title\nWhat it is about.\nBy Ada Okafor on 3 February 2027\n\n## A part\nWords with [a link](https://example.org).\n"

func TestRead(t *testing.T) {
	all, err := Read(fstest.MapFS{
		"older.md":  {Data: []byte(strings.Replace(good, "3 February", "2 February", 1))},
		"newer.md":  {Data: []byte(good)},
		"notes.txt": {Data: []byte("not an article")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Slug != "newer" || all[1].Slug != "older" {
		t.Fatalf("newest should come first: %+v", all)
	}
	a := all[0]
	if a.Title != "A title" || a.About != "What it is about." || a.Names() != "Ada Okafor" || a.When() != "3 February 2027" || !strings.HasPrefix(a.Text, "## A part") {
		t.Errorf("read wrongly: %+v", a)
	}
	if _, err := Read(fstest.MapFS{"bad.md": {Data: []byte("words")}}); err == nil || !strings.Contains(err.Error(), "insights/bad.md") {
		t.Errorf("the error should name the file: %v", err)
	}
}

func TestAuthors(t *testing.T) {
	three := strings.Replace(good, "Ada Okafor", "Ada Okafor (@Ada-Okafor), Musa Bello (@musa) and Zainab", 1)
	all, err := Read(fstest.MapFS{"a.md": {Data: []byte(three)}, "people/ada-okafor.png": {Data: []byte("x")}})
	if err != nil {
		t.Fatal(err)
	}
	a := all[0]
	want := []Author{{"Ada Okafor", "Ada-Okafor", "ada-okafor.png"}, {"Musa Bello", "musa", ""}, {"Zainab", "", ""}}
	if !slices.Equal(a.By, want) || a.Names() != "Ada Okafor, Musa Bello and Zainab" {
		t.Errorf("%+v, %s", a.By, a.Names())
	}
	if a.By[1].Initials() != "MB" || a.By[2].Initials() != "Z" {
		t.Error("initials are wrong")
	}
	if _, err := Read(fstest.MapFS{"a.md": {Data: []byte(three)}, "people/musa.jpg": {Data: make([]byte, 61<<10)}}); err == nil || !strings.Contains(err.Error(), "60 KB") {
		t.Errorf("a heavy picture was let through: %v", err)
	}
}

func TestCodeMayHoldAnything(t *testing.T) {
	if _, err := Parse("a", good+"\n```bash\n# Explain this command\necho '[a](b.md)'\n```\n"); err != nil {
		t.Error(err)
	}
}

func TestParseSaysWhatIsWrong(t *testing.T) {
	for name, c := range map[string][3]string{
		"no title":           {"a", strings.TrimPrefix(good, "# "), "title"},
		"no line about it":   {"a", strings.Replace(good, "What it is about.", "", 1), "about"},
		"no author":          {"a", strings.Replace(good, "By Ada Okafor on", "On", 1), "third line"},
		"a broken name":      {"a", strings.Replace(good, "Ada Okafor", "Ada (@a b)", 1), "not a name"},
		"no such day":        {"a", strings.Replace(good, "3 February", "31 February", 1), "not a date"},
		"no text":            {"a", good[:strings.Index(good, "\n\n")+2], "no text"},
		"a second title":     {"a", good + "\n# Again\n", "second title"},
		"a title after code": {"a", good + "\n```\nx\n```\n# Again\n", "second title"},
		"a short link":       {"a", good + "\n[here](../docs/start.md)\n", "https"},
		"a file name to fix": {"My Article", good, "small letters"},
	} {
		if _, err := Parse(c[0], c[1]); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
