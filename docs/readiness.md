# Get ready for certification

Nigeria plans to certify health software before it may connect to national systems. The readiness report helps you prepare. It lists what the published documents ask for, and shows what your software can already prove, what failed, what has not been tested and what only you can show.

It is for software makers, and for the hospitals, programmes and states that buy from them. It is a practice check, not a certificate or legal advice. It gives no score, because one number would hide what is missing.

## Run it
The report is made from checks you have already run. First check your records, then test your software on a test system. Save each report.

```bash
harmattan check my-records --json > check.json
```
```bash
harmattan test https://test.example.org/fhir --test-system --json > test.json
```
```bash
harmattan simulate https://test.example.org/fhir --test-system --json > simulate.json
```
```bash
harmattan ready check.json test.json simulate.json
```
Add `--html ready.html` to share it. If your software only sends records, use a report from `harmattan receive` in place of the two tests. With no reports, `harmattan ready` lists everything below.

## Read the answer
The first line is the one thing to do next. Failures come first, starting with what is already in force.

| Result | Meaning |
|---|---|
| **Shown** | The reports hold evidence for it, and nothing in them failed |
| **Failed** | A rule or test found a problem, even if the rest passed |
| **Not tested** | There is no evidence yet, or a check did not finish |
| **Yours to prove** | Harmattan can't see it. The report says what to keep and who asks for it |

The exit code is 1 when something failed and 2 when the reports showed nothing.

## What is asked
| Code | Requirement | Where it is written | Who shows it |
|---|---|---|---|
| `REQ-FHIR-001` | Records are valid FHIR R4 | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-FHIR-002` | Records follow the national profiles | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-001` | Patients | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-002` | Diagnoses | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-003` | Vital signs and results | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-004` | Allergies | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-005` | Prescriptions and vaccines | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-006` | Procedures | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-007` | Visits and referrals | Nigeria Digital Health Architecture, page 21 | Harmattan |
| `REQ-REC-008` | Patient summary | Nigeria Digital Health Architecture, page 33 | Harmattan |
| `REQ-REC-009` | Insurance claims | Nigeria Digital Health Architecture, page 18 | Harmattan |
| `REQ-CODE-001` | Diagnoses use a national code list | Nigeria Digital Health Architecture, page 22 | Harmattan |
| `REQ-CODE-002` | Lab results use a national code list | Nigeria Digital Health Architecture, page 22 | Harmattan |
| `REQ-CODE-003` | Procedures use a national code list | Nigeria Digital Health Architecture, page 22 | You |
| `REQ-SYS-001` | A save happens fully or not at all | Nigeria Core 0.1.0, server requirements | Harmattan |
| `REQ-SYS-002` | Sending twice makes one record | Nigeria Core 0.1.0, server requirements | Harmattan |
| `REQ-SYS-003` | An old edit can't replace a newer one | Nigeria Core 0.1.0, server requirements | Harmattan |
| `REQ-DATA-001` | Data is accurate and complete | Data protection directive (GAID) 2025, notes on section 24(1)(e) of the Act | Harmattan |
| `REQ-DATA-002` | Medicines can be traced by batch and expiry | Pharmaceutical Products Traceability Regulations 2024, regulations 5 and 12 | Harmattan |
| `REQ-DATA-003` | People can have mistakes corrected | Data protection directive (GAID) 2025, article 36 | You |
| `REQ-ORG-001` | A data protection impact assessment is done | Data protection directive (GAID) 2025, article 28 | You |
| `REQ-ORG-002` | Patients' consent is respected | Nigeria Digital Health Architecture, pages 33 and 35 | You |
| `REQ-ORG-003` | The software passes a security test | Nigeria Digital Health Architecture, page 46 | You |
| `REQ-ORG-004` | The software is certified to connect | Nigeria Digital Health Architecture, pages 19, 46 and 47 | You |

## Where it comes from
Last checked on 29 December 2026. The words above are ours; follow the links for the official text.

| Source | Owner | Status | Starts |
|---|---|---|---|
| [Nigeria Digital Health Architecture](https://www.digitalhealth.gov.ng/relevant-documents) | Federal Ministry of Health and Social Welfare | Plan | No date yet |
| [Nigeria Core 0.1.0](https://github.com/digitalhealth-gov-ng/ng-core/tree/published) | Nigeria Digital in Health Initiative | Draft | No date yet |
| [Data protection directive (GAID) 2025](https://ndpc.gov.ng/wp-content/uploads/2025/07/NDP-ACT-GAID-2025-MARCH-20TH.pdf) | Nigeria Data Protection Commission | In force | Now |
| [Pharmaceutical Products Traceability Regulations 2024](https://nafdac.gov.ng/wp-content/uploads/Files/Resources/Regulations/REGULATIONS_2021/NAFDAC-Pharmaceutical-Products-Traceability-Regulations-2024.pdf) | NAFDAC | In force | 1 January 2027, as reported by [NAFDAC directive, July 2026](https://nafdac.gov.ng/wp-content/uploads/Files/Resources/Regulatory_Directive/2025-2030/Regulatory-Directive-on-the-Enforcement-of-the-Pharmaceutical-Products-Traceability-Regulations-2024.pdf) |
| [National Telemedicine Guidelines 2026](https://fmino.gov.ng/national-council-on-health-approves-2026-national-telemedicine-guidelines/) | National Council on Health | Approved | No date yet |
| [National Guideline for Cloud Computing in Nigeria 2026](https://nitda.gov.ng/documents/national-guideline-for-cloud-computing-in-nigeria) | NITDA | Approved | 1 January 2027, as reported by [NITDA guideline, section 5](https://nitda.gov.ng/docs/national-guideline-for-cloud-computing-in-nigeria.pdf) |
| [National Software Quality Assurance Framework](https://nitda.gov.ng/docs/national-software-testing-guideline.pdf) | NITDA | Approved | Second quarter of 2027, as reported by [CIO Africa](https://cioafrica.co/nigeria-to-require-independent-software-testing-for-government-it-projects-from-2027/) |
| [E-Health (Establishment) Bill, 2026 (SB 758)](https://placng.org/i/wp-content/uploads/2026/07/Senate-order-paper-Wednesday-8th-July-2026.pdf) | Senate of Nigeria | Bill, not law | No date yet |

Only sources with a row in the first table are tested. The others are listed so that you can see them coming.

## Codes for diagnoses and lab results
The architecture names ICD-11 and LOINC, or SNOMED CT if the country can afford it. Many clinics still use other lists, so these rules only flag.

| Rule | Answer | Finds |
|---|---|---|
| NG-DIAG-001 | flag | A diagnosis with no ICD-11 or SNOMED CT code |
| NG-LAB-001 | flag | A lab result with no LOINC or SNOMED CT code |
| NG-LAB-002 | flag | A LOINC number whose last digit is wrong, often because two digits were swapped |

Harmattan does not hold these lists. It sees that a code names one of them, and that a LOINC number adds up. It can't tell whether the code is the right one.

## Limits
- It speaks only for the files and the test system you gave it. It can't tell who made them.
- Every report must come from the same rules as this copy of Harmattan. If not, it asks you to make the report again.
- It reads record kinds, rule codes and results. It never repeats a file name or an address.
- Security, privacy and most of what your software does for its users are yours to prove.
- Official texts change. A new release of Harmattan carries the new list, and nothing is looked up while it runs.
