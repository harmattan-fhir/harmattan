# Exercises

Eight short exercises that teach how health records go wrong, and how to find it. They are for students, new developers and anyone who wants to understand FHIR with Nigerian examples.

You need [Harmattan installed](../install.md) and about an hour. Every patient is invented. Teachers: the [answers](answers.md) are on another page.

**For 1 to 5:** read the file and write down your guess first: accept, flag or reject, and why. Then run the check from this folder.

```bash
harmattan check 1-new-baby.json --as-of 2026-12-28
```

1. **New baby** ([`1-new-baby.json`](1-new-baby.json)). A child is four days old and the naming ceremony is not until the eighth day. Should the clinic be able to save this record? What would go wrong if it could not?
2. **ID number** ([`2-id-number.json`](2-id-number.json)). Count the digits. Why is this treated more strictly than a patient with no ID at all?
3. **Twins** ([`3-twins.json`](3-twins.json)). Two babies, one birth date, one family name, one phone. What would software that matches patients by phone number do to them?
4. **Address** ([`4-address.json`](4-address.json)). Find the mistake without running anything. Who is harmed when it reaches a state report?
5. **First dose** ([`5-first-dose.json`](5-first-dose.json)). Compare the two dates. List two ways this could happen in a busy clinic.

**6. Repair and prove it.** Save a report, correct the record in a copy, and compare.
```bash
harmattan check 2-id-number.json --as-of 2026-12-28 --json > before.json
harmattan check my-copy.json --as-of 2026-12-28 --json > after.json
harmattan compare before.json after.json
```
It will not say "fixed". Why not? Give your copy the same file name in another folder, run it from there, and try again.

**7. The lost answer.** Start `harmattan practice` and open its page. Choose "The record is saved, but the answer is lost", for the next request. Send a patient twice from another terminal:
```bash
curl -i http://localhost:4895/fhir/Patient -H "Content-Type: application/fhir+json" -d @1-new-baby.json
```
How many patients does the page say it holds? Reset, and do it again with one more header:
```bash
curl -i http://localhost:4895/fhir/Patient -H "Content-Type: application/fhir+json" -H "If-None-Exist: identifier=08000000101" -d @1-new-baby.json
```
Explain the difference. Which one should a clinic's software do, and what must every record carry for it to work?

**8. Disagree with a rule.** Pick one rule from `harmattan rules`. Read `harmattan explain` for it. Write one invented case where you think it is wrong, and write it up with [`harmattan wrong`](../commands.md#wrong).
