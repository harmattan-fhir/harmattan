# Roadmap

What we plan to build next, why it matters and what each plan is waiting for. It is for people who use Harmattan and people who would like to help.

Checked on 29 December 2026.

## Next

Work that can start now, in this order.

### Rules for more kinds of record

Let rules read visits, procedures, lab samples and patient summaries. Today the 42 Nigerian rules read seven kinds of record, such as patients, vaccines and claims.

- **Why:** The draft national guide, [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published), already describes these records.
- **How to help:** [Tell us](https://github.com/harmattan-fhir/harmattan/issues/new?template=4-idea.yml) which record your clinic or software exchanges most.

### Dates and identity

Find a death dated before birth, care recorded after death, and two people with the same National Identification Number.

- **Why:** A mix-up here puts care on the wrong person. [FHIR defines these dates](https://hl7.org/fhir/R4/patient-definitions.html), and [NIMC gives each person one number](https://nimc.gov.ng/nin-tokenization/).

### Real diagnosis codes on claims

Say clearly when a claim is refused because of the draft national guide, and not because of your software.

- **Why:** The draft claim record accepts only FHIR's [sample list of seven codes](https://hl7.org/fhir/R4/valueset-icd-10.html), so a real ICD-10 or ICD-11 code is refused.

### Codes and units

Find a procedure with no national code, a mistyped SNOMED CT number, and a vital sign in the wrong unit.

- **Why:** The [Nigeria Digital Health Architecture](https://www.digitalhealth.gov.ng/relevant-documents) names the codes on page 22, and [FHIR sets the units](https://hl7.org/fhir/R4/observation-vitalsigns.html).

### Checks for national servers

Test whether a server answers the way the draft national guide asks.

- **Why:** [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published) lists what a server should support.

### Evidence for each requirement

Show which situations cover each national requirement, and save it as a file to share with a buyer. It gives evidence, never a score.

- **Why:** [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published) plans for software makers to assess their own work and show evidence.

### OpenMRS from start to finish

Run the OpenMRS guide on a working system and keep it tested.

- **Why:** [OpenMRS](https://github.com/openmrs/openmrs-module-fhir2) already shares its records as FHIR.
- **How to help:** [Tell us](https://github.com/harmattan-fhir/harmattan/issues/new?template=4-idea.yml) how your OpenMRS is set up. Never send a real record.

## Needs an expert

We can build these once someone who does the work agrees the design.

### Vaccine ages and dose numbers

Point out a dose given before the schedule's age, or a dose number that doesn't match the vaccine. Never refuse a late vaccine.

- **Why:** The draft [national immunisation guide](https://build.fhir.org/ig/Nigeria-FHIR-Community/NPHCDA-ImmunizationIG/health-interventions-recommendations.html) gives an age for each dose.
- **How to help:** We need a nurse or doctor who runs immunisation.

### Lab samples and results

Point out a sample received before it was collected, or a result with no value and no reason.

- **Why:** [FHIR records both times](https://hl7.org/fhir/R4/specimen-definitions.html), but some results have no value for good reasons.
- **How to help:** We need a laboratory scientist.

### Electronic prescriptions

Point out an electronic prescription with no date or prescriber, or one filled after six months.

- **Why:** The [Electronic Pharmacy Regulations 2026](https://pcn.gov.ng/wp-content/uploads/2026/04/Electronic-Pharmacy-Regulation-2026-B81-108.pdf) set these rules for electronic pharmacies.
- **How to help:** We need a pharmacist.

## Waiting

These depend on someone else. We start when it happens.

### A run against the national sandbox

Test each release on the system that Nigerian software will connect to.

- **Why:** The [Nigeria Digital Health Architecture](https://www.digitalhealth.gov.ng/relevant-documents) plans a sandbox and test cases on page 46.
- **Starts when:** The national programme opens sign-up, with test cases.

### Facility numbers

Check that a clinic or hospital's number is written correctly.

- **Why:** The [national facility registry](https://www.hfr.fmohconnect.gov.ng/developers) shows numbers in two styles in its examples.
- **Starts when:** One national format is approved.

### NAFDAC, HMO and licence numbers

Check the shape of these numbers. We won't guess a format, because a wrong guess refuses real people.

- **Why:** They appear in [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published), but we found no public rule for how each is written.
- **Starts when:** The body that issues each number shares its format.

### Serial numbers on medicines

Follow one pack from the maker to the patient. Harmattan checks batch and expiry today.

- **Why:** [NAFDAC's tracing directive](https://nafdac.gov.ng/wp-content/uploads/Files/Resources/Regulatory_Directive/2025-2030/Regulatory-Directive-on-the-Enforcement-of-the-Pharmaceutical-Products-Traceability-Regulations-2024.pdf) applies to product approvals from January 2027, starting with narcotics and controlled medicines.
- **Starts when:** There is an agreed place for the serial number in a FHIR record.

### A practice insurer

Send a claim and get an approval, a query or a refusal to test against.

- **Why:** [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published) has claim records in draft.
- **Starts when:** The national claim records are final.

### HIV, TB and malaria programmes

Check the records these programmes report.

- **Why:** [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published) has some of the codes, but not yet the records.
- **Starts when:** A programme shares its data definitions and a clinician joins the work.

### A second African country

Use the same engine with another country's rules, written by people who work there.

- **Why:** A [regional testing lab](https://helina.africa/?p=5145) hosted in Rwanda is working on shared standards for African health software.
- **Starts when:** A partner in that country joins, with public rules to follow.

## How this page changes

We check the sources and update this page before each release. Finished work moves to the [changelog](https://github.com/harmattan-fhir/harmattan/blob/main/CHANGELOG.md).

We give an order and no dates, because many plans depend on other people. To suggest or question a plan, [share your idea](https://github.com/harmattan-fhir/harmattan/issues/new?template=4-idea.yml). The maintainers decide, and say why on the issue.

## How a rule gets in

There is no fixed number of rules. Each one needs a public source, a Nigerian situation that shows it, and an answer that can be read from the record itself.

## What we won't build

- Checks on doses, medicine interactions or treatment. Those are decisions for a clinician.
- A certificate, a score or legal advice.
- A rule that refuses a person for having no National Identification Number.
- A check that a number is real. Only the body that issued it can say.
- Decisions made by AI.
