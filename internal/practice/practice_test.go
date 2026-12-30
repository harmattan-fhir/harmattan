package practice

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type rig struct {
	t     *testing.T
	x     *Exchange
	srv   *httptest.Server
	saved atomic.Int32
	slept atomic.Int64
}

func open(t *testing.T) *rig {
	g := &rig{t: t, x: New(true, time.Now)}
	g.x.sleep = func(_ context.Context, d time.Duration) { g.slept.Add(int64(d)) }
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/token", g.x.Token)
	mux.HandleFunc("GET /fhir/.well-known/smart-configuration", g.x.Discovery)
	mux.Handle("/fhir/", g.x.Wrap("/fhir", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			g.saved.Add(1)
			w.WriteHeader(201)
		}
	})))
	g.srv = httptest.NewServer(mux)
	t.Cleanup(g.srv.Close)
	return g
}

func (g *rig) set(raw string) {
	g.t.Helper()
	var c Change
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		g.t.Fatal(err)
	}
	if err := g.x.Set(c); err != nil {
		g.t.Fatal(raw, err)
	}
}

func (g *rig) send(method, path, body, token string) (int, http.Header) {
	r, _ := http.NewRequest(method, g.srv.URL+path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return 0, nil
	}
	defer res.Body.Close()
	return res.StatusCode, res.Header
}

func TestFaults(t *testing.T) {
	for _, c := range []struct {
		fault  string
		status int
		saved  int32
		slept  time.Duration
		wait   string
	}{
		{"", 201, 1, 0, ""}, {"down", 503, 0, 0, "30"}, {"busy", 429, 0, 0, "2"}, {"slow", 201, 1, late, ""}, {"refuses", 422, 0, 0, ""},
		{"silent", 0, 0, never, ""}, {"cut", 0, 0, 0, ""}, {"lost-answer", 0, 1, 0, ""},
	} {
		g := open(t)
		g.set(fmt.Sprintf(`{"fault":%q,"times":1}`, c.fault))
		got, h := g.send("POST", "/fhir/Patient", `{"resourceType":"Patient"}`, "")
		if got != c.status || g.saved.Load() != c.saved || time.Duration(g.slept.Load()) != c.slept || h.Get("Retry-After") != c.wait {
			t.Errorf("%q: status %d, saved %d, slept %v, wait %q", c.fault, got, g.saved.Load(), time.Duration(g.slept.Load()), h.Get("Retry-After"))
		}
		if again, _ := g.send("POST", "/fhir/Patient", `{"resourceType":"Patient"}`, ""); again != 201 {
			t.Errorf("%q outlived its one request: %d", c.fault, again)
		}
		log := g.x.State()["log"].([]Entry)
		if len(log) != 2 || log[1].Fault != c.fault || log[1].Status != c.status || log[1].Sent != "1 Patient" {
			t.Errorf("%q: log %+v", c.fault, log)
		}
	}
	if len(Faults) != 7 {
		t.Error("a new fault needs a line above")
	}
	g := open(t)
	g.set(`{"fault":"down"}`)
	for range 5 {
		if got, _ := g.send("GET", "/fhir/Patient", "", ""); got != 503 {
			t.Error("a fault with no end stopped", got)
		}
	}
	g.set(`{"strict":false}`)
	if g.x.State()["fault"] != "down" || g.x.Strict() {
		t.Error("changing one switch moved another")
	}
	g.x.Reset()
	if s := g.x.State(); s["fault"] != "" || !g.x.Strict() || len(s["log"].([]Entry)) != 0 {
		t.Error("reset left something", s)
	}
}

func TestBadChanges(t *testing.T) {
	x := New(false, time.Now)
	for _, raw := range []string{`{"fault":"earthquake"}`, `{"times":-1}`, `{"times":1001}`, `{"key":{}}`, `{"key":"x"}`, `{"key":{"kty":"oct","k":"AAAA"}}`, `{"key":{"kty":"RSA","n":"AQAB","e":"AQAB"}}`, `{"key":{"kty":"EC","crv":"P-384","x":"AA","y":"AA"}}`, `{"fault":"down","key":{"kty":"RSA","d":"ZZ"}}`} {
		var c Change
		_ = json.Unmarshal([]byte(raw), &c)
		if err := x.Set(c); err == nil || strings.Contains(err.Error(), "ZZ") {
			t.Error(raw, err)
		}
		if x.State()["fault"] != "" {
			t.Error(raw, "was half applied")
		}
	}
}

