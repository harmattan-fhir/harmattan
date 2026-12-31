# Architecture

This page is for people who want to change Harmattan, or to judge how it is built.

Harmattan is one program, written in Go. In the middle is a core that takes a record and the rules, and returns an answer. Everything else is a way to reach that core: the web page, the commands, the HTTP services and the AI agent connection. Because they all ask the same core, they always give the same answer.

The core never touches the network, the clock or the disk, and Harmattan keeps no records by default.

![How Harmattan is built: five ways in, one core that reads a record and checks it against the health standard and the Nigerian rules, and one answer for people, pipelines, other systems and AI agents](images/architecture.svg)

## Parts
| Part | Job | Must never |
|---|---|---|
| `engine` | Join both checks into one answer | Accept what one check could not judge |
| `intake` | Read JSON, NDJSON, bundles, folders; enforce limits | Log a record's contents |
| `files` | Turn FHIR XML, CSV and Excel into FHIR JSON | Correct a value, or drop one without saying so |
| `standard` | One interface over a standard FHIR checker | Leak its own message format outward |
| `rules`, `layer` | Load, verify and layer rule packs | Run code from a pack |
| `patients` | Invented patients from a seed | Use real names with real numbers |
| `system` | Test a running server, then remove what it wrote | Run without being told it is a test system |
| `receive` | Practice server and page for software that only sends | Repeat what a record says |
| `system` (simulate) | Clinic faults from a seed | Point at a live system |
| `practice` | Faults, sign-in and log, in front of `receive` or a test system | Log what a record or an address says |
| `clinic` | The demo clinic: calls `live` and `receive` over HTTP, as real software would | Run beside a team page, or keep anything |
| `shared` | Users, history, backup | Keep a password, or anything from a record |
| `diff`, `guides` | Compare two runs, or two guides | Call something fixed that it could not see |
| `harmattan` (root folder) | The Go library: a small public face over the core | Show a type from `internal/` |
| `privacy` | Guess whether records are about real people | Say what it saw, or claim to be sure |
| `update` | Move to a newer release when asked, and back | Look for updates by itself, or replace a copy that works with one that does not |
| `usage`, `feedback`, `issues` | Local counts; write-ups of wrong answers; the address of each GitHub form | Send anything, or put more than a rule code in an address |
| `api`, `apidoc` | OpenAPI contracts, and the pages made from them | Differ from the services; tests check every call |
| `web`, `live`, `agent` | The checker and its API, the live check, the MCP connection | Hold rules of their own |
| `look` | Colours, type, menu and footer for every page | Load anything from outside |
| `site` | The documentation and the public website | Take a record on a public page |

## Main decisions
1. **One program, not microservices.** One team, one product, one laptop install. Clear packages allow a later split if load proves the need.
2. **Go.** Single file to install, fast start, safe concurrency. Existing FHIR tools in Java remain usable beside it.
3. **Two checks, one answer.** GoFHIR checks the FHIR standard behind a small interface, a layer of our own covers its known gaps, and our Nigerian rules run beside it. `internal/engine` joins them: accept needs both. Library messages quote patient values, so they are replaced with our own words.
4. **Rules are data.** Simple rules use FHIRPath, the health standard's own rule language, so a good rule can be offered back to the national guide unchanged. Lookups (state and LGA) use tables. History rules (dose order) use a small set of named Go functions, reviewed like code.
5. **Three answers, never auto-repair.** A record that could not be fully checked is marked not checked, which is never a pass. The National Health Act 2014, s.29, makes changing a record without authority an offence. Harmattan suggests a fix; a person makes it.
6. **Stateless by default.** A shared install keeps an optional history, one short line of text for each event. One service writes it, so a database would add a large dependency for no gain. History stores rule codes and counts, not patient records.
7. **Simulation runs from one seed.** Every run prints it, so anyone can send exactly the same records again. The clock is real, because a running server has its own.
8. **Practice server: small in-memory server for the interactions we test,** with a fault proxy that also works in front of HAPI or any test server. We don't write a full FHIR server.
9. **Web pages:** plain HTML, CSS and JavaScript, built into the program. No framework, no build step, no CDN, no trackers. They work offline.
10. **Contracts first.** OpenAPI for the API and JSON Schema for packs and results, generated and tested. Answers carry a schema version.
11. **AI agents are first-class users.** Machine-readable results and a local MCP server. AI never decides an answer. See [AI agents](agents.md).
12. **Improve from counts, not records.** Local by default, and nothing is sent. See [what it counts](usage-counts.md).
13. **Live checking advises and keeps nothing.** Other tools tell people.

## A rule
```json
{
 "code": "NG-PLACE-002",
 "title": "The local government area is not in this state",
 "answer": "reject",
 "why": "Each local government area belongs to exactly one state.",
 "fix": "Correct the state or the local government area.",
 "source": "Nigeria Core 0.1.0 (draft), list of local government areas, ng-lgas-cs",
 "date": "2026-12-31",
 "review": "awaiting_clinician"
}
```
Rules are JSON, so the program needs no outside library to read them. Each built-in check is a small Go function named by its code, and the program refuses to start if the two lists differ. Worked examples live in `internal/patients`; the tests fail if any rule has none. Programme and state packs write their checks as data, in FHIRPath.
A rule cannot merge without a source, a good example, a bad example and a review status.

**Layers:** standard, national, programme, state. A lower layer may add or tighten. Loosening needs a named exception with a source. Conflicts stop the load with both sources shown. See [rule packs](rule-packs.md).

## Handling more
Folder checks use a fixed number of workers and stream results, so memory doesn't grow with folder size. Copies share nothing, so more load means more copies behind any load balancer. No queue, database or cluster is needed.

## Testing
- Every rule: its own examples, plus property tests around the edges.
- Core and parsers: odd and oversized input.
- Standard-check results compared with a saved official baseline.
- Simulator: same seed gives the same result, tested.
- Web pages: keyboard, contrast, touch size and phone widths, designed to WCAG 2.2 AA.
- A bug gets a test before its fix.
