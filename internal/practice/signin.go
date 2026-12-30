package practice

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The practice sign-in. The secret is public on purpose: it guards invented records only.
const (
	Client = "practice-app"
	Secret = "practice-only"
	life   = 5 * time.Minute // SMART Backend Services asks for no longer, for tokens and for signed requests
	jwtUse = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"
)

// desk gives out tokens.
type desk struct {
	key    *key
	tokens map[string]time.Time
	used   map[string]time.Time // signed requests already seen, so none works twice
}

func (d *desk) clear() { *d = desk{tokens: map[string]time.Time{}, used: map[string]time.Time{}} }

type key struct {
	alg string
	pub crypto.PublicKey
}

// readKey takes a public key as a JWK. A private one is refused, so nobody pastes it here by habit.
func readKey(raw []byte) (*key, error) {
	var j struct{ Kty, Crv, N, E, X, Y, D string }
	if json.Unmarshal(raw, &j) != nil {
		return nil, errors.New("Paste one public key as a JWK.")
	}
	if j.D != "" {
		return nil, errors.New("That is a private key. Never share it; paste the public one. Make a new key now.")
	}
	num := func(s string) *big.Int {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil || len(b) == 0 || len(b) > 1024 {
			return nil
		}
		return new(big.Int).SetBytes(b)
	}
	switch {
	case j.Kty == "RSA":
		n, e := num(j.N), num(j.E)
		if n == nil || e == nil || !e.IsInt64() || e.Int64() < 3 || e.Int64() > 1<<31-1 || e.Bit(0) == 0 || n.BitLen() < 2048 || n.BitLen() > 8192 {
			return nil, errors.New("Use an RSA key of at least 2048 bits.")
		}
		return &key{"RS384", &rsa.PublicKey{N: n, E: int(e.Int64())}}, nil
	case j.Kty == "EC" && j.Crv == "P-384":
		x, errX := base64.RawURLEncoding.DecodeString(j.X)
		y, errY := base64.RawURLEncoding.DecodeString(j.Y)
		if errX == nil && errY == nil && len(x) == 48 && len(y) == 48 {
			if pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P384(), append(append([]byte{4}, x...), y...)); err == nil {
				return &key{"ES384", pub}, nil
			}
		}
	}
	return nil, errors.New("Use an RSA key (RS384) or a P-384 key (ES384).")
}

func (k *key) signed(text string, sig []byte) bool {
	sum := sha512.Sum384([]byte(text))
	switch p := k.pub.(type) {
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(p, crypto.SHA384, sum[:], sig) == nil
	case *ecdsa.PublicKey:
		return len(sig) == 96 && ecdsa.Verify(p, sum[:], new(big.Int).SetBytes(sig[:48]), new(big.Int).SetBytes(sig[48:]))
	}
	return false
}

// proven checks a signed request. It gives the reason it fails, or "".
func (d *desk) proven(token, host, folder string, now time.Time) string {
	if d.key == nil {
		return "No public key was added on the control page."
	}
	part := strings.Split(token, ".")
	if len(part) != 3 {
		return "The signed request is not a JWT."
	}
	var raw [3][]byte
	for i, p := range part {
		var err error
		if raw[i], err = base64.RawURLEncoding.DecodeString(p); err != nil {
			return "The signed request is not a JWT."
		}
	}
	var head struct{ Alg string }
	var body struct {
		Iss, Sub, Jti string
		Aud           any
		Exp           float64
	}
	if json.Unmarshal(raw[0], &head) != nil || json.Unmarshal(raw[1], &body) != nil {
		return "The signed request is not a JWT."
	}
	if head.Alg != d.key.alg {
		return "Sign with " + d.key.alg + ", to match the key on the control page."
	}
	if !d.key.signed(part[0]+"."+part[1], raw[2]) {
		return "The signature does not match the key on the control page."
	}
	if body.Iss != Client || body.Sub != Client {
		return "iss and sub must both be " + Client + "."
	}
	to := false
	list, ok := body.Aud.([]any)
	if !ok {
		list = []any{body.Aud}
	}
	for _, a := range list {
		s, _ := a.(string)
		u, err := url.Parse(s)
		to = to || (err == nil && u.Host == host && u.Path == folder+"/auth/token")
	}
	if !to {
		return "aud must be this token address."
	}
	exp := time.UnixMilli(int64(min(max(body.Exp, 0), 1e11) * 1000))
	if !exp.After(now) {
		return "The signed request has expired."
	}
	if exp.Sub(now) > life+30*time.Second { // clocks differ a little
		return "exp must be at most 5 minutes from now."
	}
	if body.Jti == "" || len(body.Jti) > 200 {
		return "jti is missing."
	}
	if _, seen := d.used[body.Jti]; seen {
		return "This signed request was used before. Make a new one each time."
	}
	d.used[body.Jti] = exp
	return ""
}

