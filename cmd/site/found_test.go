package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestFound(t *testing.T) {
	server, err := os.ReadFile("../../server.json")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	if err := found(files, "https://example.org/copy", server); err != nil || len(files) != 0 {
		t.Fatalf("a copy of the site carries our proofs: %d files, %v", len(files), err)
	}
	if err := found(files, official, server); err != nil {
		t.Fatal(err)
	}
	if got := string(files[googleProof]); got != "google-site-verification: "+googleProof {
		t.Errorf("Google's proof reads %q", got)
	}
	if got := string(files[indexNowKey+".txt"]); got != indexNowKey {
		t.Errorf("the IndexNow key reads %q", got)
	}
	var catalog struct {
		SpecVersion string
		Entries     []struct {
			Identifier, Type, Version string
			Data                      struct {
				Name, Version string
				Packages      []any
			}
		}
	}
	if err := json.Unmarshal(files["ai-catalog.json"], &catalog); err != nil {
		t.Fatal(err)
	}
	if catalog.SpecVersion == "" || len(catalog.Entries) != 1 {
		t.Fatalf("the catalogue is incomplete: %+v", catalog)
	}
	e := catalog.Entries[0]
	if e.Identifier == "" || e.Type == "" || e.Version == "" || e.Version != e.Data.Version || e.Data.Name != "io.github.harmattan-fhir/harmattan" || len(e.Data.Packages) == 0 {
		t.Errorf("the entry does not match server.json: %+v", e)
	}
	if err := found(files, official, []byte("{")); err == nil {
		t.Error("a broken server.json should stop the build")
	}
	// The workflow tells search engines about new pages with the same key.
	flow, err := os.ReadFile("../../.github/workflows/published.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(flow), indexNowKey) {
		t.Error("published.yml uses another IndexNow key")
	}
}
