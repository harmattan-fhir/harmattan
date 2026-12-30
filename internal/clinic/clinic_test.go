package clinic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/web"
)

var load = sync.OnceValues(func() (*engine.Engine, error) { return engine.Load() })

func open(t *testing.T) (*Clinic, http.Handler) {
	t.Helper()
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	c, err := Open(context.Background(), "test", e, web.DemoMenu, nil, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, c.Page(web.DemoMenu("clinic", "../"))
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// done waits until nothing is left to do.
func done(t *testing.T, c *Clinic) []Job {
	t.Helper()
	for range 600 {
		all, busy := c.list(), false
		for _, j := range all {
			busy = busy || j.State == "waiting"
		}
		if !busy {
			return all
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the clinic never finished")
	return nil
}

func TestEverythingEndsAsWrittenDown(t *testing.T) {
	c, _ := open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	all, err := c.Play(ctx)
	if err != nil || len(all) < 100 {
		t.Fatal(err, len(all))
	}
	for _, r := range all {
		if !r.Pass {
			t.Errorf("%+v", r)
		}
	}
}

func TestScenariosHoldForAnyInventedPatient(t *testing.T) {
	c, h := open(t)
	n := 0
	for _, g := range scenarios {
		for _, s := range g.All {
			n++
			if w := call(h, "POST", "/api/scenarios", `{"code":"`+s.Code+`","seed":`+strings.Repeat("7", 1+n%6)+`}`); w.Code != http.StatusOK {
				t.Fatal(s.Code, w.Body)
			}
		}
	}
	for _, j := range done(t, c) {
		if j.AsExpected == nil || !*j.AsExpected {
			t.Error(j.Title, j.State, j.Answer, j.Reasons)
		}
	}
}

func TestAnUnexpectedEndIsShown(t *testing.T) {
	c, h := open(t)
	call(h, "POST", "/api/bugs", `{"code":"id-as-number","on":true}`)
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	if all := done(t, c); len(all) != 1 || all[0].AsExpected == nil || *all[0].AsExpected || all[0].State != "staff" {
		t.Fatalf("%+v", all)
	}
	call(h, "POST", "/api/clear", `{}`)
	if len(c.list()) != 0 || strings.Contains(call(h, "GET", "/api/bugs", "").Body.String(), `"on":true`) {
		t.Error("starting again kept something")
	}
}

func TestBadRequestsAreRefusedInOurWords(t *testing.T) {
	c, h := open(t)
	for _, x := range [][2]string{
		{"scenarios", `{"code":"x"}`}, {"scenarios", `{"code":"register","seed":-1}`}, {"bugs", `{"code":"x","on":true}`},
		{"invent", `{"n":0,"seed":1,"kind":"mixed"}`}, {"invent", `{"n":51,"seed":1,"kind":"mixed"}`}, {"invent", `{"n":1,"seed":1,"kind":"outreach"}`}, {"invent", `{"n":1,"seed":"1&n=9","kind":"mixed"}`},
		{"jobs", `{"kind":"outreach"}`}, {"jobs", `{"kind":"ZZTOP"}`}, {"jobs", `{"kind":"registration","given":["ZZTOP"]}`}, {"jobs", `{"kind":"registration","given":"` + strings.Repeat("Z", 81) + `"}`}, {"jobs", `[`},
	} {
		if w := call(h, "POST", "/api/"+x[0], x[1]); w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "ZZ") {
			t.Error(x, w.Code, w.Body)
		}
	}
	r := httptest.NewRequest("POST", "/api/clear", strings.NewReader("{}")) // as another website's form would send it
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, r); w.Code != http.StatusUnsupportedMediaType {
		t.Error(w.Code)
	}
	if w := call(h, "POST", "/api/jobs", `{"given":"`+strings.Repeat("Z", 20<<10)+`"}`); w.Code != http.StatusRequestEntityTooLarge {
		t.Error(w.Code)
	}
	if w := call(h, "GET", "/api/record?id=x", ""); w.Code != http.StatusNotFound {
		t.Error(w.Code)
	}
	if len(c.list()) != 0 {
		t.Error("a refused request left work behind")
	}
}

func TestEmptyPartsAreLeftOutOfTheRecord(t *testing.T) {
	raw, err := json.Marshal(maker{}.visit("vaccine", Form{}))
	if err != nil || strings.Contains(string(raw), `""`) || strings.Contains(string(raw), "null") || !strings.Contains(string(raw), "invented-by-harmattan") {
		t.Error(err, string(raw))
	}
}

func TestOldWorkIsForgotten(t *testing.T) {
	c := &Clinic{wake: make(chan struct{}, 1)}
	for range mostJobs + 5 {
		if err := c.add(&Job{}, m{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.jobs) != mostJobs {
		t.Error(len(c.jobs))
	}
}

func TestTheDemoExchangeTakesYourOwnRecords(t *testing.T) {
	c, _ := open(t)
	x := c.Exchange()
	if w := call(x, "GET", "/", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `data-demo="yes"`) || !strings.Contains(w.Body.String(), `href="../clinic/"`) {
		t.Error(w.Code, w.Body)
	}
	send := func(host, from, state string) int {
		r := httptest.NewRequest("POST", "http://"+host+"/fhir/Patient", strings.NewReader(`{"resourceType":"Patient","name":[{"family":"Okafor","given":["Ada"]}],"birthDate":"2026-02-01","address":[{"state":"`+state+`","district":"en-aninri"}]}`))
		if from != "" {
			r.Header.Set("Origin", from)
		}
		w := httptest.NewRecorder()
		x.ServeHTTP(w, r)
		return w.Code
	}
	if n := send("localhost:4880", "http://localhost:4880", "EN"); n != http.StatusCreated || c.exchange.Held() != 1 {
		t.Error(n, c.exchange.Held())
	}
	if n := send("localhost:4880", "", "KD"); n != http.StatusUnprocessableEntity {
		t.Error(n)
	}
	if n := send("localhost:4880", "https://evil.example", "EN"); n != http.StatusForbidden {
		t.Error("another website could fill it:", n)
	}
	if n := send("evil.example", "", "EN"); n != http.StatusForbidden {
		t.Error("it answers to any name:", n)
	}
}

func TestADayPlaysUntilPausedOrUnwatched(t *testing.T) {
	was := beat
	beat = 5 * time.Millisecond
	c, h := open(t)
	t.Cleanup(func() { c.Close(); time.Sleep(20 * time.Millisecond); beat = was })
	if time.Sleep(50 * time.Millisecond); len(c.list()) != 0 {
		t.Fatal("it began before anyone pressed Play")
	}
	call(h, "POST", "/api/day", `{"on":true}`)
	for range 1200 {
		if call(h, "GET", "/api/day", ""); len(c.list()) >= len(ordinary) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	call(h, "POST", "/api/day", `{"on":false}`)
	got := map[string]int{}
	for _, j := range done(t, c) {
		got[j.Answer]++
		if j.AsExpected != nil {
			t.Error("a day expects nothing:", j.Title)
		}
	}
	if got["accept"] < 5 || got["flag"] < 3 || got["reject"] < 2 || got["not_checked"] > 0 {
		t.Error(got)
	}
	n := len(c.list())
	if time.Sleep(60 * time.Millisecond); len(c.list()) != n {
		t.Error("it went on after a pause")
	}
	c.mu.Lock()
	c.playing, c.looked = true, time.Now().Add(-2*alone)
	c.mu.Unlock()
	time.Sleep(60 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.playing || len(c.jobs) != n {
		t.Error("it went on with nobody watching")
	}
}

func TestTheClinicKnowsWhatTheExchangeIsDoing(t *testing.T) {
	c, h := open(t)
	day := func() string { return call(h, "GET", "/api/day", "").Body.String() }
	if s := day(); !strings.Contains(s, `"fault":""`) || !strings.Contains(s, `"waiting":0`) {
		t.Error(s)
	}
	call(c.Exchange(), "POST", "/api/practice", `{"fault":"down","times":0}`)
	call(h, "POST", "/api/scenarios", `{"code":"`+ordinary[0]+`"}`)
	time.Sleep(300 * time.Millisecond)
	if s := day(); !strings.Contains(s, "The exchange is down") || !strings.Contains(s, `"waiting":1`) {
		t.Error("it stays down until switched off:", s)
	}
	call(c.Exchange(), "POST", "/api/practice", `{"fault":""}`)
	if all := done(t, c); len(all) != 1 || all[0].State != "sent" || c.exchange.Held() == 0 {
		t.Error("the record was not sent once it was back:", all)
	}
}

// The address, the links and the sign-in must all work from the folder the exchange is in.
func TestTheDemoExchangeSignsSoftwareIn(t *testing.T) {
	c, h := open(t)
	x := http.StripPrefix("/exchange", c.Exchange())
	ask := func(method, path, body, kind, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost:4880/exchange"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", kind)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		x.ServeHTTP(w, r)
		return w
	}
	const child, fhir = `{"resourceType":"Patient","name":[{"family":"Okafor","given":["Ada"]}],"birthDate":"2026-02-01"}`, "application/fhir+json"
	if w := ask("POST", "/fhir/Patient", child, fhir, ""); w.Code != http.StatusCreated || !strings.HasPrefix(w.Header().Get("Location"), "http://localhost:4880/exchange/fhir/Patient/") {
		t.Error(w.Code, w.Header())
	}
	ask("POST", "/api/practice", `{"signIn":true}`, "application/json", "")
	if w := ask("POST", "/fhir/Patient", child, fhir, ""); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "/exchange/auth/token") {
		t.Error(w.Code, w.Body)
	}
	var where struct {
		Token string `json:"token_endpoint"`
	}
	if w := ask("GET", "/fhir/.well-known/smart-configuration", "", "", ""); json.Unmarshal(w.Body.Bytes(), &where) != nil || where.Token != "http://localhost:4880/exchange/auth/token" {
		t.Error(w.Code, w.Body)
	}
	var got struct {
		Token string `json:"access_token"`
	}
	w := ask("POST", "/auth/token", "grant_type=client_credentials&client_id=practice-app&client_secret=practice-only", "application/x-www-form-urlencoded", "")
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Token == "" {
		t.Fatal(w.Code, w.Body)
	}
	if w := ask("POST", "/fhir/Patient", child, fhir, got.Token); w.Code != http.StatusCreated {
		t.Error(w.Code, w.Body)
	}
	// The clinic signs in too, so nothing is lost when someone switches it on.
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	if all := done(t, c); len(all) != 1 || all[0].State != "sent" {
		t.Error(all)
	}
}

// With a test system behind the exchange, the clinic's records reach that system, and its answers come back.
func TestTheClinicSendsToATestSystem(t *testing.T) {
	var got []string
	refuse := false
	system := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		if w.Header().Set("Content-Type", "application/fhir+json"); refuse {
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
		_, _ = io.WriteString(w, `{"resourceType":"Bundle","type":"transaction-response"}`)
	}))
	defer system.Close()
	at, _ := url.Parse(system.URL + "/base")
	one, _ := open(t)
	c, err := Open(context.Background(), "test", one.engine, web.DemoMenu, at, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	h := c.Page(nil)
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	if all := done(t, c); len(all) != 1 || all[0].State != "sent" || all[0].AsExpected != nil || !slices.Equal(got, []string{"POST /base"}) {
		t.Error(all, got)
	}
	if page := call(h, "GET", "/", "").Body.String(); strings.Contains(page, "nothing leaves") || !strings.Contains(page, "go on to your test system, "+system.URL) {
		t.Error("the page does not say where records go")
	}
	refuse = true
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	if all := done(t, c); all[0].State != "staff" && all[1].State != "staff" {
		t.Error(all)
	}
}