type under struct{}

// Under marks a request to an exchange that is in a folder, because it shares an address with the checker.
func Under(r *http.Request, name string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), under{}, name))
}

func folder(r *http.Request) string {
	s, _ := r.Context().Value(under{}).(string)
	return s
}

// Base is the address of the FHIR server a request came to, ending in /.
func Base(r *http.Request) string { return origin(r) + folder(r) + "/fhir/" }

// origin is the address the sender used. A service that gives this one HTTPS, such as Codespaces, says so in a header.
// Only links in the answer to that same sender are made from it.
func origin(r *http.Request) string {
	scheme := "http://"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https://"
	}
	return scheme + r.Host
}

// Token answers POST /auth/token.
func (x *Exchange) Token(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	bad := func(status int, code, why string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(m{"error": code, "error_description": why})
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") || r.ParseForm() != nil {
		bad(http.StatusBadRequest, "invalid_request", "Send a form, as application/x-www-form-urlencoded.")
		return
	}
	f := r.PostForm
	if f.Get("grant_type") != "client_credentials" {
		bad(http.StatusBadRequest, "unsupported_grant_type", "grant_type must be client_credentials.")
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	now := x.now()
	for _, list := range []map[string]time.Time{x.auth.tokens, x.auth.used} {
		for k, end := range list {
			if !end.After(now) {
				delete(list, k)
			}
		}
		if len(list) > 10_000 {
			bad(http.StatusServiceUnavailable, "temporarily_unavailable", "Too many tokens. Reset the practice server.")
			return
		}
	}
	why := ""
	if f.Get("client_assertion_type") != "" || f.Get("client_assertion") != "" {
		if why = "client_assertion_type must be " + jwtUse + "."; f.Get("client_assertion_type") == jwtUse {
			why = x.auth.proven(f.Get("client_assertion"), r.Host, folder(r), now)
		}
	} else {
		id, pass, ok := r.BasicAuth()
		if !ok {
			id, pass = f.Get("client_id"), f.Get("client_secret")
		}
		if id != Client || subtle.ConstantTimeCompare([]byte(pass), []byte(Secret)) != 1 {
			why = "The practice client is " + Client + " and its secret is " + Secret + "."
		}
	}
	if why != "" {
		bad(http.StatusUnauthorized, "invalid_client", why)
		return
	}
	t := rand.Text()
	x.auth.tokens[t] = now.Add(life)
	_ = json.NewEncoder(w).Encode(m{"access_token": t, "token_type": "bearer", "expires_in": int(life.Seconds()), "scope": "system/*.*"})
}

// Discovery answers /.well-known/smart-configuration, which SMART software reads first.
func (x *Exchange) Discovery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(m{"token_endpoint": origin(r) + folder(r) + "/auth/token", "grant_types_supported": []string{"client_credentials"},
		"token_endpoint_auth_methods_supported": []string{"private_key_jwt", "client_secret_basic", "client_secret_post"}, "token_endpoint_auth_signing_alg_values_supported": []string{"RS384", "ES384"},
		"scopes_supported": []string{"system/*.*"}, "capabilities": []string{"client-confidential-asymmetric", "client-confidential-symmetric", "permission-v1"}})
}

// refuse says why a request may not pass, or "".
func (x *Exchange) refuse(r *http.Request) string {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.signIn || strings.HasSuffix(r.URL.Path, "/metadata") { // FHIR lets anyone ask a server what it does
		return ""
	}
	kind, t, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	end, ok := x.auth.tokens[t]
	switch {
	case !strings.EqualFold(kind, "Bearer") || t == "":
		return "Sign in first: ask " + folder(r) + "/auth/token for a token, then send it as Authorization: Bearer."
	case !ok || !end.After(x.now()):
		return "That token is wrong or has expired. Ask for a new one."
	}
	return ""
}
