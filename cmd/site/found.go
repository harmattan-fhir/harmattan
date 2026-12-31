package main

import "encoding/json"

// official is where Harmattan's own site is. A copy published somewhere else must not carry the proofs below.
const official = "https://harmattan-fhir.github.io/harmattan"

// These are public by design: a search engine reads each one from the site to see that we run it. Removing one ends the proof.
const (
	googleProof = "googlef6a232d3ea55afba.html"      // Google Search Console
	indexNowKey = "d0af8bba505e8f45c2dbaa6f1a7cbe39" // IndexNow: Bing and others
)

// catalog is the list of our MCP servers. Every page links to it.
const catalog = "ai-catalog.json"

// found adds what search engines and MCP directories read. server is the project's server.json.
func found(files map[string][]byte, base string, server []byte) error {
	if base != official {
		return nil
	}
	files[googleProof] = []byte("google-site-verification: " + googleProof)
	files[indexNowKey+".txt"] = []byte(indexNowKey)
	var about struct{ Title, Description, Version string }
	if err := json.Unmarshal(server, &about); err != nil {
		return err
	}
	b, err := json.MarshalIndent(map[string]any{ // https://github.com/Agent-Card/ai-catalog
		"specVersion": "0.9",
		"host":        map[string]string{"displayName": about.Title, "identifier": base + "/", "documentationUrl": base + "/docs/"},
		"entries": []any{map[string]any{
			// The better-known type, mcp-server-card, describes only servers that are reached over the internet.
			// Harmattan runs on the reader's computer, so this is the type PulseMCP uses for a server.json.
			"identifier":  "urn:air:harmattan-fhir.github.io:harmattan:mcp",
			"type":        "application/mcp-server+json",
			"displayName": about.Title,
			"description": about.Description,
			"version":     about.Version,
			"data":        json.RawMessage(server),
		}},
	}, "", "  ")
	files[catalog] = b
	return err
}