func TestLogSaysNothingPersonal(t *testing.T) {
	g := open(t)
	g.send("GET", "/fhir/Patient?name=ZZname&identifier=ZZ1", "", "ZZtoken")
	g.send("GET", "/fhir/Patient/ZZid/_history/ZZ", "", "")
	g.send("GET", "/fhir/ZZkind/$ZZ", "", "")
	g.send("ZZVERB", "/fhir/$ZZ", "", "")
	g.send("POST", "/fhir/Bundle", `{"resourceType":"Bundle","type":"ZZtype","entry":[{"resource":{"resourceType":"ZZ"}},{"resource":{"resourceType":"Patient","id":"ZZ"},"request":{"ifNoneExist":"identifier=ZZ"}},{"request":{"method":"DELETE","url":"Patient/ZZ"}},"ZZ"]}`, "")
	g.send("POST", "/fhir/Patient", `ZZ not json`, "")
	raw, _ := json.Marshal(g.x.State())
	if strings.Contains(string(raw), "ZZ") {
		t.Errorf("the log repeats what was sent: %s", raw)
	}
	log := g.x.State()["log"].([]Entry)
	if len(log) != 6 || log[1].Sent != "bundle: 2 another kind, 1 Patient, 1 removal" || !log[1].Guarded || log[4].Path != "Patient/…" {
		t.Errorf("%+v", log)
	}
	for range most + 10 {
		g.x.add(Entry{From: "clinic"})
	}
	// The six before came from an app. A busy clinic does not push them out.
	if n := len(g.x.State()["log"].([]Entry)); n != most+6 {
		t.Error("the log grew to", n)
	}
}

func TestTooBig(t *testing.T) {
	g := open(t)
	r := httptest.NewRequest("POST", "/fhir/Patient", io.LimitReader(rand.Reader, MaxBody+1))
	w := httptest.NewRecorder()
	g.srv.Config.Handler.ServeHTTP(w, r)
	if w.Code != 413 || g.saved.Load() != 0 {
		t.Error(w.Code)
	}
}

