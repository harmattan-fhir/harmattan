# Commands

You use Harmattan by typing `harmattan` and a word for what you want, such as `harmattan check`. This page lists every command and its options. If you are new, you need only three: `harmattan try` to see examples, `harmattan check` for your own files and `harmattan serve` for the page in your browser.

`harmattan help` lists the commands, and `harmattan help check` explains one.

Each command ends with a number, called an exit code, that other tools can read: 0 means nothing to fix, 1 something to fix and 2 could not check.

## check
```bash
harmattan check my-records
```
Checks files or folders: FHIR in JSON, NDJSON or XML, and registers in CSV or Excel. See [file types](files.md).

| Option | What it does |
|---|---|
| `--json` | Prints the full report as JSON |
| `--html report.html` | Saves a report to open or print to PDF |
| `--sarif report.sarif` | Saves problems for GitHub and code editors. `--sarif -` prints it |
| `--junit report.xml` | Saves test results for GitLab and Jenkins |
| `--github` | Marks the lines in a GitHub pull request |
| `--as-of 2026-12-28` | Checks as if today were that day |
| `--stop-if-real` | Stops if the records look like real people |
| `--known known.json` | Fails only on new problems |

### Fail only on new problems
Old software often starts with a long list of problems. Save them once, then let the build fail only on what is new:
```bash
harmattan check my-records --json > known.json
```
```bash
harmattan check my-records --known known.json
```
The first line counts both: "1 new problem. 12 known." A problem is known when the same rule gave the same answer for the same record. A record that could not be fully checked is never known, so it still ends with 2. `--github` and `--junit` report only new problems. `--json`, `--html` and `--sarif` keep everything.

Keep `known.json` outside the folder you check. It holds file names and rule codes, so make it from invented records only.

## ready
```bash
harmattan ready check.json test.json simulate.json
```
Compares saved reports with what Nigeria asks of health software. [Get ready for certification](readiness.md) explains the answer.

| Option | What it does |
|---|---|
| `--json` | Prints the result as JSON |
| `--html ready.html` | Saves a report to open or print |
| `--as-of 2027-01-01` | Looks at start dates as if today were that day |

## try
```bash
harmattan try
```
Runs every built-in Nigerian case and shows the answer to each.

## demo
```bash
harmattan demo
```
Opens a pretend clinic system that uses Harmattan, beside the checker. See [the demo clinic](demo-clinic.md).

| Option | What it does |
|---|---|
| `--check` | Plays everything once, without the page, and says how it went |
| `--json` | With `--check`, prints the results as JSON |
| `--port 4881` | Uses another port |

## doctor
```bash
harmattan doctor
harmattan doctor --fix
```
Finds problems with this install and says how to fix each one. It looks at the rules, the machine's clock, your PATH, the port, any keys you set and Docker. It sends nothing, and what it prints is safe to share.

| Option | What it does |
|---|---|
| `--fix` | Puts right what it safely can: your PATH, and a team folder that is missing or open to others |
| `--data /srv/harmattan` | Also looks at a [team folder](shared.md) |
| `--port 4881` | Looks at another port |
| `--json` | Prints the result as JSON |

