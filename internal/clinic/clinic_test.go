package clinic

import (
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/harmattan-fhir/harmattan/internal/engine"
	"github.com/harmattan-fhir/harmattan/internal/patients"
	"github.com/harmattan-fhir/harmattan/internal/practice"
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
	want := len(patients.Situations()) + 30
	for _, g := range scenarios {
		want += len(g.All)
	}
	if err != nil || len(all) != want {
		t.Fatal(err, len(all), "and not", want)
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
	all := done(t, c)
	if len(all) != n {
		t.Fatal(len(all), "results for", n, "scenarios")
	}
	for _, j := range all {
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
		c.jobs[len(c.jobs)-1].State = "sent"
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
	if n := send("localhost:4880", "http://localhost:4880", "EN"); n != http.StatusCreated || c.exchange.Held("") != 1 {
		t.Error(n, c.exchange.Held(""))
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

func TestAPauseStopsAPatientWhoIsWaiting(t *testing.T) {
	was := beat
	beat = 5 * time.Millisecond
	c, h := open(t)
	t.Cleanup(func() { c.Close(); time.Sleep(20 * time.Millisecond); beat = was })
	call(c.Exchange(), "POST", "/api/practice", `{"fault":"down","times":0}`)
	call(h, "POST", "/api/day", `{"on":true}`)
	waits := func() bool {
		return slices.ContainsFunc(c.list(), func(j Job) bool { return j.State == "waiting" && j.Tries > 0 })
	}
	for range 400 {
		if waits() {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !waits() {
		t.Fatal("nobody waited")
	}
	call(h, "POST", "/api/day", `{"on":false}`)
	call(c.Exchange(), "POST", "/api/practice", `{"fault":""}`)
	if done(t, c); c.exchange.Held("") != 0 {
		t.Error("a patient arrived after the pause")
	}
}

// Once the page is told the day is paused, nothing more may go out, even what was already being checked.
func TestNothingLeavesAfterAPause(t *testing.T) {
	was := beat
	beat = 5 * time.Millisecond
	var paused atomic.Bool
	var late atomic.Int32
	system := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if paused.Load() {
			late.Add(1)
		}
		_, _ = io.WriteString(w, `{"resourceType":"Bundle","type":"transaction-response"}`)
	}))
	defer system.Close()
	c, h := front(t, system.URL)
	t.Cleanup(func() { c.Close(); time.Sleep(20 * time.Millisecond); beat = was })
	for range 25 {
		paused.Store(false)
		call(h, "POST", "/api/day", `{"on":true}`)
		time.Sleep(time.Duration(20+rand.IntN(25)) * time.Millisecond)
		call(h, "POST", "/api/day", `{"on":false}`)
		paused.Store(true)
		time.Sleep(25 * time.Millisecond)
	}
	if n := late.Load(); n > 0 {
		t.Error(n, "went out after a pause")
	}
}

// A system that never answers must not hold up the page either.
func TestAPauseDoesNotWaitForASlowSystem(t *testing.T) {
	stop := make(chan struct{})
	system := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer system.Close()
	defer close(stop)
	c, h := front(t, system.URL)
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	time.Sleep(200 * time.Millisecond)
	from := time.Now()
	call(h, "POST", "/api/clear", `{}`)
	if took := time.Since(from); took > 5*time.Second || len(c.list()) != 0 {
		t.Error("it took", took)
	}
}

func TestARecordThatIsNeverTakenLetsOthersPast(t *testing.T) {
	first := ""
	system := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if first == "" {
			first = string(raw)
		}
		if first == string(raw) {
			panic(http.ErrAbortHandler)
		}
		_, _ = io.WriteString(w, `{"resourceType":"Bundle","type":"transaction-response"}`)
	}))
	defer system.Close()
	c, h := front(t, system.URL)
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	call(h, "POST", "/api/scenarios", `{"code":"register","seed":99}`)
	for range 400 {
		if c.list()[0].State == "sent" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if all := c.list(); all[0].State != "sent" || all[1].State != "waiting" {
		t.Error(all[0].State, all[1].State)
	}
	if c.rest(1) >= c.rest(4) {
		t.Error("the waits do not grow")
	}
}

// A full exchange stays full until it is reset, so trying again for ever would stop the clinic.
func TestAFullExchangeIsSaid(t *testing.T) {
	full := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInsufficientStorage) }))
	defer full.Close()
	c, h := front(t, full.URL)
	c.mu.Lock()
	c.playing, c.looked = true, time.Now()
	c.mu.Unlock()
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	all := done(t, c)
	if last := all[len(all)-1]; last.State != "staff" || len(last.Reasons) == 0 || !strings.Contains(last.Reasons[len(last.Reasons)-1].Text, "full") {
		t.Error(last)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.playing {
		t.Error("the day went on with nowhere to send")
	}
}

// The person named one system as a test system. Another one must never be sent a patient.
func TestTheClinicSendsToNoOtherSystem(t *testing.T) {
	other := make(chan string, 9)
	second := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { other <- r.Method }))
	defer second.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL, http.StatusTemporaryRedirect)
	}))
	defer first.Close()
	c, h := front(t, first.URL)
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	if all := done(t, c); all[0].State != "staff" || len(other) > 0 {
		t.Error(all, len(other))
	}
}

