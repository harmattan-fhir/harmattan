package main

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan"
	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/live"
	"github.com/harmattan-fhir/harmattan/internal/web"
)

// planted holds the mark in every place a sender can write, including the names of fields, slices and kinds.
var planted = []string{
	`{"resourceType":"Patient","id":"ZqMark","meta":{"profile":["https://x/ZqMark"],"source":"urn:ZqMark","tag":[{"system":"http://x/ZqMark","code":"ZqMark"}]},"text":{"status":"ZqMark","div":"<div>ZqMark</div>"},"language":"ZqMark","extension":[{"url":"http://x/ZqMark","valueString":"ZqMark"}],"ZqMark":"ZqMark","_ZqMark":{"ZqMark":1},"gender":"ZqMark","birthDate":"ZqMark","identifier":[{"system":"urn:ZqMark","value":"ZqMark","type":{"text":"ZqMark","coding":[{"system":"urn:ZqMark","code":"ZqMark"}]}}],"name":[{"use":"ZqMark","family":"ZqMark","given":["ZqMark",null],"family:ZqMark":1}],"telecom":[{"system":"ZqMark","value":"ZqMark"}],"address":[{"state":"ZqMark","district":"ZqMark"}],"contact":[{"ZqMark":{"ZqMark":[{"ZqMark":1}]}}],"photo":[{"contentType":"ZqMark","data":"ZqMark!","hash":"ZqMark"}],"managingOrganization":{"reference":"ZqMark/ZqMark"},"valueZqMark":1}`,
	`{"resourceType":"ZqMark","id":"1"}`,
	`{"resourceType":"Immunization","status":"ZqMark","vaccineCode":{"text":"ZqMark"},"patient":{"reference":"Patient/ZqMark"},"occurrenceDateTime":"ZqMark","lotNumber":"ZqMark","contained":[{"resourceType":"ZqMark","ZqMark":1},{"resourceType":"Patient","ZqMark":{"id":"x"}}]}`,
	`{"resourceType":"Bundle","type":"ZqMark","ZqMark":1,"link":[{"relation":"ZqMark"},{"relation":"ZqMark"}],"entry":[{"fullUrl":"ZqMark","ZqMark":1,"resource":{"resourceType":"Patient","ZqMark":1}},{"resource":{"resourceType":"ZqMark"}}]}`,
	`{"resourceType":"Claim","status":"ZqMark","total":{"value":1,"currency":"ZqMark"},"item":[{"ZqMark":1}]}`,
	`{"resourceType":"MedicationRequest","status":"ZqMark","medicationCodeableConcept":{"text":"ZqMark"},"subject":{"reference":"ZqMark"}}`,
	`{"resourceType":"Patient","ZqMark":1,"ZqMark":2}`,
	`{"resourceType":"Patient","birthDate":"ZqMark`, `{"ZqMark":ZqMark}`, `["ZqMark"]`, `<ZqMark/>`,
}

// Records may be real by mistake. Whatever they hold, no output may carry it away, not even a name the sender made up.
func TestNoOutputRepeatsARecord(t *testing.T) {
	e, err := engine.Load()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := harmattan.New(harmattan.Options{})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	clean := func(i int, where, s string) {
		t.Helper()
		if at := strings.Index(strings.ToLower(s), "zqmark"); at >= 0 {
			t.Errorf("record %d: %s repeats it: %q", i, where, s[max(0, at-90):min(len(s), at+30)])
		}
	}
	var log strings.Builder
	key := strings.Repeat("k", 40)
	check, err := live.Handler(live.Config{Version: "test", Engine: e, Clock: time.Now, Key: key, AtOnce: 1, Log: slog.New(slog.NewJSONHandler(&log, nil))})
	if err != nil {
		t.Fatal(err)
	}
	page := web.Handler(web.Config{Version: "test", Engine: e, Clock: time.Now})
	for i, raw := range planted {
		file := filepath.Join(dir, "r.json")
		if err := os.WriteFile(file, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		html, sarif, junit := filepath.Join(dir, "r.html"), filepath.Join(dir, "r.sarif"), filepath.Join(dir, "r.xml")
		_, out, errs := call("check", file, "--html", html, "--sarif", sarif, "--junit", junit)
		clean(i, "the text report", out+errs)
		for _, f := range []string{html, sarif, junit} {
			b, _ := os.ReadFile(f) // not written when the file could not be read at all
			clean(i, filepath.Ext(f), string(b))
			_ = os.Remove(f)
		}
		for _, kind := range []string{"--json", "--github"} {
			_, out, errs = call("check", file, kind)
			clean(i, kind, out+errs)
		}
		r := httptest.NewRequest("POST", "http://localhost/api/check", strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		page.ServeHTTP(w, r)
		clean(i, "the page", w.Body.String())
		r = httptest.NewRequest("POST", "http://localhost/check", strings.NewReader(raw))
		r.Header.Set("Content-Type", "application/fhir+json")
		r.Header.Set("Authorization", "Bearer "+key)
		w = httptest.NewRecorder()
		check.ServeHTTP(w, r)
		clean(i, "the live check", w.Body.String())
		if got, err := lib.Check(t.Context(), harmattan.Input{JSON: []byte(raw)}); err != nil {
			clean(i, "the library's error", err.Error())
		} else {
			b, _ := json.Marshal(got)
			clean(i, "the library", string(b))
		}
	}
	clean(-1, "the live log", log.String())
}

// Hiding a made-up name must not hide the fault: the reader gets its line instead.
func TestAnInventedNameIsFoundByItsLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(file, []byte("{\n \"resourceType\": \"Patient\",\n \"brithDate\": \"1990-01-01\"\n}"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := call("check", file)
	if code != problems || !regexp.MustCompile(`line 3\b`).MatchString(out) || strings.Contains(out, "brith") {
		t.Errorf("%d %s", code, out)
	}
}
