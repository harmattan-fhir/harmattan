// Package plans reads ROADMAP.md, the one place that says what comes next. GitHub and the website show the same file.
// It refuses a plan with no evidence, so the page can't promise what nobody can check.
package plans

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Roadmap is the whole page. Rest is what follows the plans, as it was written.
type Roadmap struct {
	Lead, Checked string
	Lanes         []Lane
	Rest          string
}

// Lane is one group of plans.
type Lane struct {
	Title, About string
	Cards        []Card
}

// Card is one plan. Starts says what must happen first, and only the Waiting lane needs it.
type Card struct{ Title, Text, Why, Starts, Help string }

const (
	waiting = "Waiting"
	change  = "How this page changes"
)

var (
	link    = regexp.MustCompile(`\]\(https://[^)\s]+\)`)
	local   = regexp.MustCompile(`\]\((?:[^h]|h[^t])`)
	checked = regexp.MustCompile(`^Checked on (\d{1,2} [A-Z][a-z]+ \d{4})\.$`)
)

// Parse reads the page and says what is wrong with it, if anything.
func Parse(text string) (Roadmap, error) {
	var r Roadmap
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if local.MatchString(text) {
		return r, fmt.Errorf("the roadmap has a link that starts without https. It would break on the website or on GitHub")
	}
	plans, rest, ok := strings.Cut(text, "\n## "+change+"\n")
	if !ok {
		return r, fmt.Errorf("the roadmap has no %q part", change)
	}
	r.Rest = "## " + change + "\n" + strings.TrimSpace(rest) + "\n"
	seen := map[string]bool{}
	for l := range strings.SplitSeq(plans, "\n") {
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "# ") {
			continue
		}
		if name, ok := strings.CutPrefix(l, "## "); ok {
			r.Lanes = append(r.Lanes, Lane{Title: name})
			continue
		}
		if len(r.Lanes) == 0 {
			if m := checked.FindStringSubmatch(l); m != nil {
				if _, err := time.Parse("2 January 2006", m[1]); err != nil {
					return r, fmt.Errorf("the roadmap was checked on a date that doesn't exist: %s", m[1])
				}
				r.Checked = m[1]
			} else if r.Lead == "" {
				r.Lead = l
			} else {
				return r, fmt.Errorf("the roadmap starts with more than one line and its date: %q", l)
			}
			continue
		}
		lane := &r.Lanes[len(r.Lanes)-1]
		if name, ok := strings.CutPrefix(l, "### "); ok {
			if seen[name] {
				return r, fmt.Errorf("%s is on the roadmap twice", name)
			}
			seen[name] = true
			lane.Cards = append(lane.Cards, Card{Title: name})
			continue
		}
		if len(lane.Cards) == 0 {
			if lane.About != "" {
				return r, fmt.Errorf("%s has a line that belongs to no plan: %q", lane.Title, l)
			}
			lane.About = l
			continue
		}
		card := &lane.Cards[len(lane.Cards)-1]
		part := &card.Text
		for mark, to := range map[string]*string{"- **Why:** ": &card.Why, "- **Starts when:** ": &card.Starts, "- **How to help:** ": &card.Help} {
			if words, ok := strings.CutPrefix(l, mark); ok {
				part, l = to, words
				break
			}
		}
		if *part != "" || strings.HasPrefix(l, "- ") {
			return r, fmt.Errorf("%s has a line we don't know: %q", card.Title, l)
		}
		*part = l
	}
	if r.Lead == "" || r.Checked == "" || len(r.Lanes) == 0 {
		return r, fmt.Errorf("the roadmap needs a first line, the date it was checked and at least one group of plans")
	}
	for _, lane := range r.Lanes {
		if lane.About == "" || len(lane.Cards) == 0 {
			return r, fmt.Errorf("%s needs a line about it and at least one plan", lane.Title)
		}
		for _, c := range lane.Cards {
			switch {
			case c.Text == "":
				return r, fmt.Errorf("%s doesn't say what it is", c.Title)
			case !link.MatchString(c.Why):
				return r, fmt.Errorf("%s has no reason with a link to its evidence", c.Title)
			case lane.Title == waiting && c.Starts == "":
				return r, fmt.Errorf("%s doesn't say what it waits for", c.Title)
			}
		}
	}
	return r, nil
}
