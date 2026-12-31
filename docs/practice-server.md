# Practice server

Clinics will send their records to a national exchange, a shared system that lets other clinics find them. On a bad day that exchange can go down, answer slowly, or save a record and lose the reply. Software that isn't ready for this loses patients or records them twice.

The practice server is a pretend exchange on your own computer. You connect your test software to it, switch on a problem and watch what your software does. It is for developers and testers of software that sends records.

```bash
harmattan practice
```
Open http://localhost:4895/practice.html to see the control page. Use invented patients only. Everything is forgotten when it stops.

`harmattan receive` starts the same server with a list of situations for a person to type into the software. Faults work there too.

## What it is based on
Nigeria's exchange is not open for testing yet, so this one follows the published drafts:

| Part | Source |
|---|---|
| A sandbox for makers, invented data, simplified sign-in allowed | Nigeria draft core guide, sandbox capability (0.1.0, 9 Aug 2026) |
| Conditional create, versioned updates, all-or-nothing transactions, batches | Same guide, server requirements |
| Patients and doses in transaction bundles | Same guide, [example vaccination visit](https://digitalhealth-gov-ng.github.io/ng-core/en/Bundle-NgVaccinationEncounterWeek10Bundle01.html) (0.1.0, 20 Dec 2026) |
| Signed-key sign-in between systems | [SMART Backend Services](https://hl7.org/fhir/smart-app-launch/backend-services.html) |

The national guide is a draft, so a real exchange may differ. Test against its own sandbox too when you have one.

To try it without any software of your own, open **Try it from a terminal** on the page and copy the command.

## The exchange, at `/fhir`
This is the address your software sends records to. For developers, it does the following:
- **Takes** single records, transactions and batches. A transaction is kept whole or not at all.
- **Versions** every record (ETag). A change made from an old version is refused (`If-Match`, 412).
- **Repeats** guarded by `If-None-Exist` are kept once.
- **Finds** patients by number, name, birth date and sex; facilities by number, name and state. A search it does not understand gets nothing and a note, never a guess.
- **Facilities:** six invented ones, as Organization and Location. Their numbers follow the draft guide's own examples, `HCF-` and five digits.
- **Strict** (on for `practice`, off for `receive`): refuses records Harmattan rejects, and doses for a child it does not have. With `receive` it is off, because the test needs to see wrong records arrive.

## Who can reach it
Other software can use any IP address, `localhost`, a one-word name such as a container's, or a name ending in `.local`, `.internal`, `.localhost` or `.test`. Software in a browser must itself be served from one of these, and a public IP address is refused. For any other name, add `--page-host name`. Without this, a website you happen to visit could read or fill your practice server.

It holds 2,000 records or 64 MB from your app, and a bundle can have 2,000 entries.

## Sign-in
A real exchange asks software to prove who it is. Here that is off at first, so you can start quickly. When it is on, `/fhir` needs a token from `/auth/token`, which lasts 5 minutes. `/fhir/.well-known/smart-configuration` describes it. In the [demo](demo-clinic.md), both are under `/exchange`.
1. **Practice password:** client `practice-app`, secret `practice-only`. It is public on purpose. Never reuse it.
2. **Signed key**, as SMART Backend Services asks: paste your *public* key (JWK, RS384 or ES384) on the control page. The server checks the signature, who it is from and for, the time limit, and that it was not used before.

## Faults
A fault is a problem you switch on by choice. Each lasts for the next few requests, or until you switch it off.

| Fault | What your software sees | What good software does |
|---|---|---|
| `down` | 503 at once | Keeps the record and tries later |
| `busy` | 429 and "wait 2 seconds" | Waits as asked |
| `slow` | The right answer, 8 seconds late | Waits, or repeats safely |
| `refuses` | 422 with a reason | Shows staff the reason; does not repeat for ever |
| `silent` | No answer at all | Gives up, keeps the record |
| `cut` | The line drops; nothing was saved | Sends again |
| `lost-answer` | The line drops, but the record **was** saved | Sends again with `If-None-Exist`, so there is one copy |

`lost-answer` matters most, because it is the one that makes duplicates: the software thinks the record was lost, sends it again, and one child becomes two. Under `harmattan receive`, a child who arrives as two records fails the situation.

## In front of another test system
`harmattan practice --in-front-of http://localhost:8080/fhir --test-system` passes requests on to a system you name, with the same faults and log. Strict, sign-in and the facility list belong to that system then, so ours are off. If that system answers with links to its own address, software that follows them goes around the faults.

## Request log
Each request is one line: when, what was asked, the kinds of record sent, the answer and how long it took. A line opens to say what the answer means, the fault that was on, each rule with its fix, and whether sending it again is safe. Requests that failed or were flagged open by themselves; when the same one is repeated, only the first does.

The last 200 requests: time, kind of request, status, how long, which fault, whether it was guarded, and which rules spoke. Never an address, search value or anything a record says.

## Reset
One button, or `POST /api/practice/reset`. It empties the records, log, tokens, faults and results. The facilities come back.

## What it leaves out
`$match`, `$validate`, history, PATCH, terminology services and XML. The server's own `/metadata` lists only what it does. Use `harmattan check` to validate a record.
