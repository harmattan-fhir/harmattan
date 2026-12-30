# Testing an OpenMRS system

OpenMRS is an open source medical record system used in many clinics. This guide shows how to test yours with Harmattan, to see what it does with a baby who has no name yet, or a vaccine dose sent twice.

You need someone who can sign in to OpenMRS as an administrator. The steps follow the source of its [FHIR2 module](https://github.com/openmrs/openmrs-module-fhir2), so your version may differ.

Use a test copy only. Harmattan writes invented patients, then removes them.

1. Open `https://your-test-openmrs/openmrs/ws/fhir2/R4/metadata`. It should answer without a sign-in, and lists what that system supports.
2. For vaccine doses, the module reads two settings: `fhir2.immunizationsEncounterTypeUuid` and `fhir2.administeringEncounterRoleUuid`. Check that both point to things that exist in your system.
3. Make a test user who may add, read and delete patients and doses. Put its sign-in in a file only you can read, as `Basic ` followed by `name:password` in base64. Then run:
```bash
HARMATTAN_AUTH_FILE=openmrs-auth.txt harmattan test https://your-test-openmrs/openmrs/ws/fhir2/R4 --test-system --html openmrs.html
```
```bash
HARMATTAN_AUTH_FILE=openmrs-auth.txt harmattan simulate https://your-test-openmrs/openmrs/ws/fhir2/R4 --test-system
```

## Reading the result
- "Not tested" means the ordinary child was not kept, so nothing else was judged. OpenMRS can be set up to demand its own patient number. That would stop every case, and is a setting to look at first.
- A refusal of an unnamed baby or a patient with no ID is a real finding: such patients exist.
- To see how a sender copes with faults, put Harmattan in front: `harmattan practice --in-front-of <address> --test-system`.
