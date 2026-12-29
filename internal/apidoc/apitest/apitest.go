// Package apitest holds a service to its contract. Only tests use it.
package apitest

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/harmattan-fhir/harmattan/api"
)

type m = map[string]any

// Contract is one service's OpenAPI file, and what the tests have seen it do.
type Contract struct {
	t    testing.TB
	doc  m
	seen map[string]bool
}

// Open reads a contract.
func Open(t testing.TB, name string) *Contract {
	t.Helper()
	raw, err := api.Files.ReadFile(name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	c := &Contract{t: t, seen: map[string]bool{}}
	if err := json.Unmarshal(raw, &c.doc); err != nil {
		t.Fatal(err)
	}
	return c
}

// Routes lists every call as "GET /path".
func (c *Contract) Routes() (out []string) {
	for path, item := range c.doc["paths"].(m) {
		for method := range item.(m) {
			out = append(out, strings.ToUpper(method)+" "+path)
		}
	}
	slices.Sort(out)
	return out
}

// Saw checks one real answer: its status must be listed, and its body must fit the shape exactly.
func (c *Contract) Saw(route string, w *httptest.ResponseRecorder) {
	c.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	item, _ := c.doc["paths"].(m)[path].(m)
	op, ok := item[strings.ToLower(method)].(m)
	if !ok {
		c.t.Errorf("%s is not in the contract", route)
		return
	}
	res, ok := op["responses"].(m)[fmt.Sprint(w.Code)].(m)
	if !ok {
		c.t.Errorf("%s gave %d, which the contract does not list: %.200s", route, w.Code, w.Body)
		return
	}
	c.seen[route] = true
	for name := range orEmpty(res["headers"]) {
		if w.Header().Get(name) == "" {
			c.t.Errorf("%s %d lacks the header %s", route, w.Code, name)
		}
	}
	kinds := orEmpty(res["content"])
	kind, _, _ := mime.ParseMediaType(w.Header().Get("Content-Type"))
	if len(kinds) == 0 {
		if w.Body.Len() > 0 {
			c.t.Errorf("%s %d has a body the contract does not mention", route, w.Code)
		}
		return
	}
	body, ok := kinds[kind].(m)
	if !ok {
		c.t.Errorf("%s %d came as %q", route, w.Code, kind)
		return
	}
	if strings.HasSuffix(kind, "json") {
		var v any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			c.t.Errorf("%s: %v", route, err)
		} else if err := c.fits(body["schema"], v); err != nil {
			c.t.Errorf("%s %d does not fit the contract: %v", route, w.Code, err)
		}
	}
}

// Done fails if any call in the contract was never tried.
func (c *Contract) Done() {
	c.t.Helper()
	for _, r := range c.Routes() {
		if !c.seen[r] {
			c.t.Errorf("%s was never tried", r)
		}
	}
}

func orEmpty(v any) m { x, _ := v.(m); return x }

// fits treats any field the contract leaves out as a mistake, so the two cannot drift apart.
func (c *Contract) fits(shape, v any) error {
	defs := orEmpty(c.doc["components"])["schemas"]
	raw, err := json.Marshal(m{"$defs": defs, "allOf": []any{shape}})
	if err != nil {
		return err
	}
	var whole m
	if err := json.Unmarshal([]byte(strings.ReplaceAll(string(raw), "#/components/schemas/", "#/$defs/")), &whole); err != nil {
		return err
	}
	close(whole)
	if raw, err = json.Marshal(whole); err != nil {
		return err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	r, err := s.Resolve(nil)
	if err != nil {
		return err
	}
	return r.Validate(v)
}

func close(v any) {
	switch x := v.(type) {
	case m:
		if _, open := x["additionalProperties"]; !open && x["type"] == "object" && x["properties"] != nil {
			x["additionalProperties"] = false
		}
		for _, y := range x {
			close(y)
		}
	case []any:
		for _, y := range x {
			close(y)
		}
	}
}

// Ask makes one request.
func Ask(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
