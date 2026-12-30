package system

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	maxAnswer = 5 << 20
	perCall   = 30 * time.Second
)

// client talks to one FHIR server. It never follows a redirect, so a sign-in key stays with that server.
type client struct {
	base string
	auth string
	http *http.Client
	weak *http.Client // sends in small pieces and never reuses a connection, for a bad line
}

type answer struct {
	status   int
	location string
	version  string // the ETag, which names the record's version
	body     map[string]any
}

// extra is what an ordinary request does not need.
type extra struct {
	unless string        // If-None-Exist: save only if nothing matches this search
	match  string        // If-Match: change only this version
	cut    float64       // stop after this share of the record, as a power cut does
	pause  time.Duration // wait between small pieces, as a bad line does
}

var errCut = errors.New("the power went off")

// line gives a record out in pieces.
type line struct {
	ctx  context.Context
	left []byte
	stop int // bytes to send before the power goes; under 0 means never
	size int
	wait time.Duration
}

func (l *line) Read(p []byte) (int, error) {
	if l.stop == 0 {
		return 0, errCut
	}
	if len(l.left) == 0 {
		return 0, io.EOF
	}
	n := min(len(p), len(l.left), l.size)
	if l.stop > 0 {
		n = min(n, l.stop)
		l.stop -= n
	}
	copy(p, l.left[:n])
	l.left = l.left[n:]
	if l.wait > 0 {
		select {
		case <-l.ctx.Done():
			return n, l.ctx.Err()
		case <-time.After(l.wait):
		}
	}
	return n, nil
}

func newClient(ctx context.Context, address, auth string) (*client, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("write the address in full, such as https://test.example.org/fhir")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("leave sign-in details and anything after ? or # out of the address; put sign-in details in HARMATTAN_AUTH")
	}
	if strings.ContainsAny(auth, "\r\n") {
		return nil, errors.New("HARMATTAN_AUTH must be one line, such as: Bearer abc")
	}
	open := auth != "" && u.Scheme == "http" // anyone on the way could read the sign-in, so it must stay near
	if open && errors.Is(nearby(ctx, u.Hostname()), errPublic) {
		return nil, errPublic // a name that is not there yet may only be starting, and each connection looks again
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = perCall
	if open {
		tr.Proxy = nil // a proxy would look the name up for itself
		dial := (&net.Dialer{Timeout: perCall, KeepAlive: perCall, Control: onlyNear}).DialContext
		tr.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			if host, _, err := net.SplitHostPort(address); err != nil {
				return nil, err
			} else if err := nearby(ctx, host); err != nil {
				return nil, err
			}
			return dial(ctx, network, address)
		}
	}
	weak := tr.Clone()
	weak.WriteBufferSize, weak.DisableKeepAlives = 64, true
	stay := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client{strings.TrimRight(u.String(), "/"), auth,
		&http.Client{Transport: tr, Timeout: perCall, CheckRedirect: stay}, &http.Client{Transport: weak, Timeout: perCall, CheckRedirect: stay}}, nil
}

// lookup finds the addresses behind a name. A test replaces it.
var lookup = net.DefaultResolver.LookupIPAddr

// nearby gives no error when every address of the host is on this computer or a private network.
func nearby(ctx context.Context, host string) error {
	list, err := lookup(ctx, host)
	if err != nil {
		return reason(err)
	}
	if len(list) == 0 {
		return errNowhere
	}
	for _, a := range list {
		if !near(a.IP) {
			return errPublic
		}
	}
	return nil
}

func near(ip net.IP) bool { return ip.IsLoopback() || ip.IsPrivate() }

// onlyNear stops a connection to a public address before it opens.
func onlyNear(_, address string, _ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil || !near(at.Addr().Unmap().AsSlice()) {
		return errPublic
	}
	return nil
}

func (c *client) call(ctx context.Context, method, path string, send any) (answer, error) {
	return c.callWith(ctx, method, path, send, extra{})
}

