# Quick start

This guide takes you from nothing to your first answer in a few minutes. By the end you will have seen Harmattan check invented patients, and checked a record of your own.

You need Docker, a free program that runs other programs in a sealed box, and a copy of this project. If you would rather not use Docker, [install Harmattan directly](#without-docker). There is no account to make, and your records stay on your computer.

New to all this? [What is Harmattan?](what-is-harmattan.md) explains it without technical words.

## 1. Build it once
Open a terminal in the project folder and run:
```bash
docker build -t harmattan:dev .
```
This prepares Harmattan on your computer. The first time takes a few minutes.

## 2. See it work
```bash
docker run --rm --network none harmattan:dev try
```
Harmattan comes with invented patients based on real situations in Nigerian clinics: a baby with no name yet, twins who share one phone number, a claim for the wrong patient. This command checks all of them and shows each answer with its reason. `--network none` turns the internet off, so you can see that nothing is sent.

## 3. Open the checker
```bash
docker run --rm -p 127.0.0.1:4880:4880 harmattan:dev
```
Now open http://localhost:4880 in your browser. The checker is a page where you paste a record, drop a file or open one. Every record gets its own answer, and choosing a record shows only its problems. If you have nothing to check yet, try the sample register or pick an example on the left.

When you change a record, the old answer fades until you check again. Ctrl+Enter does that too. **Tidy up** puts each part of a record on its own line, and changes nothing in it.

**Demo clinic**, at the top of the page, shows a pretend clinic using Harmattan. [Read more about it](demo-clinic.md).

## 4. Check your own test records
Put your test records in a folder named `my-records`, then run:
```bash
docker run --rm --network none -v "$PWD/my-records:/data:ro" harmattan:dev check /data
```
Harmattan reads FHIR files, and patient or vaccine registers in Excel or CSV. [See which files work](files.md). Use invented patients only, never real ones.

## Read your first answer
Below is one child's record in FHIR, the way software writes it. You don't need to read all of it. Look at the last line: the address says Aninri is in Kaduna (`KD`), but Aninri is in Enugu.

Harmattan rejects the record, marks that line and says what to correct. The second version has the right state (`EN`), and it is accepted.

```json try "Wrong state"
{
  "resourceType": "Patient",
  "meta": { "security": [{ "system": "http://terminology.hl7.org/CodeSystem/v3-ActReason", "code": "HTEST" }] },
  "name": [{ "family": "Okafor", "given": ["Adaeze"] }],
  "gender": "female",
  "birthDate": "2026-02-01",
  "identifier": [{ "system": "https://clinic.example.org/numbers", "value": "C-0412" }],
  "address": [{ "district": "en-aninri", "state": "KD" }]
}
```
```json try "Corrected"
{
  "resourceType": "Patient",
  "meta": { "security": [{ "system": "http://terminology.hl7.org/CodeSystem/v3-ActReason", "code": "HTEST" }] },
  "name": [{ "family": "Okafor", "given": ["Adaeze"] }],
  "gender": "female",
  "birthDate": "2026-02-01",
  "identifier": [{ "system": "https://clinic.example.org/numbers", "value": "C-0412" }],
  "address": [{ "district": "en-aninri", "state": "EN" }]
}
```

## Where next
| If you would like to | Go to |
|---|---|
| Understand the four answers | [What the answers mean](answers.md) |
| Check a register from Excel | [File types](files.md) |
| Check every change your developers make | [Put Harmattan to work](../deploy/README.md) |
| Test a system that receives records | [Test a running system](../deploy/README.md#2-against-a-running-test-system) |
| Test an app that only sends records | [Practice server](practice-server.md) |
| Give your team one shared page | [One Harmattan for a team](shared.md) |

## Without Docker
One command installs Harmattan on Linux, macOS or Windows. It can also be installed on a computer with no internet. [Install and deploy](install.md) has the steps.

Then use these in place of the Docker commands above:
| Step | Command |
|---|---|
| See it work | `harmattan try` |
| Open the checker | `harmattan serve` |
| Check your own test records | `harmattan check my-records` |

If you write Go, version 1.26.12 or later can build it: `go build -o bin/harmattan ./cmd/harmattan`.
