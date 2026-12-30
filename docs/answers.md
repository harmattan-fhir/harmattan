# What the answers mean

Every record gets one of four answers. Fixed rules decide; no AI model does.

| Answer | What it means | What to do |
|---|---|---|
| **Accept** | It passed the FHIR standard, any guide it names, and the Nigerian rules | Nothing |
| **Accept with a flag** | It is usable now, and something needs a look | Use it, and follow up later |
| **Reject** | Something is wrong enough to mislead | Fix it before using the record |
| **Not fully checked** | Harmattan could not tell | Never treat it as a pass |

## Unusual is not wrong
A flag is for a true record that looks odd. A reject is for a record that would mislead someone. Compare these three.

```json try "No name yet"
{
  "resourceType": "Patient",
  "meta": { "security": [{ "system": "http://terminology.hl7.org/CodeSystem/v3-ActReason", "code": "HTEST" }] },
  "name": [{ "family": "Okafor" }],
  "gender": "female",
  "birthDate": "2026-12-24",
  "identifier": [{ "system": "https://clinic.example.org/numbers", "value": "C-0412" }]
}
```
```json try "Born in 2031"
{
  "resourceType": "Patient",
  "meta": { "security": [{ "system": "http://terminology.hl7.org/CodeSystem/v3-ActReason", "code": "HTEST" }] },
  "name": [{ "family": "Okafor", "given": ["Adaeze"] }],
  "gender": "female",
  "birthDate": "2031-12-24",
  "identifier": [{ "system": "https://clinic.example.org/numbers", "value": "C-0412" }]
}
```
```json try "Nothing to fix"
{
  "resourceType": "Patient",
  "meta": { "security": [{ "system": "http://terminology.hl7.org/CodeSystem/v3-ActReason", "code": "HTEST" }] },
  "name": [{ "family": "Okafor", "given": ["Adaeze"] }],
  "gender": "female",
  "birthDate": "2026-12-24",
  "identifier": [{ "system": "https://clinic.example.org/numbers", "value": "C-0412" }]
}
```

The first baby is real and may need care today. Refusing the record pushes staff to invent a name, and the false name then stays.

## Where a record is unusual, and Nigeria's draft guides refuse it
Nigeria's draft guides, Nigeria Core and Immunisation 0.9.0, refuse unnamed newborns, single names and patients with no ID. The immunisation guide also refuses old paper cards. The FHIR standard allows them, and clinics meet them every day, so Harmattan flags them.

## When it says "not fully checked"
This happens when a record is of a kind Harmattan has no Nigerian rules for, or something stopped the check. It has rules for patients, vaccine doses, medicines, prescriptions, dispensing, insurance cover and claims.

For any other kind, name its [Nigeria Core](https://github.com/digitalhealth-gov-ng/Nigeria-Core) profile in `meta.profile`. Harmattan holds that guide and checks the record against it:
```json
{"resourceType": "Flag", "meta": {"profile": ["https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/ng-flag"]}}
```
The guide is a draft, version 0.1.0. Harmattan holds the copy published on 20 December 2026.

That edition renamed the vaccine code list from `ng-vaccine-local` to `ng-vaccine-local-cs`. A dose that names the guide with the old address is refused, and the answer gives the new one.

Codes from lists Harmattan does not hold, such as SNOMED CT and LOINC, get a flag.

An answer is a practice check, not a government certificate.

## If you disagree
A rule can be wrong, or can miss something clinics see every day. Tell us, and we look at the rule again.

1. In the checker, open **Disagree with this answer?** under the answer. Choose the answer you think is right, say why, and press **Write my report**.
2. Read the report and copy it. It uses an invented example, and nothing has been sent.
3. Open the GitHub form from the link beside it, paste the report and submit it. You need a free GitHub account.

Anyone can read the form once it is posted, so leave out real names, numbers and places. Harmattan tries to stop phone numbers, national IDs and email addresses, but it can miss some, and it can't recognise a name or a place. Read everything before you post it.

From a terminal, [`harmattan wrong`](commands.md#wrong) does the same. If Harmattan accepted a record it should have refused, [fill in the form](https://github.com/harmattan-fhir/harmattan/issues/new?template=2-wrong-rule.yml) and describe it in your own words.

## In a pipeline
| Exit code | Meaning |
|---|---|
| 0 | Nothing to fix |
| 1 | Something to fix |
| 2 | It could not check fully |

Let 1 and 2 stop the build.
