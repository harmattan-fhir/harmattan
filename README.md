<p align="center">
  <a href="https://harmattan-fhir.github.io/harmattan">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="brand/logo/logo-on-dark.svg">
      <img src="brand/logo/logo.svg" alt="Harmattan" height="52">
    </picture>
  </a>
</p>

<h3 align="center">FHIR testing, built for Nigeria.</h3>

<p align="center">
  Find mistakes in health records before they reach a patient.
</p>

<p align="center">
  <a href="docs/what-is-harmattan.md">What is Harmattan?</a> &nbsp;|&nbsp;
  <a href="docs/start.md">Quick start</a> &nbsp;|&nbsp;
  <a href="docs/README.md">Documentation</a> &nbsp;|&nbsp;
  <a href="docs/install.md">Install</a> &nbsp;|&nbsp;
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

<p align="center">
  <a href="https://github.com/harmattan-fhir/harmattan/actions/workflows/ci.yml"><img src="https://github.com/harmattan-fhir/harmattan/actions/workflows/ci.yml/badge.svg?branch=main" alt="Test status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-Apache_2.0-46216D" alt="Apache 2.0 licence"></a>
  <img src="https://img.shields.io/badge/FHIR-R4-46216D" alt="FHIR R4">
</p>

![Harmattan marks the line where a vaccine dose is dated before the child was born, says why, and gives the fix](docs/images/showcase.png)

## What is Harmattan?
Harmattan is a free, open source tool that checks health records for mistakes. It is built for Nigeria.

When a patient moves from one clinic to another, their record should move too. Health software does this by sharing records in one agreed format, called FHIR (said "fire"). Harmattan checks that a record follows the format, and then that it makes sense for a real patient in Nigeria.

That second part matters. A record can be written perfectly and still say that a child was vaccinated before being born, that Aninri is in Kaduna, or that one person's medicine went to somebody else. Harmattan finds these mistakes, shows where they are and explains how to fix them. It also knows what is unusual but true, such as a baby with no name yet, or twins who share one phone number.

It runs on your own computer, and nothing you check there leaves it. If your team shares one Harmattan, the check runs on your team's server.

