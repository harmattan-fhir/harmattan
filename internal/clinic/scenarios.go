package clinic

import "time"

// Expect is what must come of a scenario, written down before it is played.
type Expect struct {
	State  string `json:"state"`
	Answer string `json:"answer"`
	Rule   string `json:"rule,omitempty"`  // a rule that must speak; the start of its code is enough
	Kept   int    `json:"kept,omitempty"`  // how many records the exchange must then hold more
	Tries  int    `json:"tries,omitempty"` // the fewest times it must be sent, which shows that the fault happened
}

// fault is what goes wrong at the exchange, and for how many requests.
type fault struct {
	Code  string `json:"fault"`
	Times int    `json:"times"`
}

// scenario is one thing that can happen. change gives what is typed differently from an ordinary patient.
type scenario struct {
	Code   string `json:"code"`
	Title  string `json:"title"`
	kind   string
	change func(*Form)
	bugs   []string // mistakes switched on for this one only
	fault  *fault
	day    bool // it came while the day plays, so a pause stops it
	expect Expect
}

type group struct {
	Group string     `json:"group"`
	All   []scenario `json:"all"`
}

func sent(answer, rule string) Expect { return Expect{State: "sent", Answer: answer, Rule: rule} }
func staff(rule string) Expect        { return Expect{State: "staff", Answer: "reject", Rule: rule} }
func kept(n int) Expect               { return Expect{State: "sent", Answer: "accept", Kept: n} }
func again(n, tries int) Expect {
	return Expect{State: "sent", Answer: "accept", Kept: n, Tries: tries}
}

// day counts from today in Lagos.
func day(n int) string {
	return time.Now().In(lagos).AddDate(0, 0, n).Format(time.DateOnly)
}

var lagos = time.FixedZone("WAT", 3600)

func stock(f *Form)   { f.Lot, f.Expiry = "INVENTED-1", day(400) }
func newborn(f *Form) { f.Given, f.Family, f.NIN, f.BirthDate = "", "", "", day(-3) }

// scenarios is what can happen at the clinic, and demo --check plays all of it. The page offers the first three groups:
// it has switches for the bugs, and the exchange's own page breaks the exchange.
const offered = 3

