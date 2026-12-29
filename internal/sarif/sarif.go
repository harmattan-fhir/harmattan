// Package sarif writes a report in SARIF 2.1.0, the common format that code-checking tools read.
// It names files, lines and parts of a record. It never quotes the record.
package sarif

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"

	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/problems"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Most is how many problems go in one file. GitHub refuses a file with more.
const Most = 25_000

type m = map[string]any

// Log is a finished report. Outside is set when a file is not under the current folder.
type Log struct {
	Outside bool
	Left    int // problems that did not fit
	body    m
}

// Write sends the report out as JSON.
func (l Log) Write(w io.Writer) error {
	e := json.NewEncoder(w)
	e.SetIndent("", " ")
	return e.Encode(l.body)
}

// New builds the report. exit is the program's exit code, where 2 means it could not check fully.
func New(r report.Report, pack *rules.Pack, fhir rules.Set, b intake.Batch, exit int) Log {
	var log Log
	found := problems.Find(r, b, Most)
	log.Left, log.Outside = found.Left, found.Outside
	list, index := describe(pack.Rules, fhir.Rules)
	results := make([]m, len(found.All))
	for i, p := range found.All {
		s, file := p.Spot, p.Address()
		place := m{"physicalLocation": m{
			"artifactLocation": m{"uri": file},
			"region":           m{"startLine": s.Line, "startColumn": s.Column, "endLine": s.EndLine, "endColumn": s.EndColumn},
		}}
		if p.Path != "" {
			place["logicalLocations"] = []m{{"fullyQualifiedName": p.Path}}
		}
		sum := sha256.Sum256([]byte(file + "\x00" + b.Docs[p.Doc].Name + "\x00" + p.Code + "\x00" + p.Path))
		results[i] = m{
			"ruleId": p.Code, "ruleIndex": index[p.Code], "level": problems.Level(p.Answer),
			"message": m{"text": p.Message()}, "locations": []m{place},
			"partialFingerprints": m{"harmattan/v1": hex.EncodeToString(sum[:16])},
			"properties":          m{"answer": p.Answer},
		}
	}
	name, version, _ := strings.Cut(r.Tool, " ")
	call := m{"executionSuccessful": exit != 2, "exitCode": exit}
	if log.Left > 0 {
		call["toolExecutionNotifications"] = []m{{"level": "warning", "message": m{"text": report.Plural(log.Left, "problem") + " did not fit in this file. The worst are here."}}}
	}
	log.body = m{
		"$schema": "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json",
		"version": "2.1.0",
		"runs": []m{{
			"tool":        m{"driver": m{"name": "Harmattan", "semanticVersion": version, "fullName": name + " " + version + ", rules " + r.Pack, "rules": list}},
			"columnKind":  "utf16CodeUnits",
			"invocations": []m{call},
			"results":     results,
			"properties":  m{"asOf": r.AsOf, "standard": r.Standard, "notice": r.Notice, "totals": r.Totals},
		}},
	}
	return log
}

func describe(sets ...[]rules.Rule) ([]m, map[string]int) {
	list, index := []m{}, map[string]int{}
	for i, set := range sets {
		tag := []string{"nigeria", "fhir"}[i]
		for _, r := range set {
			help := r.Why + "\n\nFix: " + r.Fix + "\n\nSource: " + r.Source + "."
			if r.Review == "awaiting_clinician" {
				help += "\n\nNot yet reviewed by a clinician."
			}
			index[r.Code] = len(list)
			list = append(list, m{
				"id": r.Code, "shortDescription": m{"text": r.Title}, "fullDescription": m{"text": r.Why}, "help": m{"text": help},
				"defaultConfiguration": m{"level": problems.Level(r.Answer)},
				"properties":           m{"tags": []string{"health-data", tag}, "problem.severity": problems.Level(r.Answer)},
			})
		}
	}
	return list, index
}
