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
  <a href="https://github.com/ikechukwuifeanyi/harmattan/actions/workflows/ci.yml"><img src="https://github.com/ikechukwuifeanyi/harmattan/actions/workflows/ci.yml/badge.svg?branch=main" alt="Test status"></a>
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
The installer checks what it downloads and works offline too. If something is wrong, `harmattan doctor --fix` finds it and repairs what it safely can. [Every way to install](docs/install.md)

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
The first runs 46 Nigerian situations. The second checks your own test records. The third opens the checker in your browser. Use invented patients only.

![A child's record says Aninri is in Kaduna. Harmattan rejects it and marks the line. The state is corrected to Enugu, and the record is accepted.](docs/images/demo.gif)

<p align="center"><img src="brand/screens/terminal.webp" width="700" alt="harmattan check records. 2 things to fix. 4 records checked: 1 accept, 1 flag, 2 reject. Each problem says where, why and how to fix it."></p>

| Answer | Meaning |
|---|---|
| **Accept** | It passed the standard and the Nigerian rules |
| **Accept with a flag** | Usable now. Follow it up later |
| **Reject** | Fix it before using the record |
| **Not fully checked** | Harmattan could not tell, so it is never a pass |

An answer is a practice check, not a government certificate. [What the answers mean](docs/answers.md)

## Find your way in
| You are | Start with |
|---|---|
| Building health software | [Check every code change](deploy/README.md) in GitHub, GitLab or Jenkins |
| Running a FHIR server | [Test it](deploy/README.md#2-against-a-running-test-system), then [play bad days at a clinic](docs/clinic-simulator.md) |
| Making an app that only sends records | [The practice exchange](docs/practice-server.md), which breaks on purpose |
| Using OpenMRS | [The OpenMRS guide](deploy/openmrs.md) |
| Leading a team | [One page for everyone](docs/shared.md), with sign-in, roles and history |
| Running a programme or a state | [Your own rules](docs/rule-packs.md), written as data |
| Writing Go | [The library](docs/library.md) |
| A coding agent, or working with one | [The MCP server](docs/agents.md) and [`AGENTS.md`](AGENTS.md) |
| Learning or teaching FHIR | [Eight short exercises](docs/exercises/README.md) |
| Working in a clinic | [Tell us what software gets wrong](https://github.com/ikechukwuifeanyi/harmattan/issues/new/choose). No code needed |

## Deploy it for a team
| Where | How |
|---|---|
| A Linux server | `sudo sh server.sh --host check.example.org` |
| Docker Compose | [`deploy/team.yml`](deploy/team.yml) |
| Kubernetes | [`deploy/kubernetes.yml`](deploy/kubernetes.yml) |
| Render | [Deploy to Render](https://render.com/deploy?repo=https://github.com/ikechukwuifeanyi/harmattan) |
| Google Cloud Run | [Run on Google Cloud](https://deploy.cloud.run/?git_repo=https://github.com/ikechukwuifeanyi/harmattan) |

Each asks for sign-in from the first minute. [Setup, updates and backup](docs/install.md)

## Why it exists
A record can pass every FHIR check and still be wrong for the patient. A standard server only knows the rules it has been given, and Nigeria's are not among them. Harmattan adds them, and catches the mistake before the record reaches production.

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
