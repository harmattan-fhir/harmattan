# What the answers mean

Harmattan gives every record one of four answers. This page explains what each one means and what to do next.

The answers come from fixed, written rules, and no AI model decides. The same records, checked together on the same day with the same rules, always get the same answers. The day matters because some rules look at dates. The other records matter because some rules compare them, such as two patients who share a phone number.

| Answer | What it means | What to do |
|---|---|---|
| **Accept** | Harmattan found nothing wrong. The record passed its checks for FHIR, for any national guide it names, and for the Nigerian rules | Nothing |
| **Accept with a flag** | The record can be used now, but something is unusual | Use it, and follow up later |
| **Reject** | Something is wrong, and it could mislead whoever reads the record | Fix it before using the record |
| **Not fully checked** | Harmattan could not finish checking, so it doesn't know | Never treat it as a pass |

## Unusual is not wrong
Real life is untidy. Some true records look odd, and refusing them would turn real patients away. So Harmattan keeps two answers apart: a **flag** is for a record that is probably true but unusual, and a **reject** is for one that can't be right.

Compare these three babies. The first has no name yet, the second is recorded as born in 2031, and the third has nothing to fix.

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

The first baby is real and may need care today. If software refuses the record, staff have to invent a name to continue, and the invented name often stays.

## When Nigeria's draft guides are stricter
Nigeria is writing its own guide to FHIR, called Nigeria Core. As written today, the draft refuses a newborn with no name, a person with one name and a patient with no ID.

The older immunisation guide, 0.9.0, refuses the same patients. It also refuses a dose with no batch number or expiry date, such as one copied from an old paper card. Nigeria Core accepts that dose.

FHIR itself allows all of these, and clinics meet them every day. Harmattan accepts them with a flag.

## When it says "not fully checked"
Harmattan has Nigerian rules for patients, vaccine doses, medicines, prescriptions, dispensing, insurance cover and claims. For any other kind of record, or when something stops the check, it says so rather than guess.

**For developers:** a record of another kind can still be checked against the national draft, [Nigeria Core](https://digitalhealth-gov-ng.github.io/ng-core/en/). Name the guide's description of that record in `meta.profile`:
```json
{"resourceType": "Flag", "meta": {"profile": ["https://fhir-ig.digitalhealth.gov.ng/StructureDefinition/ng-flag"]}}
```
The guide is a draft, version 0.1.0. Harmattan holds the copy published on 20 December 2026.

That edition renamed the vaccine code list from `ng-vaccine-local` to `ng-vaccine-local-cs`. A dose that names the guide with the old address is refused, and the answer gives the new one.

Codes from lists Harmattan does not hold, such as SNOMED CT and LOINC, get a flag.

An answer is a practice check, not a government certificate.

## If you disagree
A rule can be wrong, or can miss something that clinics see every day. We want to know, and you don't need to be technical to tell us. We look at the rule again each time.

1. In the checker, open **Disagree with this answer?** under the answer. Choose the answer you think is right, say why, and press **Write my report**.
2. Read the report and copy it. It uses an invented example, and nothing has been sent.
3. Open the GitHub form from the link beside it, paste the report and submit it. You need a free GitHub account.

Anyone can read the form once it is posted, so leave out real names, numbers and places. Harmattan tries to stop phone numbers, national IDs and email addresses, but it can miss some, and it can't recognise a name or a place. Read everything before you post it.

From a terminal, [`harmattan wrong`](commands.md#wrong) does the same. If Harmattan accepted a record it should have refused, [fill in the form](https://github.com/harmattan-fhir/harmattan/issues/new?template=2-wrong-rule.yml) and describe it in your own words.

## In a pipeline
When Harmattan runs inside a developer's automatic checks, it ends with a number that other tools understand:

| Exit code | Meaning |
|---|---|
| 0 | Nothing to fix |
| 1 | Something to fix |
| 2 | It could not check fully |

Let 1 and 2 stop the build.
