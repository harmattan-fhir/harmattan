package diff

import (
	"errors"
	"fmt"

	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Fresh is a report's results without the problems an earlier report already held.
type Fresh struct {
	Results   []rules.Result
	New       int // refusals not seen before
	Flags     int // flags not seen before
	Known     int
	Unchecked int // checks that did not finish. They are never known, because nobody knows what they would have found
	Notes     []string
}

// Headline counts everything, so nothing known is hidden.
func (f Fresh) Headline() string {
	s := report.Plural(f.New, "new problem") + "."
	if f.Flags > 0 {
		s += " " + report.Plural(f.Flags, "new flag") + "."
	}
	if f.Unchecked > 0 {
		s += fmt.Sprintf(" Not finished: %s.", report.Plural(f.Unchecked, "check"))
	}
	return s + fmt.Sprintf(" %d known.", f.Known)
}

// Known takes out what a saved report already held, by record, rule and answer.
// A problem that happens more often than before is new, and so is a flag that now refuses.
func Known(before []byte, now report.Report) (Fresh, error) {
	out := Fresh{Notes: []string{}}
	was, err := read(before)
	if err != nil {
		return out, err
	}
	if was.Results == nil {
		return out, errors.New("that report is about a system, not records")
	}
	if was.RulesID != now.RulesID {
		out.Notes = append(out.Notes, "The rules changed since the known problems were saved, so some may be new because of that.")
	}
	type key struct {
		record, code string
		answer       rules.Answer
	}
	left := map[key]int{}
	for _, r := range was.Results {
		for _, f := range r.Findings {
			left[key{r.Record, f.Code, rules.Answer(f.Answer)}]++
		}
	}
	for _, r := range now.Results {
		all := r.Findings
		r.Findings, r.Answer = []rules.Finding{}, rules.Accept
		for _, f := range all {
			k := key{r.Record, f.Code, f.Answer}
			if f.Answer != rules.NotChecked && left[k] > 0 {
				left[k]--
				r.Known++
				out.Known++
				continue
			}
			switch f.Answer {
			case rules.Reject:
				out.New++
			case rules.Flag:
				out.Flags++
			default:
				out.Unchecked++
			}
			r.Add(f.Rule, f.Where, f.Detail)
			r.Findings[len(r.Findings)-1] = f // keep its place in the file
		}
		out.Results = append(out.Results, r)
	}
	return out, nil
}