## Who is it for?
| You are | How Harmattan helps | Start with |
|---|---|---|
| **A health worker or records officer** | Learn what goes wrong in records, and tell us what software gets wrong in your clinic. No code needed | [What is Harmattan?](docs/what-is-harmattan.md) |
| **Making health software** | Find mistakes at your desk, before a clinic does | [Quick start](docs/start.md) |
| **Running a system that stores records** | See what it does with unusual patients, power cuts and repeats | [Test your system](deploy/README.md#2-against-a-running-test-system) |
| **Leading a team, programme or state** | Share one page, add your own rules and see what software can prove | [One Harmattan for a team](docs/shared.md) |
| **Learning or teaching** | Eight short exercises with Nigerian examples | [Exercises](docs/exercises/README.md) |

## Install
Linux and macOS:
```bash
curl -fsSL https://harmattan-fhir.github.io/harmattan/install.sh | sh
```
Windows, in PowerShell:
```powershell
irm https://harmattan-fhir.github.io/harmattan/install.ps1 | iex
```
Or try it with Docker, without installing anything:
```bash
docker run --rm --network none ghcr.io/harmattan-fhir/harmattan:1.1.0 try
```
It works with software written in any language, and the installed program needs nothing else. The installer checks what it downloads, and there is a way to [install without internet](docs/install.md#without-internet). If something goes wrong, `harmattan doctor --fix` finds the problem and repairs what it safely can. [Every way to install](docs/install.md)

## Use it
| Type this | What happens |
|---|---|
| `harmattan try` | Checks 46 situations from Nigerian clinics, with invented patients, and explains each answer |
| `harmattan serve` | Opens the checker in your browser, where you can paste a record or open a file |
| `harmattan check my-records` | Checks your own test records, in [FHIR, Excel or CSV files](docs/files.md) |
| `harmattan demo` | Opens a [pretend clinic](docs/demo-clinic.md) and a practice exchange |

Use invented patients only, never real ones.

![A child's record says Aninri is in Kaduna. Harmattan rejects it and marks the line. The state is corrected to Enugu, and the record is accepted.](docs/images/demo.gif)

<p align="center"><img src="brand/screens/terminal.webp" width="700" alt="harmattan check records. 2 things to fix. 4 records checked: 1 accept, 1 flag, 2 reject. Each problem says where, why and how to fix it."></p>

## See it at work
The best way to understand Harmattan is to watch it. `harmattan demo` opens a pretend clinic with invented patients. Press **Play** and they arrive one after another. The clinic asks Harmattan about each record, holds back the wrong ones and sends the rest to a practice exchange, the shared system where other clinics would find them.

Then switch the exchange off, as happens on a bad network day, and see what becomes of the records.

| A wrong ID never leaves the clinic | Saved, but the answer was lost. Is that one patient or two? |
|---|---|
| ![The demo clinic's log. The newest line is a national ID with a digit missing. It is rejected and held for staff, with the fix beside it.](brand/screens/clinic.webp) | ![The practice exchange. An app's record was saved but the answer never came back. The log says it was not guarded, so sending it again could keep it twice.](brand/screens/exchange.webp) |

When you are ready, put your own test system in place of either one:

| You have | Do this |
|---|---|
| **An app that sends records** | Point it at `http://localhost:4880/exchange/fhir` |
| **A server that receives records** | `harmattan demo --in-front-of http://localhost:8080/fhir --test-system` |

Use test systems only, never a live one. [How to connect your system](docs/demo-clinic.md#connect-your-own-system)

## What the answers mean
Every record gets one of four answers:

| Answer | Meaning |
|---|---|
| **Accept** | Harmattan found nothing wrong |
| **Accept with a flag** | The record can be used now, but something is unusual. Follow it up later |
| **Reject** | Something is wrong. Fix it before using the record |
| **Not fully checked** | Harmattan could not tell, so it is never a pass |

A baby with no name yet is still a patient, so Harmattan accepts the record and flags the name for later:

![The checker. A baby has no name yet. The answer is Accept with a flag, and the fix is to register the baby now and add the name later.](brand/screens/newborn.webp)

An answer is a practice check, not a government certificate. [What the answers mean](docs/answers.md)

## What it checks
Every record is first checked against the FHIR standard (release 4, called R4). Then it is checked against 42 Nigerian rules. Each rule has a reason and a source:

| Area | Rules | For example |
|---|---|---|
| [Identity, names and phones](packs/ng/rules.json) | 8 | A national ID with 10 digits. Twins on one phone are flagged, never refused |
| [Dates](packs/ng/rules.json) | 4 | A birth date in the future |
| [Places](packs/ng/rules.json) | 4 | A local government area in the wrong state |
| [Vaccines](packs/ng-immunisation/rules.json) | 7 | A dose dated before birth, or a vaccine that had expired |
| [Medicines](packs/ng-medicines/rules.json) | 7 | A medicine handed to a different patient |
| [Insurance claims](packs/ng-insurance/rules.json) | 8 | Cover that belongs to someone else |
| [Diagnosis and lab codes](packs/ng-codes/rules.json) | 3 | A mistyped code for a lab test (LOINC) |

The last rule tells you when a kind of record has no Nigerian rules yet. `harmattan rules` lists them all, each with its reason and source.

**With the national guides:** Nigeria is writing its own guide to FHIR. The draft of [Nigeria Core](https://digitalhealth-gov-ng.github.io/ng-core/en/) 0.1.0, which now covers [immunisation](https://digitalhealth-gov-ng.github.io/ng-core/en/immunization-artefacts.html), is built in. So is the older [NPHCDA immunisation guide](https://build.fhir.org/ig/Nigeria-FHIR-Community/NPHCDA-ImmunizationIG/) 0.9.0, for software that still uses it. A record that names one of their profiles is checked against it too. Harmattan works beside your FHIR server and does not replace it.

## Check every code change
If your project is on GitHub, Harmattan can check your test records each time somebody changes the software. Save this as `.github/workflows/harmattan.yml`, and put your invented records in `test-records`. Problems show on the lines that caused them.

```yaml
name: Health records
on: pull_request
permissions:
  contents: read
jobs:
  records:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
      - run: docker run --rm --network none -v "$PWD:/work:ro" -w /work ghcr.io/harmattan-fhir/harmattan:1.1.0 check test-records --github
```

[The full version, GitLab and Jenkins](deploy/README.md)

## Use it as an MCP server
Harmattan is also an MCP server. MCP (Model Context Protocol) is a common way for AI assistants, such as Claude, Cursor and Copilot, to use other tools. With it, an assistant that helps you write health software can check its own work. Harmattan's fixed rules give the answer, not the assistant.

Download Harmattan once:

```bash
docker pull ghcr.io/harmattan-fhir/harmattan:1.1.0
```

Then add this to your assistant's MCP settings:

```json
{
  "mcpServers": {
    "harmattan": {
      "command": "docker",
      "args": ["run", "-i", "--rm", "--network", "none", "--read-only", "ghcr.io/harmattan-fhir/harmattan:1.1.0", "agent"]
    }
  }
}
```

| MCP tool | What it does |
|---|---|
| `check_record` | Checks one record or a bundle |
| `explain_rule` | Says why a rule exists and how to fix what it found |
| `list_rules` | Lists every rule |
| `get_situation` | Gives a Nigerian situation to try on your software |
| `invent_patients` | Makes invented children to test with |
| `show_readiness` | Shows what saved reports prove, and what to do next |

The server is built with the official [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk). It runs on your computer over stdio, needs no internet, and can't change a record or a rule. The assistant's own AI service sees what you send, so use invented patients only. [More about AI assistants](docs/agents.md)

Harmattan is also [listed on Glama](https://glama.ai/mcp/servers/harmattan-fhir/harmattan), a directory of MCP servers, where you can read about its tools before you install it.

## More ways to use it
| You would like to | Go to |
|---|---|
| Practise for a failing exchange, with an app that only sends records | [The practice exchange](docs/practice-server.md) |
| Act out a clinic's bad days on your test system | [The clinic simulator](docs/clinic-simulator.md) |
| Prepare for certification | [The readiness report](docs/readiness.md) |
| Test OpenMRS | [The OpenMRS guide](deploy/openmrs.md) |
| Add rules for a programme or a state | [Rule packs](docs/rule-packs.md) |
| Check records from a Go program | [The Go library](docs/library.md) |

## Set it up for a team
A team page is one Harmattan that everyone opens in their browser, with sign-in and history. You can put it on your own server or with a cloud provider:

| Where | How |
|---|---|
| A Linux server | `sudo sh server.sh --host check.example.org` |
| Docker Compose | [`deploy/team.yml`](deploy/team.yml) |
| Kubernetes | [`deploy/kubernetes.yml`](deploy/kubernetes.yml) |
| Render | [Deploy to Render](https://render.com/deploy?repo=https://github.com/harmattan-fhir/harmattan) |
| Google Cloud Run | [Run on Google Cloud](https://deploy.cloud.run/?git_repo=https://github.com/harmattan-fhir/harmattan) |

Each one asks for a sign-in from the first minute. [Setup, updates and backup](docs/install.md)

## Why it exists
Health records are stored on servers, and a good server refuses a wrong record. We tested HAPI FHIR 9.0.0, a widely used open source server, with its default settings. It kept every unusual but real patient, which is right. It also kept 10 of 11 wrong records.

HAPI is not broken. A server only knows the rules it has been given, and nobody had given it Nigeria's.

## How it is built
![How Harmattan is built: five ways in, one core that checks a record against the health standard and the Nigerian rules, and one answer](docs/images/architecture.svg)

Harmattan is one program, with no database and no outside service. Its rules are kept in plain files that anyone can read, each with a source and a worked example. Fixed rules decide every answer, never an AI model. [Architecture](docs/architecture.md)

## Your records stay yours
Harmattan checks records on your own computer, or on your team's server if you share one. It works with no internet. Its reports name the part of a record that is wrong, never what it says about the patient. Only the tools that test another system send records, and only to the test system you name. Harmattan looks for updates only when you run `harmattan update`. [Security and privacy](docs/security.md)

## Help improve it
Harmattan is only as good as the situations it knows about. If you work in a Nigerian clinic, [tell us about one that software gets wrong](https://github.com/harmattan-fhir/harmattan/issues/new?template=1-situation.yml), with every personal detail changed. You don't need to write code.

- [How to contribute](CONTRIBUTING.md), with good first tasks. There is no agreement to sign
- [Roadmap](ROADMAP.md): what comes next, and what each plan waits for
- [How the project is run](GOVERNANCE.md)
- [Get help](.github/SUPPORT.md)
- [Report a security problem](.github/SECURITY.md) privately
- [Changelog](CHANGELOG.md)
- [Code of conduct](.github/CODE_OF_CONDUCT.md)

## Licence
Apache 2.0. The ward names in `packs/ng/wards.json.gz` come from GRID3 under CC BY-SA 4.0. See [`NOTICE`](NOTICE).
