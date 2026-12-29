// Package live checks records as they pass between systems, inside the organisation that owns them.
// It keeps nothing, sends nothing on, and never writes what a record says to an answer, a log or a count.
package live

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/intake"
	"github.com/harmattan-fhir/harmattan/internal/report"
	"github.com/harmattan-fhir/harmattan/internal/rules"
)

// MinKey is the shortest key allowed. It guards health records, so it must not be guessable.
const MinKey = 32

// AnswerHeader carries the answer, for systems that route on headers.
const AnswerHeader = "Harmattan-Answer"

const (
	callTime = 30 * time.Second
	waitTime = 5 * time.Second
)

// Config is what the service needs.
type Config struct {
	Version string
	Engine  *engine.Engine
	Key     string
	AtOnce  int // how many records are checked at the same time
	Log     *slog.Logger
	Clock   func() time.Time
}

type service struct {
	Config
	key   [32]byte
	slots chan struct{}
	count *counts
}

type m = map[string]any

// Handler answers POST /check, GET /metrics and GET /health.
func Handler(c Config) (http.Handler, error) {
	if len(c.Key) < MinKey {
		return nil, fmt.Errorf("the key must be at least %d characters", MinKey)
	}
	if strings.ContainsAny(c.Key, " \t\r\n") {
		return nil, errors.New("the key must not hold spaces or line breaks")
	}
	s := &service{Config: c, key: sha256.Sum256([]byte(c.Key)), slots: make(chan struct{}, max(1, c.AtOnce)), count: newCounts(c.Version, c.Engine.Pack.Title())}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	mux.Handle("GET /metrics", s.locked(http.HandlerFunc(s.count.show)))
	mux.Handle("POST /check", s.locked(http.HandlerFunc(s.check)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	}), nil
}

// locked takes the key as a bearer token, or as the password of a basic sign-in, which OpenHIM sends.
func (s *service) locked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, given, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(kind, "Bearer") {
			_, given, _ = r.BasicAuth()
		}
		sum := sha256.Sum256([]byte(given))
		if subtle.ConstantTimeCompare(sum[:], s.key[:]) != 1 {
			s.count.refused("sign_in")
			w.Header().Set("WWW-Authenticate", `Bearer realm="harmattan"`)
			outcome(w, http.StatusUnauthorized, issue("error", "login", "Sign in with the key.", "", ""))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *service) check(w http.ResponseWriter, r *http.Request) {
	start, id := time.Now(), trace(r)
	w.Header().Set("X-Request-ID", id)
	stop := func(status int, reason, code, say string) {
		s.count.refused(reason)
		s.Log.Warn("not checked", "request", id, "status", status, "reason", reason)
		outcome(w, status, issue("error", code, say, "", ""))
	}
	defer func() {
		if p := recover(); p != nil { // the message could hold part of a record, so only its type is logged
			s.Log.Error("broke", "request", id, "type", fmt.Sprintf("%T", p))
			s.count.refused("broke")
			outcome(w, http.StatusInternalServerError, issue("fatal", "exception", "Harmattan broke while checking this. Nothing was checked.", "", ""))
		}
	}()
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || (kind != "application/fhir+json" && kind != "application/json") {
		stop(http.StatusUnsupportedMediaType, "type", "not-supported", "Send the record as application/fhir+json.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTime)
	defer cancel()
	wait := time.NewTimer(waitTime)
	defer wait.Stop()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-wait.C:
		_, _ = io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, intake.SharedFile)) // or a sender who is not done sees a dropped line, not this answer
		w.Header().Set("Retry-After", "5")
		stop(http.StatusServiceUnavailable, "busy", "throttled", "Too many records at once. Try again shortly.")
		return
	case <-ctx.Done():
		return // the sender has gone
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, intake.SharedFile))
	if err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			stop(http.StatusRequestEntityTooLarge, "size", "too-long", "That is over 5 MB. Send it in smaller parts.")
			return
		}
		stop(http.StatusBadRequest, "cut_off", "incomplete", "The record did not arrive in full.")
		return
	}
	b := intake.Batch{Most: intake.SharedMost}
	if err := b.Add("record", raw); err != nil {
		stop(http.StatusBadRequest, "unreadable", "structure", err.Error()+".")
		return
	}
	now := s.Clock()
	rep := report.New(s.Version, s.Engine.Pack, now.Format(time.DateOnly), s.Engine.Check(ctx, b, now))
	if ctx.Err() != nil {
		stop(http.StatusServiceUnavailable, "slow", "timeout", "The check took too long. Nothing was checked.")
		return
	}
	answer, status := worst(rep), http.StatusOK
	if answer == rules.Reject {
		status = http.StatusUnprocessableEntity
	}
	var issues []m
	codes := map[string]int{}
	for _, res := range rep.Results {
		for _, f := range res.Findings {
			codes[f.Code]++
			issues = append(issues, finding(res, f))
		}
	}
	if len(issues) == 0 {
		issues = append(issues, issue("information", "informational", "Accepted. "+report.NotACertificate, "", ""))
	}
	took := time.Since(start)
	s.count.checked(rep, codes, took)
	s.Log.Info("checked", "request", id, "status", status, "answer", string(answer), "records", len(rep.Results), "rules", codes, "ms", took.Milliseconds())
	w.Header().Set(AnswerHeader, string(answer))
	outcome(w, status, issues...)
}

