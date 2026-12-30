# 0007: Read XML and registers, and refuse the rest clearly

**Status:** accepted, 30 Dec 2026.

## Decisions
1. **FHIR XML is read like JSON.** The standard defines both and asks servers to support both. XML doesn't show which fields repeat or are numbers, so a list made from the standard says so. A test makes that list again and compares it.
2. **CSV and Excel are read as registers.** Many clinics start there. Harmattan makes FHIR from each row, shows it, and says that the register was checked and not the software.
3. **It converts and never corrects.** A name with one official code gets that code. Anything else stays as it was typed, so the rules can find it. Unread columns are named by letter, because a heading could be a person's name.
4. **People are joined only when everything about them matches.** Two unnamed babies with one surname stay two people.
5. **Only the standard library is used.** Each file has a size limit, and so has what it unpacks to.
6. **The services that take live records stay with JSON.** The live check and the practice server work with software, not with files.

## Left out
HL7 version 2 and CDA need a mapping that differs between hospitals, and a guess could hide the mistake. Reading text from PDFs and photos is also guessing. Each is refused with what to do next.

## Evidence
[FHIR R4 formats](https://hl7.org/fhir/R4/formats.html), [FHIR R4 JSON](https://hl7.org/fhir/R4/json.html), [DHIS2 import and export](https://docs.dhis2.org/en/use/user-guides/dhis-core-version-240/exchanging-data/importexport.html).
