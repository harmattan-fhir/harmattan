package plans

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ikechukwuifeanyi/harmattan/packs"
)

const good = `# Roadmap

What we do next.

Checked on 2 January 2027.

## Next
Work we can start today.

### Lab results
More checks for lab results.
- **Why:** The guide asks for it ([guide, page 3](https://example.org/g)).
- **How to help:** Tell us what your lab sends.

## Waiting
Work that needs something from outside first.

### Claims
Checks for claims.
- **Why:** The plan names claims ([plan](https://example.org/p)).
- **Starts when:** The claim format is public.

## How this page changes
Open an issue.
`

func TestParse(t *testing.T) {
	p, err := Parse(good)
	if err != nil {
		t.Fatal(err)
	}
	if p.Lead != "What we do next." || p.Checked != "2 January 2027" || len(p.Lanes) != 2 || !strings.HasPrefix(p.Rest, "## How this page changes\n") {
		t.Fatalf("got %+v", p)
	}
	c := p.Lanes[1].Cards[0]
	if p.Lanes[1].About != "Work that needs something from outside first." || c.Title != "Claims" || c.Text != "Checks for claims." || c.Starts != "The claim format is public." || !strings.Contains(c.Why, "https://example.org/p") || c.Help != "" {
		t.Fatalf("got %+v", c)
	}
}

// The page may only promise what someone can check.
func TestRefused(t *testing.T) {
	for name, change := range map[string][2]string{
		"no evidence":         {" ([plan](https://example.org/p))", ""},
		"no reason":           {"- **Why:** The plan names claims ([plan](https://example.org/p)).\n", ""},
		"no trigger":          {"- **Starts when:** The claim format is public.\n", ""},
		"a local link":        {"https://example.org/p", "docs/plan.md"},
		"an unknown line":     {"- **Starts when:**", "- **When:**"},
		"no date":             {"Checked on 2 January 2027.\n\n", ""},
		"a date never was":    {"2 January", "31 February"},
		"nothing about it":    {"Checks for claims.\n", ""},
		"the same name twice": {"### Claims", "### Lab results"},
		"no way to change it": {"## How this page changes", "## Something else"},
	} {
		text := strings.Replace(good, change[0], change[1], 1)
		if text == good {
			t.Fatalf("%s changes nothing", name)
		}
		if _, err := Parse(text); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// The real roadmap follows the same rules, and its count of rules is the real one.
func TestOurs(t *testing.T) {
	b, err := os.ReadFile("../../ROADMAP.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(string(b)); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, pack := range [][]byte{packs.NGRules, packs.Immunisation, packs.Medicines, packs.Insurance, packs.Codes} {
		n += strings.Count(string(pack), `"code": "NG-`)
	}
	if want := fmt.Sprintf("%d Nigerian rules", n); !strings.Contains(string(b), want) {
		t.Errorf("the roadmap doesn't say %q", want)
	}
}
