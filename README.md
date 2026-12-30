<p align="center">
  <a href="https://harmattan.iexotech.com">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="brand/logo/logo-on-dark.svg">
      <img src="brand/logo/logo.svg" alt="Harmattan" height="52">
    </picture>
  </a>
</p>

<h3 align="center">FHIR testing, built for Nigeria.</h3>

<p align="center">
  Catch bad health records before they reach production. See the line, the reason and the fix.
</p>

<p align="center">
  <a href="docs/start.md">Quick start</a> &nbsp;|&nbsp;
  <a href="docs/README.md">Documentation</a> &nbsp;|&nbsp;
  <a href="docs/install.md">Install and deploy</a> &nbsp;|&nbsp;
  <a href="docs/agents.md">AI agents</a> &nbsp;|&nbsp;
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

<p align="center">
  <a href="https://github.com/harmattan-fhir/harmattan/actions/workflows/ci.yml"><img src="https://github.com/harmattan-fhir/harmattan/actions/workflows/ci.yml/badge.svg?branch=main" alt="Test status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-Apache_2.0-46216D" alt="Apache 2.0 licence"></a>
  <img src="https://img.shields.io/badge/FHIR-R4-46216D" alt="FHIR R4">
</p>

![Harmattan marks the line where a vaccine dose is dated before the child was born, says why, and gives the fix](docs/images/showcase.png)

Harmattan is a free, open source FHIR R4 validator with 42 more checks for what goes wrong in Nigerian health data: a local government area in the wrong state, a dose dated before birth, a medicine recorded against the wrong patient. It also knows what is unusual but right, such as a baby with no name yet or twins on one phone.

It runs on your machine, in your pipeline and beside your coding agent. Nothing you check leaves your environment.

## Install
Linux and macOS:
```bash
curl -fsSL https://harmattan.iexotech.com/install.sh | sh
```
Windows, in PowerShell:
```powershell
irm https://harmattan.iexotech.com/install.ps1 | iex
```
Or build it here with Docker:
```bash
docker build -t harmattan:dev . && docker run --rm --network none harmattan:dev try
```
It is one program for software in any language. You don't need Go, Java or a FHIR server. The installer checks what it downloads and works offline too. If something is wrong, `harmattan doctor --fix` finds it and repairs what it safely can. [Every way to install](docs/install.md)

## Use it
```bash
harmattan try
```
```bash
harmattan check my-records
```
```bash
harmattan serve
```
```bash
harmattan demo
```
The first runs 46 Nigerian situations. The second checks your own test records, in [FHIR JSON or XML, CSV or Excel](docs/files.md). The third opens the checker in your browser. The last opens a [demo clinic](docs/demo-clinic.md) and a practice exchange. Use invented patients only.

