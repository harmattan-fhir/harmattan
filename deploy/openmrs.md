# Testing an OpenMRS system

OpenMRS is an open source medical record system used in many clinics. This guide shows how to test yours with Harmattan, to see what it does with a baby who has no name yet, or a vaccine dose sent twice.

You need someone who can sign in to OpenMRS as an administrator, and to its database. These steps were run on OpenMRS 2.8.10 with its [FHIR2 module](https://github.com/openmrs/openmrs-module-fhir2) 4.3.0, signed in as an administrator. Your version may differ.

Use a test copy only. Harmattan writes invented patients, then deletes them. OpenMRS keeps a deleted patient as voided, so they stay in the database.

1. Open `https://your-test-openmrs/openmrs/ws/fhir2/R4/metadata`. It should answer without a sign-in, and lists what that system supports.
2. Let OpenMRS keep the patient's NIN, as [Keeping the NIN](#keeping-the-nin) shows. Without it, OpenMRS refuses every patient Harmattan sends.
3. For vaccine doses, the module reads two global properties: `fhir2.immunizationsEncounterTypeUuid` and `fhir2.administeringEncounterRoleUuid`. See their values at `https://your-test-openmrs/openmrs/ws/rest/v1/systemsetting?q=fhir2.` and check that both point to things that exist in your system. The default values may not.
4. Make a test user who may add, read and delete patients and doses. Put its sign-in in a file only you can read, as `Basic ` followed by `name:password` in base64. Then run:
```bash
HARMATTAN_AUTH_FILE=openmrs-auth.txt harmattan test https://your-test-openmrs/openmrs/ws/fhir2/R4 --test-system --html openmrs.html
```
```bash
HARMATTAN_AUTH_FILE=openmrs-auth.txt harmattan simulate https://your-test-openmrs/openmrs/ws/fhir2/R4 --test-system
```

## Keeping the NIN
Harmattan sends the NIN with the system `https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs`. OpenMRS drops any identifier whose system it does not know, then refuses the patient with "Select a preferred identifier".

To stop that, add an identifier type named `NIN`:
```bash
curl -u name:password -H 'Content-Type: application/json' -d '{"name":"NIN","description":"National Identification Number"}' https://your-test-openmrs/openmrs/ws/rest/v1/patientidentifiertype
```
Then link the system to it in the database, since OpenMRS has no screen or web call for this:
```sql
INSERT INTO fhir_patient_identifier_system (patient_identifier_type_id, url, name, creator, date_created, uuid)
SELECT patient_identifier_type_id, 'https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs', 'NIN', 1, NOW(), UUID()
FROM patient_identifier_type WHERE name = 'NIN';
```

## Reading the result
- "Not tested" means the ordinary child and their dose were not both kept, so nothing else was judged. If the patient was refused, look at [Keeping the NIN](#keeping-the-nin) first.
- OpenMRS cannot keep a dose from Harmattan yet. It needs the dose to name a visit of that patient's, and a vaccine code that is the id of an OpenMRS concept, with no system. Harmattan sends neither, so OpenMRS answers "No encounter was specified for this request" and every other case shows as not tested.
- OpenMRS refuses the `If-None-Exist` header, so Harmattan sends repeats without it. The report says so; it is not a fault in your setup.
- A refusal of an unnamed baby or a patient with no ID is a real finding: such patients exist.
- To see how a sender copes with faults, put Harmattan in front: `harmattan practice --in-front-of <address> --test-system`.