See [Install problems](install.md#fix-an-install).

## update
```bash
harmattan update
```
Moves to the newest release. It checks the download, tries the new copy on every built-in case, shows which rules changed, and keeps the old copy.

| Option | What it does |
|---|---|
| `--check` | Only says whether there is a newer release. Exit code 1 means yes |
| `--back` | Returns to the copy before the last update |
| `--from folder` | Uses release files in a folder, without internet |

Harmattan never looks for updates by itself.

## test
```bash
harmattan test https://test.example.org/fhir --test-system
```
Saves invented patients on a FHIR test server, reads them back, reports what changed, and removes them. **Never point it at a live system.**

| Option | What it does |
|---|---|
| `--test-system` | You confirm that this is a test system. Always needed |
| `--wait 2m` | Gives a system that is still starting this long to answer |
| `--bundles` | Sends transaction bundles |
| `--bundle-path Bundle` | Sends them to another address on the server |
| `--no-read-back` | For servers that never let anyone read records |
| `--json`, `--html`, `--junit` | Reports, as for `check` |

Put a sign-in header in `HARMATTAN_AUTH`, or name a file in `HARMATTAN_AUTH_FILE`.

## simulate
```bash
harmattan simulate https://test.example.org/fhir --test-system
```
Plays bad days at a clinic: power cuts, repeats and late edits. It takes the options of `test`, except `--no-read-back`. `--seed 123` repeats a run. See [the clinic simulator](clinic-simulator.md).

## receive and practice
```bash
harmattan practice
```
A mock national exchange at `http://localhost:4895/fhir`. `harmattan receive` is the same server, opened on patients to type in. See [the practice server](practice-server.md).

| Option | What it does |
|---|---|
| `--listen 0.0.0.0:4895` | Lets other devices on your network reach it, without a password |
| `--page-host name` | Lets the page and `/fhir` be reached under another name |
| `--in-front-of address --test-system` | `practice` only: puts the same faults in front of a test system of yours |
| `--json`, `--html`, `--junit` | `receive` only: prints or saves a report when it stops |

## serve
```bash
harmattan serve --port 4880
```
Opens the checker, and this documentation with examples you can change.

| Option | What it does |
|---|---|
| `--port 4881` | Uses another port |
| `--shared /srv/harmattan` | Gives a team one page with sign-in. See [One Harmattan for a team](shared.md) |
| `--listen 0.0.0.0:4880` | Where the team page listens |
| `--page-host check.example.org` | The name people open it under. `HARMATTAN_PAGE_HOST` does the same |
| `--tls-cert`, `--tls-key` | The certificate and key for HTTPS |
| `--plain-http` | Something in front already gives HTTPS |
| `--in-container` | Used by the container image |

`GET /health` answers `ok` without a sign-in, for hosting platforms and monitors.

## live
```bash
harmattan live --listen 127.0.0.1:4890
```
| Option | What it does |
|---|---|
| `--listen` | Where it listens |
| `--tls-cert`, `--tls-key` | The certificate and key for HTTPS |
| `--plain-http` | Something in front already gives HTTPS |
| `--at-once 4` | How many checks run together. Allow about 200 MB of memory for each |

`harmattan ping http://127.0.0.1:4890/health` asks a running service if it is well.

Checks records as they pass between systems. Before real records pass through it, your organisation completes its own approval and data protection assessment. See [Put Harmattan to work](../deploy/README.md#3-beside-a-live-system).

## explain and rules
```bash
harmattan explain NG-PLACE-002
harmattan rules
harmattan rules --json > before.json
harmattan rules --compare before.json
```
`explain` teaches one rule. `rules` lists them all, saves the ones in use, or shows what changed since.

## compare and guides
```bash
harmattan compare before.json after.json
harmattan guides before.tgz after.tgz
```
`compare` shows what is fixed, new or gone between two saved reports. `guides` shows how two FHIR guides differ. Both take `--json`.

## patients
```bash
harmattan patients --n 10 --seed 1
```
Makes ordinary invented children. The same seed makes the same children.

## wrong
```bash
harmattan wrong NG-PHONE-001 --start > example.json
harmattan wrong NG-PHONE-001 --example example.json --expect accept --because "why it is wrong"
```
Writes a report for when you [disagree with an answer](answers.md#if-you-disagree). The first command gives an invented example to change; the second writes the report and the link to the GitHub form. Nothing is sent. `--save file` saves the report.

## improve
```bash
harmattan improve show
```
Shows the usage counts kept on this machine. `clear` removes them, `off` stops them and `on` starts them again. See [what it counts](usage-counts.md).

## users, history, backup and restore
```bash
harmattan users add amina --role manager --data /srv/harmattan
harmattan history --data /srv/harmattan
harmattan backup backup.tar.gz --data /srv/harmattan
harmattan restore backup.tar.gz --data /srv/harmattan-new
```
For a shared install. See [One Harmattan for a team](shared.md).

## agent
```bash
harmattan agent
```
Lets an AI agent on this machine run checks through MCP. See [AI agents](agents.md).

## completion and version
```bash
harmattan completion zsh > ~/.zfunc/_harmattan
harmattan version
```
`completion` makes the Tab key finish commands and options in bash, zsh and fish. `version` shows the version, the rules and their id.

## Options for any command
| Option | What it does |
|---|---|
| `--pack my-pack.json` | Adds a programme or state rule pack |
| `--rules-id id` | Stops unless the rules are exactly the ones you name |
| `--no-color` | Prints without colour. `NO_COLOR=1` does the same |
| `--help` | Shows help for a command |

`try`, `test`, `simulate`, `receive`, `practice` and `patients` refuse `--pack`: their cases are for the national rules.
