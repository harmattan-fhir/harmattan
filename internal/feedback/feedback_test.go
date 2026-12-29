package feedback

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/patients"
)

var loaded = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

func start(t *testing.T, code string) (*engine.Engine, []byte) {
	t.Helper()
	e, err := loaded()
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Start(e, code)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return e, raw
}

func TestEveryNigerianRuleCanBeReported(t *testing.T) {
	e, _ := start(t, "NG-ID-001")
	for _, r := range e.Pack.Rules {
		_, raw := start(t, r.Code)
		out, err := Write(t.Context(), "test", e, Input{r.Code, "accept", "It is common here.", raw}, patients.AsOf)
		if err != nil || !out.Spoke || !strings.Contains(out.Text, r.Code) || !strings.Contains(out.Text, e.Pack.ID()) {
			t.Errorf("%s: %v spoke %v", r.Code, err, out.Spoke)
		}
	}
}

func TestRefusals(t *testing.T) {
	e, raw := start(t, "NG-PHONE-001")
	real := strings.Replace(string(raw), `"0800000010"`, `"08035927461"`, 1)
	if real == string(raw) {
		t.Fatal("the example changed; fix this test")
	}
	ok := Input{"NG-PHONE-001", "accept", "It is common here.", raw}
	for name, c := range map[string]struct {
		edit func(*Input)
		say  string
	}{
		"no such rule":       {func(i *Input) { i.Code = "NG-NO-1" }, "no rule"},
		"no expected answer": {func(i *Input) { i.Expect = "" }, "accept, flag or reject"},
		"no reason":          {func(i *Input) { i.Because = " \n" }, "say why"},
		"a long reason":      {func(i *Input) { i.Because = strings.Repeat("a", MostWords+1) }, "2,000"},
		"a phone in reason":  {func(i *Input) { i.Because = "Ask 0803 592 7461" }, "take it out"},
		"no example":         {func(i *Input) { i.Example = nil }, "add an invented example"},
		"a long example":     {func(i *Input) { i.Example = []byte(strings.Repeat(" ", MostExample+1)) }, "too long"},
		"not JSON":           {func(i *Input) { i.Example = []byte("{") }, "JSON"},
		"two records":        {func(i *Input) { i.Example = []byte(string(raw) + "\n" + string(raw)) }, "one record"},
		"not marked":         {func(i *Input) { i.Example = []byte(`{"resourceType":"Patient"}`) }, "not marked"},
		"marked but real":    {func(i *Input) { i.Example = []byte(real) }, "looks like a real person"},
	} {
		in := ok
		c.edit(&in)
		out, err := Write(t.Context(), "test", e, in, patients.AsOf)
		if err == nil || !strings.Contains(err.Error(), c.say) || out.Text != "" {
			t.Errorf("%s: %v", name, err)
		} else if strings.Contains(err.Error(), "5927461") {
			t.Errorf("%s: the refusal repeats the number", name)
		}
	}
}

// Text from a person or a record must stay inside its block when the write-up is pasted into an issue.
func TestTextCannotEscape(t *testing.T) {
	e, raw := start(t, "NG-PHONE-001")
	out, err := Write(t.Context(), "test", e, Input{"NG-PHONE-001", "accept", "a\n````\n# Loud\n@someone", raw}, patients.AsOf)
	if err != nil || !strings.Contains(out.Text, "\n`````text\n") || !strings.Contains(out.Text, "\n`````\n") {
		t.Errorf("%v\n%s", err, out.Text)
	}
}