var scenarios = []group{
	{"Registering people", []scenario{
		{Code: "register", Title: "An ordinary child is registered", kind: "registration", expect: sent("accept", "")},
		{Code: "newborn", Title: "A baby three days old has no name and no ID", kind: "registration", change: newborn, expect: sent("flag", "NG-NAME")},
		{Code: "one-name", Title: "Someone uses a single name", kind: "registration", change: func(f *Form) { f.Family = "" }, expect: sent("flag", "NG-NAME-002")},
		{Code: "twice", Title: "One person is registered twice, with the names swapped", kind: "twice", expect: sent("flag", "NG-NAME-004")},
		{Code: "short-id", Title: "A digit is missing from the national ID", kind: "registration", change: func(f *Form) { f.NIN = "1234567890" }, expect: staff("NG-ID-001")},
		{Code: "look-up", Title: "The clinic asks the exchange who it already knows", kind: "lookup", expect: Expect{State: "found", Answer: "accept"}},
	}},
	{"Care", []scenario{
		{Code: "vaccine", Title: "A vaccine dose is given", kind: "vaccine", change: stock, expect: sent("accept", "")},
		{Code: "old-card", Title: "A dose is copied from a paper card with no lot number", kind: "vaccine", expect: sent("flag", "NG-VAX-005")},
		{Code: "expired", Title: "A dose comes from an expired batch", kind: "vaccine", change: func(f *Form) { stock(f); f.Expiry = day(-30) }, expect: staff("NG-VAX-002")},
		{Code: "medicine", Title: "A medicine is prescribed and handed over", kind: "medicine", change: stock, expect: sent("accept", "")},
		{Code: "barcode", Title: "A medicine barcode is mistyped", kind: "medicine", change: func(f *Form) { stock(f); f.barcode = "09520000000005" }, expect: staff("NG-MED-001")},
		{Code: "blood-test", Title: "A blood test comes back", kind: "lab", expect: sent("flag", "FHIR-012")},
		{Code: "newborn-test", Title: "A blood test comes back for the baby with no name", kind: "lab", change: newborn, expect: sent("flag", "NG-NAME")},
		{Code: "test-code", Title: "A blood test has a mistyped code", kind: "lab", change: func(f *Form) { f.loinc = "781-7" }, expect: sent("flag", "NG-LAB-002")},
		{Code: "referral", Title: "A child is referred to a hospital", kind: "referral", expect: sent("accept", "")},
	}},
	{"Office work", []scenario{
		{Code: "claim", Title: "An insurance claim goes to the HMO", kind: "claim", expect: sent("accept", "")},
		{Code: "outreach", Title: "An outreach team uploads 20 vaccinated children at once", kind: "outreach", expect: kept(40)},
	}},
	{"The software has a bug", []scenario{
		{Code: "bug-id", Title: "It keeps the national ID as a number", kind: "registration", bugs: []string{"id-as-number"}, expect: staff("NG-ID-001")},
		{Code: "bug-state", Title: "It sends the wrong state", kind: "registration", bugs: []string{"wrong-state"}, expect: staff("NG-PLACE-002")},
		{Code: "bug-date", Title: "It writes dates day first", kind: "registration", bugs: []string{"day-first"}, expect: staff("FHIR-004")},
		{Code: "bug-birth", Title: "It dates a dose before the birth", kind: "vaccine", change: stock, bugs: []string{"two-days-early"}, expect: staff("NG-VAX-004")},
		{Code: "bug-mixed", Title: "It gives one patient's medicine to another", kind: "medicine", change: stock, bugs: []string{"mixed-patients"}, expect: staff("NG-MED-006")},
		{Code: "bug-sum", Title: "It adds up a claim wrongly", kind: "claim", bugs: []string{"wrong-sum"}, expect: sent("flag", "NG-INS-004")},
	}},
	{"The exchange has a bad day", []scenario{
		{Code: "down", Title: "It is down, then comes back", kind: "vaccine", change: stock, fault: &fault{"down", 2}, expect: again(2, 3)},
		{Code: "busy", Title: "It is too busy to answer", kind: "vaccine", change: stock, fault: &fault{"busy", 1}, expect: again(2, 2)},
		{Code: "cut", Title: "The line drops before anything is saved", kind: "vaccine", change: stock, fault: &fault{"cut", 1}, expect: again(2, 2)},
		{Code: "lost", Title: "It saves the visit, but the answer is lost", kind: "vaccine", change: stock, fault: &fault{"lost-answer", 1}, expect: again(2, 2)},
		{Code: "copy", Title: "The answer is lost, and the clinic forgets to ask for one copy", kind: "vaccine", change: stock, fault: &fault{"lost-answer", 1}, bugs: []string{"no-guard"}, expect: again(4, 2)},
	}},
}

// bug is a mistake that real clinic software makes.
type bug struct {
	Code string `json:"code"`
	What string `json:"what"`
	On   bool   `json:"on"`
}

var mistakes = []bug{
	{Code: "id-as-number", What: "Keeps the national ID as a number, so leading zeros vanish"},
	{Code: "wrong-state", What: "The place list is out of step, so an area goes out under the wrong state"},
	{Code: "day-first", What: "Writes dates day first, as on paper"},
	{Code: "two-days-early", What: "Counts the day of a dose from the wrong end, so it lands before the birth"},
	{Code: "mixed-patients", What: "Hands one patient's medicine to the patient seen before them"},
	{Code: "wrong-sum", What: "Adds up a claim wrongly"},
	{Code: "no-guard", What: "Sends again after a lost answer without asking for one copy"},
}
