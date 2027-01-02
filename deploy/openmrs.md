# Testing an OpenMRS system

OpenMRS is an open source medical record system used in many clinics. This guide shows how to test yours with Harmattan, to see what it does with a baby who has no name yet, or a vaccine dose sent twice.

You need someone who can sign in to OpenMRS as an administrator, and to its database. These steps were run as an administrator on OpenMRS 2.8.10 with its [FHIR2 module](https://github.com/openmrs/openmrs-module-fhir2) 4.3.0. Your version may differ. The rights a test user needs have not been worked out yet.

Use a test copy only. Harmattan writes invented patients, then deletes them. OpenMRS keeps a deleted patient as voided, so they stay in the database.

1. Open `https://your-test-openmrs/openmrs/ws/fhir2/R4/metadata`. It should answer without a sign-in, and lists what that system supports.
2. Let OpenMRS keep the patient's numbers, as [Keeping the numbers](#keeping-the-numbers) shows. Without it, OpenMRS refuses every patient Harmattan sends.
3. For vaccine doses, the module reads two global properties: `fhir2.immunizationsEncounterTypeUuid` and `fhir2.administeringEncounterRoleUuid`. See their values at `https://your-test-openmrs/openmrs/ws/rest/v1/systemsetting?q=fhir2.` and check that both point to things that exist in your system. The default values may not.
4. Make a test user who may add, read and delete patients and doses. Put its sign-in in a file only you can read, as `Basic ` followed by `name:password` in base64. Then run:
```bash
HARMATTAN_AUTH_FILE=openmrs-auth.txt harmattan test https://your-test-openmrs/openmrs/ws/fhir2/R4 --test-system --html openmrs.html
```
```bash
HARMATTAN_AUTH_FILE=openmrs-auth.txt harmattan simulate https://your-test-openmrs/openmrs/ws/fhir2/R4 --test-system
```

## Keeping the numbers
OpenMRS drops any identifier whose system it does not know, then refuses the patient with "Select a preferred identifier". The systems Harmattan sends depend on its version, which `harmattan version` shows:

- The 1.1.0 release and earlier send every number with `https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs`.
- Later versions, and a build from the current source (it shows `1.1.0-dev`), send the NIN with `https://fhir-ig.digitalhealth.gov.ng/identifier/nin`, the phone number with `https://fhir-ig.digitalhealth.gov.ng/identifier/mobile`, and the clinic number with `https://clinic.example.org/numbers`.

Make one identifier type for each system. In these calls, put the administrator's user name in place of `name`, and curl asks for the password. This makes the one named `NIN`:
```bash
curl -u name -H 'Content-Type: application/json' -d '{"name":"NIN","description":"National Identification Number","locationBehavior":"NOT_USED","uniquenessBehavior":"NON_UNIQUE"}' https://your-test-openmrs/openmrs/ws/rest/v1/patientidentifiertype
```
Keep `"locationBehavior":"NOT_USED"`. Without it, OpenMRS refuses every patient with "Identifier Location cannot be null". Keep `"uniquenessBehavior":"NON_UNIQUE"` too. Harmattan sends the same number in several cases, and twins share a phone. Without it, OpenMRS refuses those patients because the number is already in use. For later versions, make two more types the same way: `Mobile number`, and one named `https://clinic.example.org/numbers`. That name lets OpenMRS find a child by clinic number, which `simulate` needs.

If a type with one of these names already exists, find its uuid in the list at `https://your-test-openmrs/openmrs/ws/rest/v1/patientidentifiertype`. Then change its two settings with this call, with that uuid in place of `TYPE_UUID`:
```bash
curl -u name -H 'Content-Type: application/json' -d '{"locationBehavior":"NOT_USED","uniquenessBehavior":"NON_UNIQUE"}' https://your-test-openmrs/openmrs/ws/rest/v1/patientidentifiertype/TYPE_UUID
```

Then link each system to its type in the database, since OpenMRS has no screen or web call for this. Each type must have one link only. With two, OpenMRS fails to read patients with that type. So first list the links that exist:
```sql
SELECT t.name, s.url FROM fhir_patient_identifier_system s JOIN patient_identifier_type t USING (patient_identifier_type_id);
```
If the type has no link, add one. This links the 1.1.0 system to `NIN`:
```sql
INSERT INTO fhir_patient_identifier_system (patient_identifier_type_id, url, name, creator, date_created, uuid)
SELECT patient_identifier_type_id, 'https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs', 'NIN', 1, NOW(), UUID()
FROM patient_identifier_type WHERE name = 'NIN';
```
For later versions, run it once for each system, with that system's URL and its type's name.

If the type already has a link, change it rather than adding a second one, as long as nothing else needs the old URL. This moves `NIN` from the 1.1.0 system to the one later versions send:
```sql
UPDATE fhir_patient_identifier_system SET url = 'https://fhir-ig.digitalhealth.gov.ng/identifier/nin'
WHERE url = 'https://nphcda.gov.ng/ig/ValueSet/patient-identifier-cs';
```
OpenMRS keeps the old link in memory until nothing has used it for about 100 seconds. So leave OpenMRS alone for two minutes after the change, or restart it, before you run Harmattan. Until then it sends patients back with the old system.

## Reading the result
- "Not tested" means the first check failed, so nothing else was judged. If the patient was refused, look at [Keeping the numbers](#keeping-the-numbers) first.
- With `harmattan test`, OpenMRS keeps the patient but cannot keep a dose from Harmattan yet. It needs the dose to name a visit of that patient's, and a vaccine code that is the uuid of an OpenMRS concept, with no system. Harmattan sends neither, so OpenMRS answers, "No encounter was specified for this request", and every other case shows as not tested.
- `harmattan simulate` cannot pass its first check on OpenMRS yet, so its other cases show as not tested. It finds each child by number, and OpenMRS compares the number's system with the identifier type's name, not with the link made in [Keeping the numbers](#keeping-the-numbers). A type name can have at most 50 characters, and the 1.1.0 system is longer, so that report says it lost an ordinary child. With later versions and the type named `https://clinic.example.org/numbers`, OpenMRS finds the child, but the report says it altered the child, because OpenMRS sends back its own identifier type.
- The simulate report says OpenMRS refuses the `If-None-Exist` header whenever its first check fails, so on OpenMRS that note tells you nothing. OpenMRS ignores the header, so with non-unique identifier types a repeated patient is kept as a second patient.
- A refusal of an unnamed baby or a patient with no ID is a real finding: such patients exist.
- To see how a sender copes with faults, put Harmattan in front: `harmattan practice --in-front-of <address> --test-system`.
