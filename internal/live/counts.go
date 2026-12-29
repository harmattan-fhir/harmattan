package live

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// Steps for how long a check took, in seconds.
var steps = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

// counts holds totals only. Nothing in it can point to a person or a clinic.
type counts struct {
	sync.Mutex
	version, pack string
	records       map[string]int
	rules         map[string]int
	refusals      map[string]int
	buckets       []int
	messages      int
	seconds       float64
	last          int64
}

func newCounts(version, pack string) *counts {
	c := &counts{version: version, pack: pack, records: map[string]int{}, rules: map[string]int{}, refusals: map[string]int{}, buckets: make([]int, len(steps))}
	// Start every line at zero, or the first problem after a restart would look like no change.
	for _, a := range []rules.Answer{rules.Accept, rules.Flag, rules.Reject, rules.NotChecked} {
		c.records[string(a)] = 0
	}
	for _, r := range []string{"sign_in", "type", "busy", "size", "cut_off", "unreadable", "slow", "broke"} {
		c.refusals[r] = 0
	}
	return c
}

func (c *counts) refused(reason string) {
	c.Lock()
	defer c.Unlock()
	c.refusals[reason]++
}

func (c *counts) checked(r report.Report, codes map[string]int, took time.Duration) {
	c.Lock()
	defer c.Unlock()
	c.records[string(rules.Accept)] += r.Totals.Accept
	c.records[string(rules.Flag)] += r.Totals.Flag
	c.records[string(rules.Reject)] += r.Totals.Reject
	c.records[string(rules.NotChecked)] += r.Totals.NotChecked
	for k, n := range codes {
		c.rules[k] += n
	}
	c.messages++
	c.seconds += took.Seconds()
	for i, s := range steps {
		if took.Seconds() <= s {
			c.buckets[i]++
		}
	}
	c.last = time.Now().Unix()
}

// show writes the counts the way Prometheus reads them.
func (c *counts) show(w http.ResponseWriter, _ *http.Request) {
	c.Lock()
	defer c.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	head := func(name, kind, help string) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
	}
	head("harmattan_build_info", "gauge", "The version running.")
	fmt.Fprintf(w, "harmattan_build_info{version=%q,rules=%q} 1\n", c.version, c.pack)
	head("harmattan_records_total", "counter", "Records checked, by answer.")
	for _, k := range sorted(c.records) {
		fmt.Fprintf(w, "harmattan_records_total{answer=%q} %d\n", k, c.records[k])
	}
	head("harmattan_findings_total", "counter", "Times each rule spoke.")
	for _, k := range sorted(c.rules) {
		fmt.Fprintf(w, "harmattan_findings_total{rule=%q} %d\n", k, c.rules[k])
	}
	head("harmattan_refused_messages_total", "counter", "Messages that could not be checked, by reason.")
	for _, k := range sorted(c.refusals) {
		fmt.Fprintf(w, "harmattan_refused_messages_total{reason=%q} %d\n", k, c.refusals[k])
	}
	head("harmattan_check_seconds", "histogram", "How long each message took.")
	for i, s := range steps {
		fmt.Fprintf(w, "harmattan_check_seconds_bucket{le=\"%g\"} %d\n", s, c.buckets[i])
	}
	fmt.Fprintf(w, "harmattan_check_seconds_bucket{le=\"+Inf\"} %d\nharmattan_check_seconds_sum %g\nharmattan_check_seconds_count %d\n", c.messages, c.seconds, c.messages)
	head("harmattan_last_check_timestamp_seconds", "gauge", "When a message was last checked, or 0.")
	fmt.Fprintf(w, "harmattan_last_check_timestamp_seconds %d\n", c.last)
}
