# Quick start

Run your first FHIR check in a few minutes. You need Docker and a copy of this project. There is no account, and your data stays on your machine.

## 1. Build it once
```bash
docker build -t harmattan:dev .
```

## 2. See it work
```bash
docker run --rm --network none harmattan:dev try
```
This runs every built-in case: a baby with no name yet, twins on one phone, a claim for the wrong patient. Each shows the answer and the reason.

## 3. Open the checker
```bash
docker run --rm -p 127.0.0.1:4880:4880 harmattan:dev
```
Open http://localhost:4880. Paste your own records, drop a file, or open one, and every record gets its own answer. Choose a record to see only its problems. To see how it works first, try a sample register or pick an example on the left.

Change anything and the old answer fades until you check again. Ctrl+Enter does that too. **Tidy up** only puts each field on its own line; nothing in the record changes.

Choose **Demo clinic** at the top to see a pretend clinic system use Harmattan. [More about it](demo-clinic.md)

## 4. Check your own test records
```bash
docker run --rm --network none -v "$PWD/my-records:/data:ro" harmattan:dev check /data
```
Use made-up patients only. FHIR in JSON or XML works, and so do registers in CSV or Excel. [File types](files.md)

## Read your first answer
This child's address is wrong. Aninri is in Enugu, and the record says Kaduna.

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
| You have | Go to |
|---|---|
| Records in files, or a register in Excel | [File types](files.md) |
| A FHIR test server | [Test a running system](../deploy/README.md) |
| An app that only sends records | [Practice server](practice-server.md) |
| A team or a server | [Install and deploy](install.md) |
| A build pipeline | [Put Harmattan to work](../deploy/README.md) |
| An AI agent | [AI agents](agents.md) |

## Without Docker
One command installs Harmattan on Linux, macOS or Windows, and works offline too. See [Install and deploy](install.md).

With Go 1.26.12 or later, you can also run `go build -o bin/harmattan ./cmd/harmattan`.