func (g *rig) token(f url.Values, basic ...string) (int, m) {
	r, _ := http.NewRequest("POST", g.srv.URL+"/auth/token", strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if len(basic) == 2 {
		r.SetBasicAuth(basic[0], basic[1])
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		g.t.Fatal(err)
	}
	defer res.Body.Close()
	var out m
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestPasswordSignIn(t *testing.T) {
	g := open(t)
	now := time.Now()
	g.x.now = func() time.Time { return now }
	if c, _ := g.send("GET", "/fhir/Patient", "", ""); c != 200 {
		t.Error("sign-in should start switched off", c)
	}
	g.set(`{"signIn":true}`)
	c, h := g.send("GET", "/fhir/Patient", "", "")
	if c != 401 || !strings.HasPrefix(h.Get("WWW-Authenticate"), "Bearer") {
		t.Error(c, h)
	}
	for _, open := range []string{"/fhir/metadata", "/fhir/.well-known/smart-configuration"} {
		if c, _ := g.send("GET", open, "", ""); c != 200 {
			t.Error(open, "must be open to all", c)
		}
	}
	grant := url.Values{"grant_type": {"client_credentials"}}
	code, out := g.token(grant, Client, Secret)
	tok, _ := out["access_token"].(string)
	if code != 200 || tok == "" || out["expires_in"] != 300.0 {
		t.Fatal(code, out)
	}
	if code, _ := g.token(url.Values{"grant_type": {"client_credentials"}, "client_id": {Client}, "client_secret": {Secret}}); code != 200 {
		t.Error("secret in the form", code)
	}
	if c, _ := g.send("GET", "/fhir/Patient", "", tok); c != 200 {
		t.Error("a good token was refused", c)
	}
	if c, _ := g.send("GET", "/fhir/Patient", "", tok+"x"); c != 401 {
		t.Error("a bad token worked", c)
	}
	if code, _ := g.token(grant, Client, "wrong"); code != 401 {
		t.Error("a wrong secret worked", code)
	}
	if code, _ := g.token(url.Values{"grant_type": {"password"}}, Client, Secret); code != 400 {
		t.Error("another grant worked", code)
	}
	now = now.Add(life)
	if c, _ := g.send("GET", "/fhir/Patient", "", tok); c != 401 {
		t.Error("an old token worked", c)
	}
}

var b64 = base64.RawURLEncoding

func sign(alg string, body m, by func([]byte) []byte) string {
	h, _ := json.Marshal(m{"alg": alg, "typ": "JWT"})
	b, _ := json.Marshal(body)
	text := b64.EncodeToString(h) + "." + b64.EncodeToString(b)
	sum := sha512.Sum384([]byte(text))
	return text + "." + b64.EncodeToString(by(sum[:]))
}

func TestKeySignIn(t *testing.T) {
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ek, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	point, _ := ek.PublicKey.Bytes()
	for _, k := range []struct {
		alg, other string
		jwk        m
		by         func([]byte) []byte
	}{
		{"RS384", "ES384", m{"kty": "RSA", "n": b64.EncodeToString(rk.N.Bytes()), "e": b64.EncodeToString(big.NewInt(int64(rk.E)).Bytes())}, func(sum []byte) []byte {
			s, _ := rsa.SignPKCS1v15(rand.Reader, rk, crypto.SHA384, sum)
			return s
		}},
		{"ES384", "none", m{"kty": "EC", "crv": "P-384", "x": b64.EncodeToString(point[1:49]), "y": b64.EncodeToString(point[49:])}, func(sum []byte) []byte {
			r, s, _ := ecdsa.Sign(rand.Reader, ek, sum)
			out := make([]byte, 96)
			r.FillBytes(out[:48])
			s.FillBytes(out[48:])
			return out
		}},
	} {
		g := open(t)
		n := 0
		good := func() m {
			n++
			return m{"iss": Client, "sub": Client, "aud": g.srv.URL + "/auth/token", "exp": time.Now().Add(4 * time.Minute).Unix(), "jti": fmt.Sprint("j", n)}
		}
		try := func(jwt string) (int, m) {
			return g.token(url.Values{"grant_type": {"client_credentials"}, "client_assertion_type": {jwtUse}, "client_assertion": {jwt}})
		}
		if c, _ := try(sign(k.alg, good(), k.by)); c != 401 {
			t.Error("worked before a key was added")
		}
		raw, _ := json.Marshal(m{"key": k.jwk, "signIn": true})
		g.set(string(raw))
		first := sign(k.alg, good(), k.by)
		c, out := try(first)
		if c != 200 {
			t.Fatal(k.alg, c, out)
		}
		if c, _ := g.send("GET", "/fhir/Patient", "", out["access_token"].(string)); c != 200 {
			t.Error(k.alg, "token refused", c)
		}
		if c, _ := try(first); c != 401 {
			t.Error(k.alg, "the same signed request worked twice")
		}
		for name, edit := range map[string]func(m){
			"iss": func(b m) { b["iss"] = "someone" }, "sub": func(b m) { delete(b, "sub") }, "aud": func(b m) { b["aud"] = "http://elsewhere.example/auth/token" },
			"late": func(b m) { b["exp"] = time.Now().Add(-time.Second).Unix() }, "long": func(b m) { b["exp"] = time.Now().Add(time.Hour).Unix() },
			"no exp": func(b m) { delete(b, "exp") }, "no jti": func(b m) { delete(b, "jti") },
		} {
			b := good()
			edit(b)
			if c, _ := try(sign(k.alg, b, k.by)); c != 401 {
				t.Error(k.alg, name, c)
			}
		}
		part := strings.Split(sign(k.alg, good(), k.by), ".")
		later, _ := json.Marshal(good())
		for _, bad := range []string{sign(k.other, good(), k.by), sign("none", good(), func([]byte) []byte { return nil }), part[0] + "." + b64.EncodeToString(later) + "." + part[2], part[0] + "." + part[1] + ".", "a.b.c", "x"} {
			if c, _ := try(bad); c != 401 {
				t.Error(k.alg, "a forged request worked", c)
			}
		}
	}
}

func TestTheMarkerNeverGoesFurther(t *testing.T) {
	for _, method := range []string{"GET", "POST", "OPTIONS"} {
		got := "nothing came"
		h := New(true, time.Now).Wrap("/fhir", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header.Get(From) }))
		r := httptest.NewRequest(method, "/fhir/Patient", strings.NewReader(`{"resourceType":"Patient"}`))
		r.Header.Set(From, "clinic")
		if h.ServeHTTP(httptest.NewRecorder(), r); got != "" {
			t.Error(method, got)
		}
	}
}

// One record without a guard is enough to make a second copy, so the bundle is not safe to repeat.
func TestABundleIsGuardedOnlyAsAWhole(t *testing.T) {
	const one, other = `{"resource":{"resourceType":"Patient"},"request":{"method":"POST","ifNoneExist":"identifier=a"}}`, `{"resource":{"resourceType":"Patient"},"request":{"method":"POST"}}`
	for entries, want := range map[string]bool{one: true, one + "," + one: true, one + "," + other: false, other: false} {
		var e Entry
		e.describe([]byte(`{"resourceType":"Bundle","type":"transaction","entry":[` + entries + `]}`))
		if e.Guarded != want {
			t.Error(entries, e.Guarded)
		}
	}
}

func TestLinksUseTheAddressTheSenderUsed(t *testing.T) {
	r := httptest.NewRequest("GET", "http://practice.example.org/fhir/Patient", nil)
	if got := Base(r); got != "http://practice.example.org/fhir/" {
		t.Error(got)
	}
	r.Header.Set("X-Forwarded-Proto", "https")
	if got := Base(r); got != "https://practice.example.org/fhir/" {
		t.Error(got)
	}
}

func TestARefusedBodyKeepsItsSize(t *testing.T) {
	g := open(t)
	if code, _ := g.send("POST", "/fhir/Patient", strings.Repeat("[", 65)+strings.Repeat("]", 65), ""); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	g.x.mu.Lock()
	defer g.x.mu.Unlock()
	if n := g.x.log[len(g.x.log)-1].Size; n != 130 {
		t.Error(n)
	}
}