![A child's record says Aninri is in Kaduna. Harmattan rejects it and marks the line. The state is corrected to Enugu, and the record is accepted.](docs/images/demo.gif)

<p align="center"><img src="brand/screens/terminal.webp" width="700" alt="harmattan check records. 2 things to fix. 4 records checked: 1 accept, 1 flag, 2 reject. Each problem says where, why and how to fix it."></p>

## See it at work
`harmattan demo` opens three pages. **Check** says whether a record is right. The **demo clinic** shows software using Harmattan all day. The **exchange** shows what happens to records when the national exchange fails.

Press **Play** and patients arrive one after another. Take the exchange down and see who loses a record.

| A wrong ID never leaves the clinic | Saved, but the answer was lost. Is that one patient or two? |
|---|---|
| ![The demo clinic's log. The newest line is a national ID with a digit missing. It is rejected and held for staff, with the fix beside it.](brand/screens/clinic.webp) | ![The practice exchange. An app's record was saved but the answer never came back. The log says it was not guarded, so sending it again could keep it twice.](brand/screens/exchange.webp) |

Then use your own system in place of either one:

| You have | Do this |
|---|---|
| **An app that sends records** | Point it at `http://localhost:4880/exchange/fhir` |
| **A server that receives records** | `harmattan demo --in-front-of http://localhost:8080/fhir --test-system` |

Use test systems only, never a live one. [How to connect your system](docs/demo-clinic.md#connect-your-own-system)

## What the answers mean
| Answer | Meaning |
|---|---|
| **Accept** | It passed the standard and the Nigerian rules |
| **Accept with a flag** | Usable now. Follow it up later |
| **Reject** | Fix it before using the record |
| **Not fully checked** | Harmattan could not tell, so it is never a pass |

A baby with no name yet is still a patient, so Harmattan accepts the record and flags the name for later:

![The checker. A baby has no name yet. The answer is Accept with a flag, and the fix is to register the baby now and add the name later.](brand/screens/newborn.webp)

An answer is a practice check, not a government certificate. [What the answers mean](docs/answers.md)

## What it checks
Every record is checked against FHIR R4 first, then against 42 Nigerian rules:

| Area | Rules | For example |
|---|---|---|
| [Identity, names and phones](packs/ng/rules.json) | 8 | A national ID with 10 digits. Twins on one phone are flagged, never refused |
| [Dates](packs/ng/rules.json) | 4 | A birth date in the future |
| [Places](packs/ng/rules.json) | 4 | A local government area in the wrong state |
| [Vaccines](packs/ng-immunisation/rules.json) | 7 | A dose dated before birth, or a vaccine that had expired |
| [Medicines](packs/ng-medicines/rules.json) | 7 | A medicine handed to a different patient |
| [Insurance claims](packs/ng-insurance/rules.json) | 8 | Cover that belongs to someone else |
| [Diagnosis and lab codes](packs/ng-codes/rules.json) | 3 | A mistyped LOINC number |

The last rule tells you when a kind of record has no Nigerian rules yet. `harmattan rules` lists them all, each with its reason and source.

**With the national guides:** the drafts of [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published) 0.1.0 and the [NPHCDA immunisation guide](https://build.fhir.org/ig/Nigeria-FHIR-Community/NPHCDA-ImmunizationIG/) 0.9.0 are built in. A record that names one of their profiles is checked against it too. Harmattan works beside your FHIR server and does not replace it.

## Check every pull request
Save this as `.github/workflows/harmattan.yml`, and put your invented records in `test-records`. Problems show on the lines that caused them.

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
      - run: docker run --rm --network none -v "$PWD:/work:ro" -w /work ghcr.io/harmattan-fhir/harmattan:1.0.0 check test-records --github
```

[The full version, GitLab and Jenkins](deploy/README.md)

## Find your way in
| You are | Start with |
|---|---|
| New here | [The demo clinic](docs/demo-clinic.md), to see everything at work with one command or one click |
| Building health software | [Check every code change](deploy/README.md) in GitHub, GitLab or Jenkins |
| Running a FHIR server | [Test it](deploy/README.md#2-against-a-running-test-system), then [play bad days at a clinic](docs/clinic-simulator.md) |
| Making an app that only sends records | [The practice exchange](docs/practice-server.md), which breaks on purpose |
| Using OpenMRS | [The OpenMRS guide](deploy/openmrs.md) |
| Leading a team | [One page for everyone](docs/shared.md), with sign-in, roles and history |
| Running a programme or a state | [Your own rules](docs/rule-packs.md), written as data |
| Writing Go | [The library](docs/library.md) |
| A coding agent, or working with one | [The MCP server](docs/agents.md) and [`AGENTS.md`](AGENTS.md) |
| Learning or teaching FHIR | [Eight short exercises](docs/exercises/README.md) |
| Working in a clinic | [Tell us what software gets wrong](https://github.com/harmattan-fhir/harmattan/issues/new?template=1-situation.yml). No code needed |

## Deploy it for a team
| Where | How |
|---|---|
| A Linux server | `sudo sh server.sh --host check.example.org` |
| Docker Compose | [`deploy/team.yml`](deploy/team.yml) |
| Kubernetes | [`deploy/kubernetes.yml`](deploy/kubernetes.yml) |
| Render | [Deploy to Render](https://render.com/deploy?repo=https://github.com/harmattan-fhir/harmattan) |
| Google Cloud Run | [Run on Google Cloud](https://deploy.cloud.run/?git_repo=https://github.com/harmattan-fhir/harmattan) |

Each asks for sign-in from the first minute. [Setup, updates and backup](docs/install.md)

## Why it exists
We tested HAPI FHIR 9.0.0, a widely used open source server, with its default settings. It kept every unusual but real patient, which is right. It also kept 10 of 11 wrong records.

HAPI is not broken. A server only knows the rules it has been given, and nobody had given it Nigeria's.

## How it is built
![How Harmattan is built: five ways in, one core that checks a record against the health standard and the Nigerian rules, and one answer](docs/images/architecture.svg)

One Go program, with no database and no outside service. Rules are data, each with a source and a worked example. Fixed rules decide every answer, never an AI model. [Architecture](docs/architecture.md)

## Your records stay yours
Checking works offline. Reports, errors and logs name the part of a record, never what it says. Only the commands that test a server send records, and those are invented. Harmattan looks for updates only when you run `harmattan update`. [Security and privacy](docs/security.md)

## Help improve it
The most useful thing you can send is a situation from a Nigerian clinic that Harmattan doesn't cover, with every personal detail changed.

- [How to contribute](CONTRIBUTING.md), with good first tasks. There is no agreement to sign
- [Roadmap](ROADMAP.md): what comes next, and what each plan waits for
- [How the project is run](GOVERNANCE.md)
- [Get help](.github/SUPPORT.md)
- [Report a security problem](.github/SECURITY.md) privately
- [Changelog](CHANGELOG.md)
- [Code of conduct](.github/CODE_OF_CONDUCT.md)

## Licence
Apache 2.0. The ward names in `packs/ng/wards.json.gz` come from GRID3 under CC BY-SA 4.0. See [`NOTICE`](NOTICE).
