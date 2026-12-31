package rules_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Many patients behind one link must not make every dose slow.
func TestManyPatientsWithOneNumberStayQuick(t *testing.T) {
	const many = 4000
	p, in := load(t), []rules.Record{}
	for i := range many {
		in = append(in, rules.Record{Name: fmt.Sprint("p", i), Doc: i, Data: map[string]any{"resourceType": "Patient", "id": "1", "birthDate": "2026-01-01", "name": []any{map[string]any{"family": "Okafor"}}}})
	}
	for i := range many {
		in = append(in, rules.Record{Name: fmt.Sprint("d", i), Doc: many + i, Data: map[string]any{"resourceType": "Immunization", "patient": map[string]any{"reference": "Patient/1"}, "occurrenceDateTime": "2026-02-01"}})
	}
	from := time.Now()
	p.Check(in, from)
	if took := time.Since(from); took > 5*time.Second {
		t.Errorf("%d patients and %d doses took %s", many, many, took)
	}
}
