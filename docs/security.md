# Security and privacy

The safest patient record is one we never hold. Harmattan runs on your own computer or your organisation's server. It does not keep the records you check, does not send them to us, and needs no account.

This page explains what happens to your records, which Nigerian laws we considered and how the software protects itself. The first two sections are for everyone; the rest is for whoever looks after security.

## What leaves your environment
| Command | What it sends |
|---|---|
| `check`, `serve`, `agent`: checking records, on a page or in a terminal | Nothing. They work offline |
| `test`, `simulate`: testing another system | Invented patients, to the test server you name |
| `update` | A request to the release page, only when you run it. Nothing about you or your records |
| `receive`, `practice`, `live`: answering other software | Answers, to the software that called them |

## Your records
- Use invented patients. Harmattan warns when records look like real people, and `--stop-if-real` stops there. It is a guess and can miss some.
- Reports, errors, logs and counts name the part of a record, never what it says. A field that is not in the standard is found by its line, because a made-up field name could hold a person's. Tests plant marked values and field names, and search every output for them. One answer says more: when an area is in the wrong state, it names both from the official list, as in "Aninri is in Enugu, not Kaduna".
- Reports show the names of your files, so don't put a patient's name in a file name.
- When a server you test refuses a record, the report keeps its FHIR error code and leaves out its message, which could name someone it already holds.
- History and backups are plain files that only the account running Harmattan can read. Keep them on an encrypted disk.
- It never changes a record. It suggests a fix, and a person makes it.

## Built around Nigerian law
| Rule | What we do about it |
|---|---|
| National Health Act 2014, s.29: protect records from people with no right to them | Runs in your environment; shared installs need sign-in |
| s.29: changing a record without authority is an offence | Never edits a record |
| s.29: copying records or connecting systems without authority is an offence | No record contents in reports; the live check is off until you start it |
| Data protection directive (GAID 2025), art. 28 and 31: assess the impact, and build privacy in | Keeps nothing by default. Your organisation completes its own assessment before real records pass through |

Following these rules is the job of the organisation that uses the software. This page is not legal advice.

## How it defends itself
| Threat | Defence |
|---|---|
| A huge or harmful file | Limits on size, depth, number of parts and time; every page escapes what it shows |
| One person's file slowing a team's page | A shared install takes 5 MB or 5,000 records at a time, two checks together, and asks others to wait |
| A harmful rule pack | Packs are data and can't run code; each check has a time limit |
| Someone swaps the rules | The rules ID changes, and `--rules-id` refuses to run |
| Testing the wrong server | You confirm a test system with `--test-system`; redirects are never followed |
| Reaching it from outside | Listens on localhost only, unless you change it |
| A website you visit reaching the practice server | It answers only names and web pages on your machine or private network, or a name you give with `--page-host` |
| A fault that prints a record | Only the kind of fault is written down |
| Sending records out | A test fails if a check opens a connection. The Kubernetes file and the Linux services also block outgoing traffic |
| A stolen shared password | Passwords are made for you, shown once and stored only as hashes |

## The live check
A record is processed in memory and dropped. The answer, logs and counts hold rule codes and positions only. It needs a key of at least 32 characters, which is never logged. See [Put Harmattan to work](../deploy/README.md#3-beside-a-live-system).

## This website
The documentation site has no analytics, no advertising and no tracking cookies. It asks before it keeps anything: accept, and your browser remembers your light or dark colours; decline, and it forgets them when you close the tab. Change your mind with "Cookie choices" at the foot of any page. "Ask AI" finds the pages for your question inside your browser, and the tab forgets the question when you close the panel or the tab. Your question leaves only when you open Claude or ChatGPT, or paste it somewhere yourself; that service then has its own terms. From an answer, it carries the names of the rules, never the record. The company that hosts the site sees ordinary web requests, as any host does.

## Standards we design to
HL7 FHIR R4 security guidance, SMART Backend Services sign-in for the practice server, and OWASP ASVS 5.0. We hold no certificate and claim none.
