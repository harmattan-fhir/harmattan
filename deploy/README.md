# Put Harmattan to work

This page is for the people who build and run health software. It shows how to make Harmattan part of your work, so that many mistakes are found early, without anyone having to remember to look.

There are three places to use it:
1. **On every code change**, to catch mistakes in your test records before the change is merged.
2. **Against a running test system**, to see what it really does with a patient's record.
3. **Beside a live system**, to warn you about records as they move.

Most teams start with the first.

The files below name a `ghcr.io` image. To use images you built yourself, run this and change the names:
```bash
docker build -t harmattan:dev . && docker build --target ci -t harmattan:ci .
```

## 1. On every code change
Tools such as GitHub and GitLab can run checks by themselves each time a developer changes the software. Copy one file into your project and Harmattan becomes one of those checks.

| You use | Copy | Problems show |
|---|---|---|
| GitHub | [`github-actions.yml`](github-actions.yml) | On the lines of the pull request |
| GitLab | [`gitlab-ci.yml`](gitlab-ci.yml) | In the merge request's test report |
| Jenkins, Azure DevOps or another | Run `harmattan check test-records --junit harmattan.xml` in the `ci` image and give the file to its JUnit step | In its test report |

Both files expect your invented records in a folder named `test-records`. Their second job starts your software and tests it; remove that job if your software does not answer FHIR requests.

Exit code 0 means nothing to fix, 1 something to fix, 2 could not check fully. Let 1 and 2 stop the build.

## 2. Against a running test system
Checking files finds the mistakes our rules cover in a record. This shows whether your system keeps a record as it was sent.
```bash
harmattan test https://test.example.org/fhir --test-system
```
Harmattan saves invented patients on your system, reads them back and compares. It tells you what was refused, lost, changed or wrongly kept, then removes them. Your system needs to accept FHIR R4.

- **Never use a live system.** Real registers must not hold invented patients.
- If it has only just started, as in a pipeline, add `--wait 2m`. Harmattan starts as soon as it answers. With `--bundles`, "not found" at `/metadata` counts as an answer.
- If the system needs sign-in, put the whole header in `HARMATTAN_AUTH`, such as `Bearer abc`, or name a file in `HARMATTAN_AUTH_FILE`. It is sent over https, or inside a private network, only.
- A system that can't keep one ordinary child scores nothing: refusing everything isn't a pass.
- If the server's description says it takes transactions but not single patients, Harmattan sends transaction bundles. `--bundles` forces this, and `--bundle-path Bundle` changes the address they go to.
- `--no-read-back` is for systems that never let anyone read records. A pass then means "taken" or "refused", not "kept unchanged".
- A system that only queues bundles (status 202) can't be judged, so it is "not tested".

### Software that only sends
Some apps send records and never receive them. For these, Harmattan plays the system on the other side.
```bash
harmattan receive
```
Open http://localhost:4895 and point your test software at `http://localhost:4895/fhir`. The page shows 22 situations. Type each into your software, and Harmattan says whether it arrived whole, or whether a wrong record got through. Ctrl+C prints the report; `--html` and `--junit` save it.

- For a phone or another device, add `--listen 0.0.0.0:4895`. **Anyone on that network can then reach the `/fhir` address, without a password.** Use invented patients only, and stop it when done.
- When your software stops a wrong record, you tell Harmattan so. The report marks it as your word.
- It reads JSON only. Records stay in memory and go when it stops.
- **From a test script** (Cypress, Playwright or any other), send JSON to the same address: `GET /api/test` lists the situations, `POST /api/test/start` takes `{"code":"ordinary"}`, and `POST /api/test/done` takes `{"stopped":false}`. If the script runs in another container, name this one with `--page-host`.

## 3. Beside a live system
> **Before real records pass through it,** your organisation completes its own data protection assessment and approval. Set it up and test it with invented patients first. An answer is advice, and never decides care.

`harmattan live` runs inside your organisation's own network. As records pass between systems, each one can be sent to it for a second opinion. It keeps no records and sends nothing on, and its answers, logs and counts never repeat what a record says.

| Request | Answer |
|---|---|
| `POST /check` with FHIR JSON | An OperationOutcome, and the `Harmattan-Answer` header: `accept`, `flag`, `reject` or `not_checked` |
| `GET /metrics` | Counts for Prometheus |
| `GET /health` | `ok`; the only one that needs no key |

Status 200 means it was checked, **including `flag` and `not_checked`**, so read the header. 422 means reject. 400, 413 and 415 mean it could not be read; 503 means busy or slow, so nothing was checked.

**Rules for the sender**
- Keep your own copy before asking. Never drop a patient because of an answer.
- Carry on if Harmattan is down. Care must not wait for it.
- Send at most 5 MB or 5,000 records in a message.
- It sees one message at a time, so it can't spot two clinics sending the same dose separately.

### Start it
The key is a password of at least 32 characters. Make one with `openssl rand -hex 32`, in a file only Harmattan can read.

- **Docker:** `EXCHANGE_NETWORK=openhim HARMATTAN_KEY_PATH=./key docker compose -f compose.yml up -d`, with [`compose.yml`](compose.yml). The program runs as user 65532, which must be able to read the key file.
- **Docker Swarm**, which Instant OpenHIE uses: the same file, with `docker stack deploy`.
- **Linux without Docker:** [`harmattan.service`](harmattan.service).

On a network it wants `--tls-cert` and `--tls-key`. Use `--plain-http` only when traffic stays on one private network or something in front adds encryption.

### Tell people when something is wrong
**OpenHIM can email or text them already.** Give Harmattan its own channel:
1. Make it the **primary** route: host `harmattan`, port 4890, path `/check`. Username: any. Password: the key.
2. Turn off saving request and response bodies, or OpenHIM will keep a second copy of each record.
3. Under Alerts, add status `4xx` and the people to tell.

Don't add Harmattan as a second route on an existing channel and expect alerts: OpenHIM looks only at the main response. The email holds a link to the message, not the patient.

**If you run Prometheus**, load [`prometheus-rules.yml`](prometheus-rules.yml). It has four alerts, each with an action. Give Prometheus the key as a bearer token.

Send the clinic a weekly summary rather than an alert for each record. Too many alerts get ignored.
