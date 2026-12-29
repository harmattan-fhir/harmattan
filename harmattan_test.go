package harmattan_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

var loaded = sync.OnceValues(func() (*harmattan.Checker, error) { return harmattan.New(harmattan.Options{}) })

func checker(t *testing.T) *harmattan.Checker {
	t.Helper()
	c, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func Example() {
	c, err := harmattan.New(harmattan.Options{})
	if err != nil {
		log.Fatal(err)
	}
	r, err := c.Check(context.Background(), harmattan.Input{
		JSON: []byte(`{"resourceType":"Patient","birthDate":"2031-02-01"}`),
		AsOf: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		log.Fatal(err) // nothing was checked, so this is not a pass
	}
	fmt.Println(r.Answer, r.Answer.Usable())
	for _, f := range r.Results[0].Findings {
		if f.Answer == harmattan.Reject {
			fmt.Println(f.Code, f.Where)
		}
	}
	// Output:
	// reject false
	// NG-DATE-001 birthDate
}

func TestSituationsAtOnce(t *testing.T) {
	c := checker(t)
	all, err := harmattan.Situations()
	if err != nil || len(all) == 0 {
		t.Fatal(len(all), err)
	}
	var wg sync.WaitGroup
	for _, s := range all {
		wg.Go(func() {
			r, err := c.Check(t.Context(), harmattan.Input{JSON: s.JSON, AsOf: s.AsOf})
			if err != nil || r.Answer != s.Expect || r.RulesID != c.RulesID() || r.Notice == "" {
				t.Errorf("%s: %s, want %s, %v", s.Code, r.Answer, s.Expect, err)
			}
		})
	}
	wg.Wait()
	raw, err := harmattan.InventPatients(20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := c.Check(t.Context(), harmattan.Input{JSON: raw, AsOf: all[0].AsOf}); err != nil || r.Answer != harmattan.Accept || len(r.Results) != 40 || r.Warning != "" {
		t.Errorf("%s, %d results, %v", r.Answer, len(r.Results), err)
	}
}

func TestNeverAFalsePass(t *testing.T) {
	c := checker(t)
	for name, text := range map[string]string{"nothing": "", "not JSON": "{", "not a record": "[]", "an empty bundle": `{"resourceType":"Bundle","type":"collection"}`, "an empty entry": `{"resourceType":"Bundle","entry":[{}]}`} {
		if r, err := c.Check(t.Context(), harmattan.Input{JSON: []byte(text)}); err == nil || r.Answer.Usable() {
			t.Errorf("%s: %q %v", name, r.Answer, err)
		}
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	if r, err := c.Check(stopped, harmattan.Input{JSON: []byte(`{"resourceType":"Patient"}`)}); err == nil || r.Answer.Usable() {
		t.Error("a stopped check gave an answer")
	}
	if _, err := new(harmattan.Checker).Check(t.Context(), harmattan.Input{}); err == nil {
		t.Error("an empty Checker gave an answer")
	}
	for a, want := range map[harmattan.Answer]bool{harmattan.Accept: true, harmattan.Flag: true, harmattan.Reject: false, harmattan.NotChecked: false, "": false} {
		if a.Usable() != want {
			t.Errorf("%q usable: %v", a, a.Usable())
		}
	}
}

func TestNeverRepeatsARecord(t *testing.T) {
	r, err := checker(t).Check(t.Context(), harmattan.Input{JSON: []byte(`{"resourceType":"Patient","ZZField":"ZZ1","name":[{"family":"ZZname","given":["ZZgiven"]}],"birthDate":"1988-05-02","telecom":[{"value":"08035927461"}],"identifier":[{"type":{"coding":[{"code":"NIN"}]},"value":"ZZnin"}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r)
	if r.Warning == "" || strings.Contains(string(raw), "ZZ") || strings.Contains(string(raw), "5927461") {
		t.Errorf("%s", raw)
	}
}

func TestPacks(t *testing.T) {
	raw, err := os.ReadFile("packs/example/outreach.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := harmattan.New(harmattan.Options{Packs: [][]byte{raw}})
	if err != nil {
		t.Fatal(err)
	}
	added := 0
	for _, r := range c.Rules() {
		if r.From != "" {
			added++
		}
	}
	if added == 0 || c.RulesID() == checker(t).RulesID() {
		t.Error("the pack changed nothing")
	}
	if _, err := harmattan.New(harmattan.Options{Packs: [][]byte{[]byte("{")}}); err == nil {
		t.Error("took a broken pack")
	}
	if _, err := harmattan.New(harmattan.Options{RulesID: "0000"}); err == nil {
		t.Error("took the wrong rules")
	}
	for _, n := range []int{-1, 0, harmattan.MostPatients + 1} {
		if _, err := harmattan.InventPatients(n, 1); err == nil {
			t.Errorf("made %d patients", n)
		}
	}
}

// A field added to a rule inside must also reach people who use the library.
func TestRuleIsWhole(t *testing.T) {
	in, out := reflect.TypeFor[rules.Rule](), reflect.TypeFor[harmattan.Rule]()
	if in.NumField() != out.NumField() {
		t.Fatalf("a rule has %d parts inside and %d outside", in.NumField(), out.NumField())
	}
	for i := range in.NumField() {
		if in.Field(i).Name != out.Field(i).Name || in.Field(i).Tag != out.Field(i).Tag {
			t.Errorf("%s differs from %s", in.Field(i).Name, out.Field(i).Name)
		}
	}
}

// Checking must never reach the network, whatever a record or a library asks for.
func TestOpensNoConnection(t *testing.T) {
	var asked []string
	call := func(_ context.Context, _, to string) (net.Conn, error) {
		asked = append(asked, to)
		return nil, errors.New("no network here")
	}
	web, names := http.DefaultTransport, net.DefaultResolver
	http.DefaultTransport, net.DefaultResolver = &http.Transport{DialContext: call}, &net.Resolver{PreferGo: true, Dial: call}
	defer func() { http.DefaultTransport, net.DefaultResolver = web, names }()
	if _, err := http.Get("http://example.org"); err == nil || len(asked) != 1 {
		t.Fatal("this test would not notice a connection")
	}
	asked = nil
	t.Setenv("HOME", t.TempDir()) // nothing kept on this machine may help either
	c, err := harmattan.New(harmattan.Options{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Check(t.Context(), harmattan.Input{JSON: []byte(`{"resourceType":"Patient","meta":{"profile":["https://example.org/StructureDefinition/unknown"]},"extension":[{"url":"https://example.org/ext","valueString":"x"}],"maritalStatus":{"coding":[{"system":"https://example.org/codes","code":"x"}]},"managingOrganization":{"reference":"https://example.org/fhir/Organization/1"},"photo":[{"contentType":"image/png","url":"https://example.org/a.png"}]}`)})
	if err != nil || len(asked) != 0 {
		t.Errorf("%v, it tried to reach %v", err, asked)
	}
	if r.Answer.Usable() {
		t.Error("a profile it could not find was a pass")
	}
}
