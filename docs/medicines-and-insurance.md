# Medicines and insurance checks

A record can be written correctly and still give a medicine to the wrong patient, or claim on insurance that has ended. This page lists what Harmattan looks for in prescriptions, dispensing and insurance claims.

It only finds mistakes that the records themselves show, such as a medicine handed over after it expired. It never judges the treatment, the price or whether an insurer (HMO) should pay.

**Reject** is only for what cannot be true or is about the wrong person. Anything with an honest explanation is a **flag**.

## Medicines
These rules are in the pack `ng-medicines`. They read `Medication`, `MedicationRequest` (a prescription) and `MedicationDispense` (medicine handed over).

| Rule | Answer | Finds | Source |
|---|---|---|---|
| NG-MED-001 | reject | A barcode number (GTIN) with a wrong length or last digit | [GS1](https://www.gs1.org/services/how-calculate-check-digit-manually) |
| NG-MED-002 | reject | Medicine handed over after it expired | FHIR R4 meaning of the two dates; our judgement |
| NG-MED-003 | reject | A hand-over dated in the future | FHIR R4; our judgement |
| NG-MED-004 | flag | Handed over on a day before it was prescribed. A spoken order may be written later | FHIR R4; our judgement |
| NG-MED-005 | flag | Handed over with no batch number or expiry date | [NAFDAC traceability regulations 2024](https://nafdac.gov.ng/wp-content/uploads/Files/Resources/Regulations/REGULATIONS_2021/NAFDAC-Pharmaceutical-Products-Traceability-Regulations-2024.pdf), S.I. 49, regulations 5 and 12 |
| NG-MED-006 | reject | Handed to someone other than the person it was prescribed for | FHIR R4 meaning of `subject` |
| NG-MED-007 | flag | A prescription that does not say how to take it | Nigeria Core draft 0.1.0, which demands it |

## Insurance
These rules are in the pack `ng-insurance`. They read `Coverage` (a person's insurance) and `Claim` (a request for payment).

| Rule | Answer | Finds | Source |
|---|---|---|---|
| NG-INS-001 | reject | The cover used for payment belongs to somebody else | FHIR R4 meaning of `beneficiary` |
| NG-INS-002 | flag | Treatment on a day the cover was not running | FHIR R4: this date exists to check exactly that |
| NG-INS-003 | flag | A line that is not quantity times price. A co-payment may explain it | FHIR R4 formula, given as an example |
| NG-INS-004 | flag | A total that is not the sum of its lines | FHIR R4 meaning of `total` |
| NG-INS-005 | flag | An amount that is not in naira | Our judgement; every amount in the Nigeria Core draft is in naira |
| NG-INS-006 | flag | A line that points to a diagnosis the claim does not hold | FHIR R4 meaning of `diagnosisSequence` |
| NG-INS-007 | flag | A claim with no diagnosis | [NHIS guidelines, October 2005](https://nigeriahealthwatch.com/wp-content/themes/NigeriaHealthWatch/resources/772.pdf): the claim form holds a diagnosis code |
| NG-INS-008 | reject | A claim for treatment that has not happened yet. Requests for approval may be | FHIR R4 meaning of `use` |

## How it decides
- Records are compared only when they arrive together and the link leads to exactly one record. Otherwise the rule stays silent.
- Only the cover marked for payment (`focal`) is compared. A person may have several.
- Records marked as entered in error are not judged. Only a completed hand-over counts as one.
- Sums allow one kobo for each line. Lines that group other lines are not multiplied.
- A claim with no diagnosis gets NG-INS-007 once, not NG-INS-006 for every line.

## Limits
- A barcode number with a right last digit may still be fake. Only NAFDAC can say.
- NAFDAC lets some medicines go without tracing, such as those a pharmacist mixes. NG-MED-005 cannot tell, so it only flags.
- Approvals, eligibility and an HMO's replies are "not checked".
- `harmattan test` and `harmattan receive` cover patients and vaccines. Check medicines and claims with `harmattan check`.