func front(t *testing.T, address string) (*Clinic, http.Handler) {
	t.Helper()
	at, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	one, _ := open(t)
	c, err := Open(context.Background(), "test", one.engine, web.DemoMenu, at, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, c.Page(nil)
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
	if all := done(t, c); len(all) != 1 || all[0].State != "sent" || c.exchange.Held("") == 0 {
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

// One record a system cannot take must not hold up the others behind it.
func TestOneBadRecordDoesNotStopTheClinic(t *testing.T) {
	n := 0
	system := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n++; n <= patience {
			w.WriteHeader(http.StatusInternalServerError)
		}
		_, _ = io.WriteString(w, `{"resourceType":"Bundle","type":"transaction-response"}`)
	}))
	defer system.Close()
	c, h := front(t, system.URL)
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	call(h, "POST", "/api/scenarios", `{"code":"register"}`)
	all := done(t, c)
	if first := all[1]; first.State != "staff" || first.Tries != patience || !strings.Contains(first.Reasons[len(first.Reasons)-1].Text, "failed") {
		t.Error(first.State, first.Tries, first.Reasons)
	}
	if all[0].State != "sent" {
		t.Error("the next one never went:", all[0].State)
	}
}

// If the fault never happens, the scenario about it has shown nothing.
func TestAFaultMustReallyHappen(t *testing.T) {
	seen := 0
	for _, g := range scenarios {
		for _, s := range g.All {
			if s.fault == nil {
				continue
			}
			seen++
			n := s.expect.Kept
			j := Job{State: s.expect.State, Answer: s.expect.Answer, Kept: &n, Tries: 1, expect: &s.expect}
			if j.judge(); *j.AsExpected {
				t.Error(s.Code, "passes when nothing went wrong")
			}
		}
	}
	if seen < 5 {
		t.Error(seen)
	}
}

func TestClearLeavesNothingBehind(t *testing.T) {
	c, h := open(t)
	for range 25 {
		call(h, "POST", "/api/scenarios", `{"code":"register"}`)
		time.Sleep(time.Duration(rand.IntN(30)) * time.Millisecond)
		call(h, "POST", "/api/clear", `{}`)
		if time.Sleep(20 * time.Millisecond); c.exchange.Held("") != 0 || len(c.list()) != 0 {
			t.Fatal("something arrived after a clear")
		}
	}
}

func TestWorkStillToBeSentIsNeverForgotten(t *testing.T) {
	c, _ := open(t)
	c.Close() // so nothing moves
	time.Sleep(50 * time.Millisecond)
	c.mu.Lock()
	c.jobs = nil
	for range mostJobs {
		c.jobs = append(c.jobs, &Job{State: "waiting"})
	}
	c.mu.Unlock()
	if err := c.add(&Job{}, m{}); err == nil || len(c.list()) != mostJobs {
		t.Error(err, len(c.list()))
	}
	c.mu.Lock()
	c.jobs[3].State = "sent"
	c.mu.Unlock()
	if err := c.add(&Job{}, m{}); err != nil || len(c.list()) != mostJobs {
		t.Error(err, len(c.list()))
	}
}

// What the person's own app sends must not change what a clinic scenario is said to have kept.
func TestAnotherSenderIsNotCounted(t *testing.T) {
	c, _ := open(t)
	before := c.exchange.Held("clinic")
	r := httptest.NewRequest("POST", "http://localhost/fhir/Patient", strings.NewReader(`{"resourceType":"Patient","name":[{"family":"Okafor"}]}`))
	r.Header.Set("Content-Type", "application/fhir+json")
	w := httptest.NewRecorder()
	c.exchange.Page().ServeHTTP(w, r)
	if w.Code != http.StatusCreated || c.exchange.Held("app") != 1 || c.exchange.Held("clinic") != before {
		t.Error(w.Code, c.exchange.Held("app"), c.exchange.Held("clinic"))
	}
}

// When the line breaks while the clinic signs in, the visit waits. It is not handed to staff as refused.
func TestABrokenSignInIsTriedAgain(t *testing.T) {
	for name, broken := range map[string]func(http.ResponseWriter){
		"no answer": func(http.ResponseWriter) { panic(http.ErrAbortHandler) },
		"too busy":  func(w http.ResponseWriter) { w.WriteHeader(http.StatusServiceUnavailable) },
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/auth/token" {
				broken(w)
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
		}))
		c := &Clinic{address: s.URL, client: s.Client()}
		res, err := c.send(t.Context(), http.MethodPost, "/fhir", []byte("{}"))
		if err == nil && res.status != http.StatusServiceUnavailable {
			t.Error(name, res.status, err)
		}
		s.Close()
	}
}

// What one job saves is never counted for another, and a record saved after the clinic stopped waiting still counts.
func TestEachJobCountsItsOwnRecords(t *testing.T) {
	c, _ := open(t)
	send := func(n int) {
		for range n {
			r := httptest.NewRequest("POST", "http://localhost/fhir/Patient", strings.NewReader(`{"resourceType":"Patient","name":[{"family":"Okafor"}]}`))
			r.Header.Set("Content-Type", "application/fhir+json")
			r.Header.Set(practice.From, "clinic")
			w := httptest.NewRecorder()
			c.exchange.Page().ServeHTTP(w, r)
			if w.Code != http.StatusCreated {
				t.Fatal(w.Code, w.Body)
			}
		}
	}
	a, b := &Job{ID: "a", State: "sent"}, &Job{ID: "b", State: "sent"}
	c.mu.Lock()
	c.jobs = []*Job{a, b}
	c.mu.Unlock()
	c.sending.Lock()
	defer c.sending.Unlock()
	c.tally(a)
	send(1)
	c.tally(a)
	send(1) // late, from the same try
	c.tally(b)
	send(3)
	c.tally(b)
	c.tally(a)
	send(2)
	c.tally(a)
	if a.kept != 4 || b.kept != 3 {
		t.Error(a.kept, b.kept)
	}
}