// worst puts a reject first, then anything that could not be checked: neither may hide.
func worst(r report.Report) rules.Answer {
	switch {
	case r.Totals.Reject > 0:
		return rules.Reject
	case r.Totals.NotChecked > 0:
		return rules.NotChecked
	case r.Totals.Flag > 0:
		return rules.Flag
	}
	return rules.Accept
}

var traceForm = regexp.MustCompile(`^([0-9a-f]{24}|[0-9a-f]{32}|[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12})$`)

// trace keeps OpenHIM's own number for a message, so staff can find it there. Free text is never taken.
func trace(r *http.Request) string {
	for _, h := range []string{"X-OpenHIM-TransactionID", "X-Request-ID"} {
		if v := r.Header.Get(h); traceForm.MatchString(v) {
			return v
		}
	}
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func finding(res rules.Result, f rules.Finding) m {
	severity, code := "error", "business-rule"
	switch f.Answer {
	case rules.Flag:
		severity = "warning"
	case rules.NotChecked:
		severity, code = "warning", "not-supported"
	}
	say := f.Title + ". Fix: " + f.Fix
	if f.Answer == rules.NotChecked {
		say = "Not checked. " + say
	}
	at := f.At
	if at == "" {
		at = strings.TrimPrefix(strings.TrimPrefix(f.Where, res.Kind), ".")
	}
	where := cmp.Or(res.Kind, "Resource") // a kind the standard does not have is not repeated
	if res.Base != "" {
		where = "Bundle." + res.Base
	}
	if at != "" {
		where += "." + at
	}
	out := issue(severity, code, say, f.Code, where)
	if f.Detail != "" {
		out["diagnostics"] = f.Detail
	}
	return out
}

const codes = "https://github.com/harmattan-fhir/harmattan/rules"

func issue(severity, code, say, rule, where string) m {
	d := m{"text": say}
	if rule != "" {
		d["coding"] = []m{{"system": codes, "code": rule}}
	}
	out := m{"severity": severity, "code": code, "details": d}
	if where != "" {
		out["expression"] = []string{where}
	}
	return out
}

func outcome(w http.ResponseWriter, status int, issues ...m) {
	w.Header().Set("Content-Type", "application/fhir+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(m{"resourceType": "OperationOutcome", "issue": issues}) // the sender has gone; nobody is left to tell
}

func sorted[V any](in map[string]V) []string {
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
