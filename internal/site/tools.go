package site

import (
	"embed"
	"fmt"
)

// logos are other projects' own marks. NOTICE says where each came from.
//
//go:embed tools
var logos embed.FS

type tool struct{ Name, Logo string }

// kind is one job, and the tools Harmattan does it with. Name a tool here only when a guide says how to use it.
type kind struct {
	Title, Text, Href string
	Tools             []tool
}

var kinds = []kind{
	{"Check every change", "Find mistakes each time your team changes the software.", "docs/put-to-work#1-on-every-code-change",
		[]tool{{"GitHub", "github.svg"}, {"GitLab", "gitlab.svg"}, {"Jenkins", "jenkins.svg"}, {"Azure DevOps", "azure-devops.svg"}}},
	{"Test health systems", "Use it with any system that accepts FHIR R4, or beside your exchange.", "docs/put-to-work",
		[]tool{{"HAPI FHIR", "hapi-fhir.webp"}, {"OpenMRS", "openmrs.svg"}, {"OpenHIM", "openhim.webp"}}},
	{"Work with AI assistants", "Your assistant asks Harmattan, and fixed rules give the answer.", "docs/agents",
		[]tool{{"Claude Code", "claude.svg"}, {"Cursor", "cursor.svg"}, {"GitHub Copilot", "copilot.svg"}}},
	{"Run it anywhere", "Put it on your own computer, a server or the cloud.", "docs/install",
		[]tool{{"Windows", "windows.svg"}, {"macOS", "macos.svg"}, {"Linux", "linux.webp"}, {"Docker", "docker.svg"}, {"Kubernetes", "kubernetes.svg"}, {"Google Cloud", "google-cloud.svg"}, {"Render", "render.svg"}}},
}

// putLogos adds each logo to the site.
func putLogos(out Files) error {
	licence, err := logos.ReadFile("tools/DEVICON-LICENSE.txt") // it must travel with the logos it covers
	if err != nil {
		return err
	}
	out["img/tools/DEVICON-LICENSE.txt"] = licence
	for _, k := range kinds {
		for _, t := range k.Tools {
			b, err := logos.ReadFile("tools/" + t.Logo)
			if err != nil {
				return fmt.Errorf("the logo for %s is missing: %w", t.Name, err)
			}
			out["img/tools/"+t.Logo] = b
		}
	}
	return nil
}
