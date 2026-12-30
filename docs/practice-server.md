# Practice server

What does your software do when the national exchange goes down, or saves a record and never says so? `harmattan practice` is a mock exchange that runs locally. Connect your test software, switch on a fault and watch. Use invented patients only; everything is forgotten when it stops.

It is the same server as `harmattan receive`, opened on its control page. `receive` adds the situations a person types in; faults work there too.

## What it is based on
| Part | Source |
|---|---|
| A sandbox for makers, invented data, simplified sign-in allowed | Nigeria draft core guide, sandbox capability (0.1.0, 9 Aug 2026) |
| Conditional create, versioned updates, all-or-nothing transactions, batches | Same guide, server requirements |
| Patients and doses in transaction bundles | Nigeria draft immunisation guide 0.9.0 |
| Signed-key sign-in between systems | [SMART Backend Services](https://hl7.org/fhir/smart-app-launch/backend-services.html) |

Both guides are drafts, so a real exchange may differ. Test against its own sandbox too when you have one.

To try it without any software, open **Try it from a terminal** on the page and copy the command.

## The exchange, at `/fhir`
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
Off at first. When on, `/fhir` needs a token from `/auth/token`, which lasts 5 minutes. `/fhir/.well-known/smart-configuration` describes it. In the [demo](demo-clinic.md), both are under `/exchange`.
1. **Practice password:** client `practice-app`, secret `practice-only`. It is public on purpose. Never reuse it.
2. **Signed key**, as SMART Backend Services asks: paste your *public* key (JWK, RS384 or ES384) on the control page. The server checks the signature, who it is from and for, the time limit, and that it was not used before.

## Faults
Each lasts for the next few requests, or until switched off.

| Fault | What your software sees | What good software does |
|---|---|---|
| `down` | 503 at once | Keeps the record and tries later |
| `busy` | 429 and "wait 2 seconds" | Waits as asked |
| `slow` | The right answer, 8 seconds late | Waits, or repeats safely |
| `refuses` | 422 with a reason | Shows staff the reason; does not repeat for ever |
| `silent` | No answer at all | Gives up, keeps the record |
| `cut` | The line drops; nothing was saved | Sends again |
| `lost-answer` | The line drops, but the record **was** saved | Sends again with `If-None-Exist`, so there is one copy |

`lost-answer` is the one that makes duplicates. Under `harmattan receive`, a child who arrives as two records fails the situation.

## In front of another test system
`harmattan practice --in-front-of http://localhost:8080/fhir --test-system` passes requests on to a system you name, with the same faults and log. Strict, sign-in and the facility list belong to that system then, so ours are off. If that system answers with links to its own address, software that follows them goes around the faults.

## Request log
Each request is one line: when, what was asked, the kinds of record sent, the answer and how long it took. A line opens to say what the answer means, the fault that was on, each rule with its fix, and whether sending it again is safe. Requests that failed or were flagged open by themselves; when the same one is repeated, only the first does.

The last 200 requests: time, kind of request, status, how long, which fault, whether it was guarded, and which rules spoke. Never an address, search value or anything a record says.

## Reset
One button, or `POST /api/practice/reset`. It empties the records, log, tokens, faults and results. The facilities come back.

## What it leaves out
`$match`, `$validate`, history, PATCH, terminology services and XML. The server's own `/metadata` lists only what it does. Use `harmattan check` to validate a record.
