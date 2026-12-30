<!-- Made from the files in api/. Change those, then run: go test ./internal/apidoc -update -->
# API

Harmattan has three small HTTP services. Each has an OpenAPI 3.1 contract, which you can load into Postman, Insomnia or a code generator. While `harmattan serve` or `harmattan receive` runs, the same pages are at `/api.html` and `/openapi.json`.

- [Harmattan checker](#harmattan-checker): Check health records against FHIR R4 and real Nigerian situations. Contract: [`api/practice.json`](../api/practice.json)
- [Harmattan receive](#harmattan-receive): A practice exchange for software that sends records. Contract: [`api/receive.json`](../api/receive.json)
- [Harmattan live](#harmattan-live): Check records as they pass between systems. Contract: [`api/live.json`](../api/live.json)

To use Harmattan from Go without HTTP, see [the library](library.md). For AI agents, see [AI agents](agents.md).

**What stays the same:** `schemaVersion` goes up when a field is removed or changes meaning. New fields can appear at any time, so ignore ones you don't know.

## Harmattan checker
Address: `http://localhost:4880`

Started with `harmattan serve`. It answers localhost only, needs no sign-in, and saves no record. Use invented patients only.

Times are in Nigerian time. An answer is a practice check, not a government certificate.

On a shared install (`harmattan serve --shared`), every call also needs a name and password, sent as HTTP Basic, and answers 401 without them. See `docs/shared.md`.

### Read this document as a page
`GET /api.html`

| Status | Gives | Meaning |
|---|---|---|
| 200 | text/html | The page. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |

### Check records
`POST /api/check`

Send one record, a Bundle, or many records one after another. Up to 20 MB or 20,000 records, or 5 MB and 5,000 on a shared install.

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `asOf` | query, date | sometimes | Check as if today were this day. Leave out for today. |

Send: Record as application/json

```bash
curl -s 'http://localhost:4880/api/check' -H 'Content-Type: application/json' -d '{"resourceType":"Patient","name":[{"family":"Okafor"}],"birthDate":"2026-12-24"}'
```

| Status | Gives | Meaning |
|---|---|---|
| 200 | CheckedReport | The report. A rejected record is still 200: read the answers. |
| 400 | Error | It could not be read. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |
| 413 | Error | Over 20 MB, or 5 MB on a shared install. |
| 415 | Error | Not application/json. |
| 500 | Error | A shared install could not write its history, or Harmattan broke, so no answer is given. |
| 503 | Error | Too many checks at once. Try again after the time in Retry-After. |

### See the usage counts
`GET /api/counts`

Everything kept, which stays on this machine. Empty in a container.

| Status | Gives | Meaning |
|---|---|---|
| 200 | Counts | The counts. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |
| 500 | Error | They cannot be read. |

### Clear the usage counts
`DELETE /api/counts`

| Status | Gives | Meaning |
|---|---|---|
| 204 |  | Cleared. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |
| 500 | Error | They cannot be cleared. |

### See your team and who did what
`GET /api/history`

Only on a shared install, and only for a manager. The people who may sign in, and the last 500 things done, newest first. Rule codes and totals; nothing from a record.

| Status | Gives | Meaning |
|---|---|---|
| 200 | History | What was done. |
| 403 | Error | The page was opened under another name, or you are not a manager. |
| 404 | Error | This is not a shared install. |
| 500 | Error | It cannot be read. |

### Invent ordinary children
`GET /api/patients`

Each has a first vaccine dose. The same seed gives the same children.

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `n` | query, integer | sometimes | How many. 10 if left out. |
| `seed` | query, integer | sometimes | Any whole number. 1 if left out. |

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | A Bundle. |
| 400 | Error | A number is out of range. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |

### Read another kind of file
`POST /api/read`

Turns a FHIR XML file, or a patient or vaccine register in CSV or Excel, into FHIR JSON that you can look at and check. A mistake in the file stays in the record. Up to 20 MB, or 5 MB on a shared install.

Send: binary as application/octet-stream

| Status | Gives | Meaning |
|---|---|---|
| 200 | object | The FHIR JSON, as one text: one record, a Bundle, or many one after another. |
| 400 | Error | It is a kind of file Harmattan does not read, or it is damaged. The error says what to do. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |
| 413 | Error | Over 20 MB, or 5 MB on a shared install. |
| 415 | Error | Not application/octet-stream. |
| 500 | Error | A shared install could not write its history, or Harmattan broke, so no answer is given. |
| 503 | Error | Too many checks at once. Try again after the time in Retry-After. |

### List the rules in use
`GET /api/rules`

Save this, and `harmattan rules --compare` shows what changed later.

| Status | Gives | Meaning |
|---|---|---|
| 200 | Rules | The rules. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |

### Explain one rule
`GET /api/rules/{code}`

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `code` | path, string | always | The rule's code, in any letter case. |

| Status | Gives | Meaning |
|---|---|---|
| 200 | Rule | The rule. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |
| 404 | Error | No such rule. |

### Get an invented example for a rule
`GET /api/rules/{code}/example`

A place to start when writing up a rule that looks wrong. When no situation shows the rule, it is an ordinary child.

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `code` | path, string | always | The rule's code, in any letter case. |

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | The example. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |
| 404 | Error | No such rule. |

### List the built-in situations
`GET /api/situations`

Invented patients, and the answer each should get when checked with its own asOf.

| Status | Gives | Meaning |
|---|---|---|
| 200 | list of Situation | Every situation. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |

### Write up a rule that looks wrong
`POST /api/wrong-rule`

Gives Markdown for you to read and share yourself. Nothing is sent. The example must be marked as invented, and is refused if it still looks like a real person.

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `asOf` | query, date | sometimes | Check as if today were this day. Leave out for today. |

Send: WrongRule as application/json

| Status | Gives | Meaning |
|---|---|---|
| 200 | WriteUp | The write-up. |
| 400 | Error | Something is missing, or may be about a real person. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |
| 413 | Error | Over 128 KB. |
| 415 | Error | Not application/json. |

### Get this document as OpenAPI 3.1
`GET /openapi.json`

| Status | Gives | Meaning |
|---|---|---|
| 200 | object | The document. |
| 403 | Error | The page was opened under another name. It only answers as localhost. |

### Shapes
**Answer.** One of accept, flag, reject, not_checked. accept and flag are usable. not_checked is never a pass.

**Cause.** One rule and the records it spoke about.

| Field | Kind | There | What it is |
|---|---|---|---|
| `answer` | Answer | always |  |
| `code` | string | always | Such as NG-PLACE-002. |
| `count` | integer | always | How many times it spoke. |
| `date` | date | always | When the rule last changed. |
| `fix` | string | always |  |
| `from` | string | sometimes | The programme or state pack that set this rule. Left out for Harmattan's own. |
| `review` | string | always | One of awaiting_clinician, not_needed, reviewed. |
| `reviewedBy` | string | sometimes | The clinician, their role and the date. |
| `seen` | list of string | always | Up to five places. |
| `source` | string | always |  |
| `title` | string | always |  |
| `why` | string | always |  |

**CheckedReport.** A report, and whether every record said it was invented.

| Field | Kind | There | What it is |
|---|---|---|---|
| `asOf` | string | always | The day the records were checked against. It can be empty. |
| `causes` | list of Cause | always | Worst first. |
| `invented` | boolean | always | True when every record is marked as invented. |
| `lines` | object | always | For each rule code, the lines of the text you sent that it points at. Positions only, never values. |
| `near` | list of object | always | For each result, the lines its own findings point at, by rule code. Positions only, never values. |
| `notice` | string | always |  |
| `pack` | string | always | Every rule pack in use, with versions. |
| `results` | list of Result | always |  |
| `rulesId` | string | always | Changes when any rule or list changes. |
| `schemaVersion` | 1 | always |  |
| `standard` | string | always |  |
| `starts` | list of integer | always | For each result, the line of the text you sent that its record starts on. |
| `tool` | string | always |  |
| `totals` | Totals | always |  |
| `warning` | string | sometimes | Only there when the records may be about real people. It is a guess and can miss some. |

**Counts.** How Harmattan was used on this machine. Nothing here comes from a record.

| Field | Kind | There | What it is |
|---|---|---|---|
| `off` | boolean | always | True when counting is off. |
| `records` | Tally | always |  |
| `rules` | object | always | By rule, then answer. |
| `runs` | Tally | always |  |
| `schemaVersion` | 1 | always |  |
| `since` | date | sometimes | The day counting began. |
| `time` | Tally | always |  |
| `versions` | Tally | always |  |

**Error.** What went wrong, in plain words.

| Field | Kind | There | What it is |
|---|---|---|---|
| `error` | string | always |  |

**Event.** One thing somebody did.

| Field | Kind | There | What it is |
|---|---|---|---|
| `at` | string | always | UTC time. |
| `did` | string | always |  |
| `records` | object | sometimes | How many records got each answer. |
| `role` | string | sometimes |  |
| `rules` | object | sometimes | How often each rule spoke. |
| `rulesId` | string | sometimes |  |
| `to` | string | sometimes | The user a change was about. |
| `who` | string | always |  |

**Finding.** One rule that spoke about one record. It never repeats what the record says.

| Field | Kind | There | What it is |
|---|---|---|---|
| `answer` | Answer | always |  |
| `code` | string | always | Such as NG-PLACE-002. |
| `date` | date | always | When the rule last changed. |
| `detail` | string | sometimes |  |
| `fix` | string | always |  |
| `from` | string | sometimes | The programme or state pack that set this rule. Left out for Harmattan's own. |
| `review` | string | always | One of awaiting_clinician, not_needed, reviewed. |
| `reviewedBy` | string | sometimes | The clinician, their role and the date. |
| `source` | string | always |  |
| `title` | string | always |  |
| `where` | string | always | The part of the record. |
| `why` | string | always |  |

**History.** The team, and what was done on a shared install.

| Field | Kind | There | What it is |
|---|---|---|---|
| `events` | list of Event | always |  |
| `people` | list of Member | always | Everyone who may sign in. |
| `unreadable` | integer | always | Damaged lines left out. |
| `you` | Member | always |  |

**Member.** A person who may sign in. Never their password.

| Field | Kind | There | What it is |
|---|---|---|---|
| `added` | string | sometimes | UTC time. |
| `name` | string | always |  |
| `role` | string | always | One of checker, manager. |

**Record.** A FHIR R4 record, or a Bundle of them.

| Field | Kind | There | What it is |
|---|---|---|---|
| `resourceType` | string | always |  |

**Report.** The whole outcome.

| Field | Kind | There | What it is |
|---|---|---|---|
| `asOf` | string | always | The day the records were checked against. It can be empty. |
| `causes` | list of Cause | always | Worst first. |
| `notice` | string | always |  |
| `pack` | string | always | Every rule pack in use, with versions. |
| `results` | list of Result | always |  |
| `rulesId` | string | always | Changes when any rule or list changes. |
| `schemaVersion` | 1 | always |  |
| `standard` | string | always |  |
| `tool` | string | always |  |
| `totals` | Totals | always |  |
| `warning` | string | sometimes | Only there when the records may be about real people. It is a guess and can miss some. |

**Result.** The answer for one record.

| Field | Kind | There | What it is |
|---|---|---|---|
| `answer` | Answer | always |  |
| `findings` | list of Finding | always |  |
| `guide` | string | sometimes | The national profile the record names, when Harmattan holds it. |
| `kind` | string | always | Such as Patient. Empty when the record does not say. |
| `record` | string | always | The file, and the place in it. |
| `unseen` | list of string | sometimes | Rules that could not look, because what they need was not in the file. |

**Rule.** One check, in plain words.

| Field | Kind | There | What it is |
|---|---|---|---|
| `answer` | Answer | always |  |
| `code` | string | always | Such as NG-PLACE-002. |
| `date` | date | always | When the rule last changed. |
| `fix` | string | always |  |
| `from` | string | sometimes | The programme or state pack that set this rule. Left out for Harmattan's own. |
| `review` | string | always | One of awaiting_clinician, not_needed, reviewed. |
| `reviewedBy` | string | sometimes | The clinician, their role and the date. |
| `source` | string | always |  |
| `title` | string | always |  |
| `why` | string | always |  |

**Rules.** Every rule in use.

| Field | Kind | There | What it is |
|---|---|---|---|
| `packs` | string | always |  |
| `rules` | list of Rule | always |  |
| `rulesId` | string | always |  |
| `schemaVersion` | 1 | always |  |

**Situation.** One real-life case, with invented patients.

| Field | Kind | There | What it is |
|---|---|---|---|
| `area` | string | always | One of patients, vaccines, medicines, insurance, codes. The part of care it is about. |
| `asOf` | date | always |  |
| `code` | string | always |  |
| `expect` | Answer | always |  |
| `record` | Record | always |  |
| `title` | string | always |  |

**Tally.** A name and how many times.

**Totals.** Records by answer.

| Field | Kind | There | What it is |
|---|---|---|---|
| `accept` | integer | always |  |
| `flag` | integer | always |  |
| `notChecked` | integer | always |  |
| `reject` | integer | always |  |

**WriteUp.** The report, ready to share.

| Field | Kind | There | What it is |
|---|---|---|---|
| `form` | string | sometimes | The GitHub form to post it on. Left out when a rule pack set the rule, because its publisher should hear instead. |
| `got` | Answer | always |  |
| `spoke` | boolean | always | Whether the rule spoke about the example. |
| `text` | string | always | Markdown. |
| `title` | string | always |  |

**WrongRule.** What you think is wrong.

| Field | Kind | There | What it is |
|---|---|---|---|
| `because` | string | always | Why, in a sentence or two. Leave out real names, numbers and places. |
| `code` | string | always | The rule. |
| `example` | Record | always |  |
| `expect` | string | always | One of accept, flag, reject. What the answer should be. |


## Harmattan receive
Address: `http://localhost:4895`

Started with `harmattan receive` or `harmattan practice`. Point your test software at `/fhir`. Use `/api/test` to run the typed situations from a script, and `/api/practice` to break the exchange on purpose.

For each task: start it, send the records from your software, then say it is done. Everything is forgotten when it stops. `/api` answers localhost only. `/fhir` asks for sign-in only when you switch that on, and holds invented patients only.

While a fault is on, `/fhir` may also answer 429, 503 or 422, or drop the line.

### Read this document as a page
`GET /api.html`

| Status | Gives | Meaning |
|---|---|---|
| 200 | text/html | The page. |
| 403 | Error | The page was opened under another name. |

### See the switches and the log
`GET /api/practice`

| Status | Gives | Meaning |
|---|---|---|
| 200 | Practice | How things stand. |
| 403 | Error | The page was opened under another name. |

### Break something, or put it right
`POST /api/practice`

Send: Change as application/json

```bash
curl -s 'http://localhost:4895/api/practice' -H 'Content-Type: application/json' -d '{"fault":"lost-answer","times":1}'
```

| Status | Gives | Meaning |
|---|---|---|
| 200 | Practice | How things stand. |
| 400 | Error | It could not be used, and nothing changed. |
| 403 | Error | The page was opened under another name. |
| 415 | Error | Not application/json. |

### Forget everything
`POST /api/practice/reset`

Empties the records, log, tokens, faults and results. The facility list comes back.

Send: object as application/json

```bash
curl -s 'http://localhost:4895/api/practice/reset' -H 'Content-Type: application/json' -d '{}'
```

| Status | Gives | Meaning |
|---|---|---|
| 200 | Practice | How things stand. |
| 403 | Error | The page was opened under another name. |
| 415 | Error | Not application/json. |

### See the tasks and results
`GET /api/test`

| Status | Gives | Meaning |
|---|---|---|
| 200 | State | The run so far. |
| 403 | Error | The page was opened under another name. |

### Finish the situation
`POST /api/test/done`

Send: Done as application/json

```bash
curl -s 'http://localhost:4895/api/test/done' -H 'Content-Type: application/json' -d '{"stopped":false}'
```

| Status | Gives | Meaning |
|---|---|---|
| 200 | State | The run so far. |
| 400 | Error | Nothing was started. |
| 403 | Error | The page was opened under another name. |
| 415 | Error | Not application/json. |

### Start a situation
`POST /api/test/start`

Send: Start as application/json

```bash
curl -s 'http://localhost:4895/api/test/start' -H 'Content-Type: application/json' -d '{"code":"unnamed-baby"}'
```

| Status | Gives | Meaning |
|---|---|---|
| 200 | State | The run so far. |
| 400 | Error | No such situation. |
| 403 | Error | The page was opened under another name. |
| 415 | Error | Not application/json. |

### Get a practice token
`POST /auth/token`

Send `grant_type=client_credentials` with the practice client `practice-app` and its public secret `practice-only`, or with a signed request as SMART Backend Services asks.

Send: object as application/x-www-form-urlencoded

| Status | Gives | Meaning |
|---|---|---|
| 200 | Token | A token for 5 minutes. |
| 400 | TokenError | It could not be read. |
| 401 | TokenError | The client could not be trusted. |

### Send a Bundle
`POST /fhir`

A transaction is kept whole or not at all. In a batch, each record stands alone. Up to 5 MB.

Send: Record as application/fhir+json

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | A transaction-response or batch-response Bundle. |
| 400 | OperationOutcome | It could not be used. |
| 401 | OperationOutcome | Sign-in is on, and the token is missing or old. |
| 403 | OperationOutcome | The name, or the website that asked, is not on this machine or your private network. Start it with --page-host to allow one. |
| 412 | OperationOutcome | It was made from an old version, or its condition is unclear. |
| 413 | OperationOutcome | Over 5 MB. |
| 415 | OperationOutcome | XML. Send JSON. |
| 422 | OperationOutcome | Refused: it breaks a rule, or points to a patient who is not here. |

### How to sign in
`GET /fhir/.well-known/smart-configuration`

| Status | Gives | Meaning |
|---|---|---|
| 200 | SignIn | The sign-in details. |

### What the practice server can do
`GET /fhir/metadata`

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | A CapabilityStatement. |
| 403 | OperationOutcome | The name, or the website that asked, is not on this machine or your private network. Start it with --page-host to allow one. |

### Search
`GET /fhir/{kind}`

Patients by identifier, name, family, given, birthdate or gender; doses by patient; facilities (Organization, Location) by identifier, name or address-state. A search it does not know gets no results and a note.

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `kind` | path, string | always | Such as Patient or Immunization. |

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | A searchset Bundle. |
| 401 | OperationOutcome | Sign-in is on, and the token is missing or old. |
| 403 | OperationOutcome | The name, or the website that asked, is not on this machine or your private network. Start it with --page-host to allow one. |

### Send one record
`POST /fhir/{kind}`

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `kind` | path, string | always | Such as Patient or Immunization. |
| `If-None-Exist` | header, string | sometimes | Create only if this search finds nothing. |

Send: Record as application/fhir+json

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | It was already here. |
| 201 | Record | Kept. |
| 400 | OperationOutcome | It could not be used. |
| 401 | OperationOutcome | Sign-in is on, and the token is missing or old. |
| 403 | OperationOutcome | The name, or the website that asked, is not on this machine or your private network. Start it with --page-host to allow one. |
| 412 | OperationOutcome | If-None-Exist did not point to one record. |
| 413 | OperationOutcome | Over 5 MB. |
| 415 | OperationOutcome | XML. Send JSON. |
| 422 | OperationOutcome | Refused: it breaks a rule, or points to a patient who is not here. |
| 507 | OperationOutcome | The practice server is full. |

### Read one record
`GET /fhir/{kind}/{id}`

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `kind` | path, string | always | Such as Patient or Immunization. |
| `id` | path, string | always | The record's id. |

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | The record. |
| 401 | OperationOutcome | Sign-in is on, and the token is missing or old. |
| 403 | OperationOutcome | The name, or the website that asked, is not on this machine or your private network. Start it with --page-host to allow one. |
| 404 | OperationOutcome | Not here. |

### Replace one record
`PUT /fhir/{kind}/{id}`

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `kind` | path, string | always | Such as Patient or Immunization. |
| `id` | path, string | always | The record's id. |
| `If-Match` | header, string | sometimes | Change only this version, such as W/"2". |

Send: Record as application/fhir+json

| Status | Gives | Meaning |
|---|---|---|
| 200 | Record | Replaced. |
| 201 | Record | Kept. |
| 400 | OperationOutcome | It could not be used. |
| 401 | OperationOutcome | Sign-in is on, and the token is missing or old. |
| 403 | OperationOutcome | The name, or the website that asked, is not on this machine or your private network. Start it with --page-host to allow one. |
| 412 | OperationOutcome | The change was made from an old version. |
| 413 | OperationOutcome | Over 5 MB. |
| 415 | OperationOutcome | XML. Send JSON. |
| 422 | OperationOutcome | Refused: it breaks a rule, or points to a patient who is not here. |
| 507 | OperationOutcome | The practice server is full. |

### Remove one record
`DELETE /fhir/{kind}/{id}`

| Name | Where and kind | Needed | What it is |
|---|---|---|---|
| `kind` | path, string | always | Such as Patient or Immunization. |
| `id` | path, string | always | The record's id. |

| Status | Gives | Meaning |
|---|---|---|
| 204 |  | It is gone. |
| 401 | OperationOutcome | Sign-in is on, and the token is missing or old. |
| 403 | OperationOutcome | The name, or the website that asked, is not on this machine or your private network. Start it with --page-host to allow one. |
| 409 | OperationOutcome | Another record still points to it. |

### Get this document as OpenAPI 3.1
`GET /openapi.json`

| Status | Gives | Meaning |
|---|---|---|
| 200 | object | The document. |
| 403 | Error | The page was opened under another name. |

### Get the report as a page
`GET /report.html`

| Status | Gives | Meaning |
|---|---|---|
| 200 | text/html | The page. |
| 403 | Error | The page was opened under another name. |

### Get the report
`GET /report.json`

| Status | Gives | Meaning |
|---|---|---|
| 200 | Report | The report. |
| 403 | Error | The page was opened under another name. |

### Shapes
**Call.** One request.

| Field | Kind | There | What it is |
|---|---|---|---|
| `method` | string | always |  |
| `path` | string | always |  |
| `status` | integer | always |  |

**Change.** What to switch. A part left out stays as it is.

| Field | Kind | There | What it is |
|---|---|---|---|
| `fault` | string | sometimes | A fault's code, or empty for none. |
| `key` | object | sometimes | Your public key as a JWK, RSA or P-384. |
| `signIn` | boolean | sometimes |  |
| `strict` | boolean | sometimes |  |
| `times` | integer | sometimes | How many requests the fault lasts. 0 means until switched off. |

**Done.** How it went.

| Field | Kind | There | What it is |
|---|---|---|---|
| `stopped` | boolean | sometimes | True if your software refused the record. |

**Error.** What went wrong, in plain words.

| Field | Kind | There | What it is |
|---|---|---|---|
| `error` | string | always |  |

**Fault.** One thing that can go wrong.

| Field | Kind | There | What it is |
|---|---|---|---|
| `code` | string | always |  |
| `good` | string | always | What good software does. |
| `title` | string | always |  |

**Group.** One record.

| Field | Kind | There | What it is |
|---|---|---|---|
| `lines` | list of list of string | always | A label and its value. |
| `title` | string | always |  |

**Issue.** One thing to fix or follow up.

| Field | Kind | There | What it is |
|---|---|---|---|
| `code` | string | always | FHIR's own word for the kind of problem. |
| `details` | object | always | What it is, and how to fix it. |
| `diagnostics` | string | sometimes |  |
| `expression` | list of string | sometimes | Where, as a FHIR path. |
| `severity` | string | always | One of fatal, error, warning, information. |

**OperationOutcome.** A FHIR R4 OperationOutcome.

| Field | Kind | There | What it is |
|---|---|---|---|
| `issue` | list of Issue | always |  |
| `resourceType` | OperationOutcome | always |  |

**Outcome.** One of pass, fail, not_tested. not_tested is never a pass.

**Practice.** The switches, and what your software sent.

| Field | Kind | There | What it is |
|---|---|---|---|
| `fault` | string | always | The fault that is on, or empty. |
| `faults` | list of Fault | always |  |
| `hasKey` | boolean | always | A public key was added. |
| `inFrontOf` | string | always | The test system requests pass on to, or empty. |
| `left` | integer | always | Requests it still has to run. 0 means until switched off. |
| `log` | list of Request | always | The last 200 requests, newest first. |
| `notes` | list of object | always | Things noticed about how each sender sends. |
| `records` | integer | always | Records held, without the facility list. |
| `rules` | object | always | For each rule named in the log, its title and its fix. |
| `signIn` | boolean | always | Requests need a token. |
| `strict` | boolean | always | Wrong records are refused. |

**Record.** A FHIR R4 record, or a Bundle of them.

| Field | Kind | There | What it is |
|---|---|---|---|
| `resourceType` | string | always |  |

**Report.** The whole run. `harmattan test --json` gives the same shape.

| Field | Kind | There | What it is |
|---|---|---|---|
| `address` | string | always |  |
| `how` | string | always |  |
| `leftBehind` | list of string | always |  |
| `notes` | list of string | always |  |
| `notice` | string | always |  |
| `pack` | string | always |  |
| `rulesId` | string | always | Changes when any rule or list changes. |
| `schemaVersion` | 1 | always |  |
| `software` | string | sometimes |  |
| `started` | date-time | always |  |
| `tests` | list of Test | always |  |
| `tool` | string | always |  |
| `totals` | Totals | always |  |

**Request.** One request, without anything a record or an address says.

| Field | Kind | There | What it is |
|---|---|---|---|
| `at` | string | always | UTC time. |
| `fault` | string | always |  |
| `from` | string | always | One of clinic, app. Who sent it: the demo clinic or an app of yours. |
| `guarded` | boolean | always | It carried If-None-Exist or If-Match. |
| `method` | string | always |  |
| `millis` | integer | always |  |
| `n` | integer | always |  |
| `path` | string | always | The kind of record, never its id. |
| `rules` | list of string | always | Rules that spoke about what was sent. |
| `sent` | string | always | Kinds and numbers, such as transaction: 1 Patient, 1 Immunization. |
| `size` | integer | always | In bytes. |
| `status` | integer | always | 0 when no answer was given. |

**SignIn.** Where and how to sign in, as SMART asks.

**Start.** Which situation.

| Field | Kind | There | What it is |
|---|---|---|---|
| `code` | string | always |  |

**State.** How the run stands.

| Field | Kind | There | What it is |
|---|---|---|---|
| `arrived` | object | always | Records that came for it, by kind. |
| `current` | string | always | The situation being tried, or empty. |
| `headline` | string | always |  |
| `notes` | list of string | always | Things noticed about how your software sends. |
| `notice` | string | always |  |
| `tasks` | list of Task | always |  |
| `tests` | list of Test | always |  |

**Task.** Records to type into your software.

| Field | Kind | There | What it is |
|---|---|---|---|
| `code` | string | always |  |
| `do` | string | always |  |
| `expect` | string | always | One of send, stop. stop means your software should refuse it. |
| `groups` | list of Group | always |  |
| `title` | string | always |  |

**Test.** One situation and what happened.

| Field | Kind | There | What it is |
|---|---|---|---|
| `attested` | boolean | sometimes | True when a person said so and Harmattan did not see it. |
| `calls` | list of Call | always |  |
| `code` | string | always |  |
| `expect` | string | always | One of send, stop. |
| `fix` | string | sometimes |  |
| `result` | Outcome | always |  |
| `rules` | list of string | always |  |
| `serverSaid` | string | sometimes | FHIR's fixed code for the reason, such as `duplicate`. Never the server's own words. |
| `title` | string | always |  |
| `what` | string | always |  |
| `why` | string | sometimes |  |

**Token.** A practice token.

| Field | Kind | There | What it is |
|---|---|---|---|
| `access_token` | string | always |  |
| `expires_in` | integer | always | Seconds. |
| `scope` | string | always |  |
| `token_type` | string | always |  |

**TokenError.** Why no token was given.

| Field | Kind | There | What it is |
|---|---|---|---|
| `error` | string | always |  |
| `error_description` | string | always |  |

**Totals.** Tests by outcome.

| Field | Kind | There | What it is |
|---|---|---|---|
| `fail` | integer | always |  |
| `notTested` | integer | always |  |
| `pass` | integer | always |  |


## Harmattan live
Address: `http://localhost:4890`

Started with `harmattan live`. Before real records pass through it, your organisation completes its own approval and data protection assessment. See `deploy/README.md`.

It keeps no record, and never repeats one in an answer, a log or a count. It advises; your system decides.

**Sign-in**
- bearer: The key in HARMATTAN_KEY, at least 32 characters.
- basic: The same key as the password, with any name. OpenHIM sends it this way.

### Check a record or a Bundle
`POST /check`

Up to 5 MB or 5,000 records. Send `X-OpenHIM-TransactionID` or `X-Request-ID` to find the message in the log.

Send: Record as application/fhir+json, or Record as application/json

| Status | Gives | Meaning |
|---|---|---|
| 200 | OperationOutcome | Accept, flag or not_checked. Read the Harmattan-Answer header: not_checked is not a pass. Header Harmattan-Answer: The worst answer, for systems that route on headers. Header X-Request-ID: Your own number for the message, or a new one. It is in the log. |
| 400 | OperationOutcome | It could not be read. |
| 401 | OperationOutcome | The key is missing or wrong. |
| 413 | OperationOutcome | Over 5 MB. |
| 415 | OperationOutcome | Not FHIR JSON. |
| 422 | OperationOutcome | Reject. Something must be fixed. Header Harmattan-Answer: The worst answer, for systems that route on headers. Header X-Request-ID: Your own number for the message, or a new one. It is in the log. |
| 500 | OperationOutcome | Harmattan broke. Nothing was checked. |
| 503 | OperationOutcome | Too busy, or the check took over 30 seconds. Nothing was checked. |

### See if it is running
`GET /health`

Needs no sign-in.

| Status | Gives | Meaning |
|---|---|---|
| 200 | text/plain | It is. |

### Get counts for Prometheus
`GET /metrics`

| Status | Gives | Meaning |
|---|---|---|
| 200 | text/plain | Totals only. |
| 401 | OperationOutcome | The key is missing or wrong. |

### Shapes
**Answer.** One of accept, flag, reject, not_checked. accept and flag are usable. not_checked is never a pass.

**Issue.** One thing to fix or follow up.

| Field | Kind | There | What it is |
|---|---|---|---|
| `code` | string | always | FHIR's own word for the kind of problem. |
| `details` | object | always | What it is, and how to fix it. |
| `diagnostics` | string | sometimes |  |
| `expression` | list of string | sometimes | Where, as a FHIR path. |
| `severity` | string | always | One of fatal, error, warning, information. |

**OperationOutcome.** A FHIR R4 OperationOutcome.

| Field | Kind | There | What it is |
|---|---|---|---|
| `issue` | list of Issue | always |  |
| `resourceType` | OperationOutcome | always |  |

**Record.** A FHIR R4 record, or a Bundle of them.

| Field | Kind | There | What it is |
|---|---|---|---|
| `resourceType` | string | always |  |
