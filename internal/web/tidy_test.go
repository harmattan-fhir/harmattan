package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"testing"
)

// Tidy up must never turn a broken record into a sound one: 12 34 is not 1234.
func TestTidyChangesOnlyTheLayout(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("this needs Node")
	}
	raw, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	tidy := regexp.MustCompile(`(?s)\nfunction tidy\(.*?\n}\n`).Find(raw)
	if tidy == nil {
		t.Fatal("tidy has moved")
	}
	try := func(in string) (string, bool) {
		t.Helper()
		out, err := exec.Command(node, "-e", string(tidy)+`
try { process.stdout.write(JSON.stringify(tidy(process.argv[1]))); } catch { process.stdout.write("null"); }`, in).Output()
		var s *string
		if err != nil || json.Unmarshal(out, &s) != nil {
			t.Fatal(err, string(out))
		}
		if s == nil {
			return "", false
		}
		return *s, true
	}
	for _, in := range []string{`{"nin": 12 34}`, `{"value": 11 .2}`, `{"a": 1"}`, `{"a":tr ue}`, `{"a": "b" "c"}`, `["a" 1]`, "{\"a\":1,\u00a0\"b\":2}"} {
		if out, ok := try(in); ok {
			t.Errorf("%s became %s", in, out)
		}
	}
	for in, want := range map[string]string{
		`{"a":1.0,"a":[1,{}],"b":"x \" { y"}`: "{\n  \"a\": 1.0,\n  \"a\": [\n    1,\n    {}\n  ],\n  \"b\": \"x \\\" { y\"\n}",
		"{\"a\":1}\n{\"a\":2}":                "{\n  \"a\": 1\n}\n{\n  \"a\": 2\n}",
	} {
		if out, ok := try(in); !ok || out != want {
			t.Errorf("%s became %q", in, out)
		}
	}
}