func (c *client) callWith(ctx context.Context, method, path string, send any, x extra) (answer, error) {
	var body io.Reader
	size, use := 0, c.http
	if send != nil {
		raw, err := json.Marshal(send)
		if err != nil {
			return answer{}, err
		}
		size, body = len(raw), bytes.NewReader(raw)
		if x.cut > 0 || x.pause > 0 {
			l := &line{ctx: ctx, left: raw, stop: -1, size: max(1, len(raw)/10), wait: x.pause}
			if x.cut > 0 {
				l.stop = max(1, int(float64(len(raw))*x.cut))
			}
			body, use = l, c.weak
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.base+"/"+path, "/"), body)
	if err != nil {
		return answer{}, errors.New("the address does not work")
	}
	if size > 0 {
		req.ContentLength = int64(size) // the system is told how much to expect, even when less will come
	}
	if x.unless != "" {
		req.Header.Set("If-None-Exist", x.unless)
	}
	if x.match != "" {
		req.Header.Set("If-Match", x.match)
	}
	if method == http.MethodGet {
		req.Header.Set("Cache-Control", "no-cache") // an old search answer would hide a second copy
	}
	req.Header.Set("Accept", "application/fhir+json")
	req.Header.Set("User-Agent", "harmattan")
	if send != nil {
		req.Header.Set("Content-Type", "application/fhir+json; charset=utf-8")
		req.Header.Set("Prefer", "return=representation")
	}
	if c.auth != "" {
		req.Header.Set("Authorization", c.auth)
	}
	res, err := use.Do(req)
	if err != nil {
		return answer{}, reason(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return answer{status: res.StatusCode}, errBroke
	}
	a := answer{status: res.StatusCode, location: res.Header.Get("Location"), version: res.Header.Get("ETag")}
	if len(raw) <= maxAnswer {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		_ = dec.Decode(&a.body) // an answer that is not JSON simply has no body; callers check what they need
	}
	return a, nil
}

// The reasons that decide whether to ask again.
var (
	errStopped = errors.New("it was stopped")
	errLate    = errors.New("it did not answer in time")
	errTrust   = errors.New("its security certificate could not be trusted")
	errPlain   = errors.New("it does not use https; write http:// instead")
	errPublic  = errors.New("sign-in details would cross the internet unprotected; use an https address")
	errNowhere = errors.New("that address was not found")
	errBroke   = errors.New("the answer broke off")
)

func reason(err error) error {
	var dns *net.DNSError
	var slow net.Error
	switch {
	case errors.Is(err, errCut):
		return errCut
	case errors.Is(err, errPublic):
		return errPublic
	case errors.Is(err, errStopped), errors.Is(err, context.Canceled):
		return errStopped
	case errors.Is(err, errNowhere), errors.As(err, &dns):
		return errNowhere
	case errors.As(err, &slow) && slow.Timeout():
		return errors.New("it took over 30 seconds to answer")
	case strings.Contains(err.Error(), "certificate"):
		return errTrust
	case strings.Contains(err.Error(), "server gave HTTP response to HTTPS client"):
		return errPlain
	}
	return errors.New("nothing answered there")
}

// reasons are FHIR's fixed codes for why a request failed.
var reasons = strings.Fields(`invalid structure required value invariant security login unknown expired forbidden suppressed
	processing not-supported duplicate multiple-matches not-found deleted too-long code-invalid extension too-costly
	business-rule conflict transient lock-error no-store exception timeout incomplete throttled informational`)

// said is FHIR's code for the server's reason. Its own words stay behind: they can name a real patient
// it already holds, or show how it is built inside.
func (a answer) said() string {
	list := asList(a.body["issue"])
	for _, want := range []string{"error", "fatal", ""} {
		for _, x := range list {
			i, _ := x.(map[string]any)
			code, _ := i["code"].(string)
			if (want == "" || i["severity"] == want) && slices.Contains(reasons, code) {
				return code
			}
		}
	}
	return ""
}

// id finds the name the server gave a new record.
func (a answer) id(kind string) string {
	if s, _ := a.body["id"].(string); a.body["resourceType"] == kind && idForm.MatchString(s) {
		return s
	}
	parts := strings.Split(a.location, "/")
	for i := len(parts) - 2; i >= 0; i-- {
		if parts[i] == kind && idForm.MatchString(parts[i+1]) {
			return parts[i+1]
		}
	}
	return ""
}

// complains reports a success that carries an error, which some systems send.
func (a answer) complains() bool {
	if !a.status2xx() || a.body["resourceType"] != "OperationOutcome" {
		return false
	}
	list, _ := a.body["issue"].([]any)
	for _, x := range list {
		if i, _ := x.(map[string]any); i["severity"] == "error" || i["severity"] == "fatal" {
			return true
		}
	}
	return false
}

func (a answer) isResponse(n int) bool {
	list, _ := a.body["entry"].([]any)
	return a.body["resourceType"] == "Bundle" && (a.body["type"] == "transaction-response" || a.body["type"] == "batch-response") && len(list) == n
}

// parts reads what a system says about each record in a bundle.
func (a answer) parts() []answer {
	if !a.isResponse(len(asList(a.body["entry"]))) {
		return nil
	}
	var out []answer
	for _, x := range asList(a.body["entry"]) {
		e, _ := x.(map[string]any)
		res, _ := e["response"].(map[string]any)
		one := answer{}
		one.location, _ = res["location"].(string)
		text, _ := res["status"].(string)
		word, _, _ := strings.Cut(text, " ")
		one.status, _ = strconv.Atoi(word)
		if one.body, _ = e["resource"].(map[string]any); one.body == nil {
			one.body, _ = res["outcome"].(map[string]any)
		}
		out = append(out, one)
	}
	return out
}

func asList(v any) []any { l, _ := v.([]any); return l }

// entry is the system's answer for a bundle of one.
func (a answer) entry() answer {
	if list := a.parts(); a.status2xx() && len(list) == 1 && list[0].status != 0 {
		return list[0]
	}
	if a.status2xx() && a.body["resourceType"] != "OperationOutcome" {
		return answer{status: a.status} // it took the bundle but gave no address for the record
	}
	return a
}

// entries gives the address of each record that was made, and the first entry that failed.
func (a answer) entries() (places []string, bad answer) {
	for _, one := range a.parts() {
		if one.status != 0 && !one.status2xx() {
			if bad.status == 0 {
				bad = one
			}
			continue
		}
		for _, kind := range []string{"Patient", "Immunization"} {
			if id := one.id(kind); id != "" {
				places = append(places, kind+"/"+id)
				break
			}
		}
	}
	return places, bad
}

func (a answer) status2xx() bool { return a.status >= 200 && a.status < 300 }

func signIn(status int) string {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return "It asked for sign-in. Put it in HARMATTAN_AUTH, such as: Bearer abc."
	}
	return fmt.Sprintf("It answered with status %d.", status)
}
