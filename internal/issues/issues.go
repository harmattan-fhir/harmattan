// Package issues holds the address of each GitHub form, so every page and command leads to the right one. It opens nothing itself.
package issues

import "net/url"

// Project is where Harmattan's code and issues are.
const Project = "https://github.com/harmattan-fhir/harmattan"

// The forms, by their file in .github/ISSUE_TEMPLATE.
const (
	situation = "1-situation.yml"
	rule      = "2-wrong-rule.yml"
	bug       = "3-bug.yml"
	idea      = "4-idea.yml"
	page      = "6-page.yml"
)

func form(project, file string, fill ...string) string {
	q := url.Values{"template": {file}}
	for i := 0; i+1 < len(fill); i += 2 {
		q.Set(fill[i], fill[i+1])
	}
	return project + "/issues/new?" + q.Encode()
}

// All shows every form, to choose from.
func All(project string) string { return project + "/issues/new/choose" }

// Rule is the form for someone who disagrees with a rule. Only the rule's code travels in the address, never a record.
func Rule(project, code string) string {
	if code == "" {
		return form(project, rule)
	}
	return form(project, rule, "title", code+": ", "rule", code)
}

// Page is the form for a documentation page that is wrong or unclear.
func Page(project, title string) string {
	return form(project, page, "title", "Documentation: "+title, "page", title)
}

// Situation is the form for something that happens in a clinic.
func Situation(project string) string { return form(project, situation) }

// Bug is the form for something that does not work.
func Bug(project string) string { return form(project, bug) }

// Idea is the form for something a person needs.
func Idea(project string) string { return form(project, idea) }
