# Changelog

What changed in each release, newest first. The website and the notes on each GitHub release are made from this file.

Versions follow [Semantic Versioning](https://semver.org). Within version 1:
- **The last number** is for fixes.
- **The middle number** is for new features, and for any change to a rule. A changed rule can change an answer, so each one is listed under Rules.
- **The first number** changes only when a command, a report field, an HTTP call or a name in the Go library is removed or works differently.

## Unreleased

## 1.0.0 - 2026-12-29

The first release.

### Rules
- Records are checked against FHIR R4 and 42 Nigerian rules for patients, places, vaccines, medicines, insurance, diagnoses and lab results.
- Nigeria Core 0.1.0, of 20 December 2026, is built in and works offline. It covers 45 kinds of record, from referrals and laboratory results to claims and devices.
- Unnamed newborns, single names and patients with no ID are flagged and never refused.
- 46 invented situations show every rule at work, and each rule has its own page with its source.
- Programmes and states can add rules of their own as data. A rules ID lets anyone repeat a result with exactly the same rules.

### Checking
- The checker marks the exact line that caused each answer, with the reason and the fix.
- `harmattan check` reads files and folders, warns when a record looks like a real patient's, and writes reports for people and pipelines.
- `harmattan compare` shows what changed between two saved reports, and `harmattan guides` between two versions of a FHIR guide.
- `harmattan ready` compares saved reports with 24 things Nigeria asks of health software. It shows what is proved, what failed, what to do next and what is coming. It gives no score and no certificate.
- `harmattan check --known` fails a build only on new problems, and still counts the old ones.
- Reports never repeat what a record says, and that includes field names a sender made up. Those are found by their line.
- Files built to use up memory are refused before they are read.
- `harmattan wrong` writes up a rule that looks wrong, with an invented example.

### Testing systems
- `harmattan test` tries a FHIR test server with invented patients.
- `harmattan simulate` plays nine clinic situations: power cuts, repeated uploads and late offline edits.
- `harmattan practice` is a mock national exchange with seven faults and sign-in. Only software on your machine or private network can reach it.
- `harmattan receive` tests software that only sends records.
- `harmattan live` checks records passing between two systems, and keeps none of them.

### Connecting
- Ready files for GitHub, GitLab and Jenkins.
- A local MCP server with six tools for AI agents.
- An HTTP service described in OpenAPI 3.1, and a library for Go programs.

### Installing and updating
- One-line installers for Linux, macOS and Windows, which check what they download and also work offline.
- One page for a team, with sign-in, roles, history and backup, on a Linux server, Docker Compose, Kubernetes, Render or Google Cloud Run.
- The Kubernetes file and the Linux services block outgoing traffic.
- `harmattan doctor` finds install problems and repairs what it safely can.
- `harmattan update` moves to a newer release and `harmattan update --back` returns to the one before. It looks only when you ask.

### Learning
- Eight exercises with answers, and documentation with search and examples you can run.
