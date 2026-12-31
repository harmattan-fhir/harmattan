# 0001: Which standard checker to use

**Status:** accepted, 28 Dec 2026: GoFHIR 2.4.1, pinned, plus our own layer for its gaps.

**Need:** check records against the FHIR standard and Nigeria's guide, before our own rules.

| Option | For | Against |
|---|---|---|
| Official HL7 checker (Java, Apache-2.0) | The reference everyone trusts; changed 26 Dec 2026 | Needs Java or a container; slower to start |
| GoFHIR (Go, MIT) | Fits inside our program; 286 MB in our run | Young, with few maintainers; changes often |
| Write our own | Full control | Years of work already done by others |

## First comparison, 28 Dec 2026
GoFHIR 2.4.1 against the official HL7 checker, on 20 records (our 14 and the guide's own 6), with Nigeria's immunisation guide 0.9.0.

- Same accept or reject answer: **20 of 20**. One rejected record listed 1 error against the official 2.
- Start: 4.1 s. One warm record: 1.0 ms typical, 2.9 ms at p95 (500 checks).
- 2,000 records, repeated from the same 20, in 1.06 s with 4 workers. Memory: 286 MB.
- Sealed container: no network, 4 CPUs, 2 GB limit. One run on one laptop. The official checker's speed was not measured, so no speed comparison is claimed.
- 20 small patient and vaccine records are not proof of general agreement.

## Second comparison, 28 Dec 2026: HL7's public cases
Cases from FHIR/fhir-test-cases at 95f6a6b, against the official checker's saved answers. Of 878 R4 cases, 270 are plain JSON that needs no extra guide, profile or setting; only those were compared.

- Official accepts, we refuse: **0**.
- Official refuses a patient, vaccine dose or bundle and the library accepts it: it happened, so `internal/standard/extra.go` now covers the gaps. After it: **0** accepted quietly.
- Official refuses and we only flag: 14. Most hold a wrong name or code from SNOMED CT, LOINC, CVX or another list we do not ship.
- Official refuses and the standard check alone accepts: 13, all definitions such as ValueSet and SearchParameter. Harmattan has no Nigerian rules for those kinds, so its final answer is "not fully checked", never "accept".
- 608 cases were not compared. XML is not supported.

**Decided:** GoFHIR behind one interface, version pinned, test above run on every upgrade. The official checker stays the referee.

## Third comparison, 28 Dec 2026: Nigeria Core
Nigeria Core 0.0.0 loaded beside the immunisation guide. Start took 2.8 s instead of 2.6 s, and memory in use 127 MB instead of 114 MB, in one run each.

- 114 broken records: both checkers refused **114 of 114**.
- 94 published examples: the same answer on 90. The official checker refused the other 4: three because it had no currency list in that run, one because it refuses example.org links.
- One kind of break per record, made by a script. It is not proof that every rule in the guide agrees.

**Decided:** a record that names a profile we hold has been checked against Nigerian rules, so it no longer says "not fully checked" only because Harmattan has no rule of its own for that kind. A record that names none still does.

**Links to a flagged patient:** a dose that follows the guide must point to a patient who meets the guide. So an unnamed newborn, which we only flag, made the dose a reject. The engine now looks at that patient: if everything missing is already flagged, the link passes; anything else, or any doubt, still rejects.

**A conflict in the guide:** it demands `meta.lastUpdated` on every patient, and FHIR forbids it on a patient held inside another record. Such a record cannot meet both, so it is rejected.

**Decided:** `gofhir/fhirpath` runs the rules in programme and state packs. Reasons are in `../rule-packs.md`.

## New edition, 29 Dec 2026: Nigeria Core 0.1.0
Published on 20 December 2026, on a branch our weekly check did not watch. It watches every branch now, and the immunisation guide too.
- 131 published examples, read as of May 2027: none refused. Some are doses dated early 2027, which are refused before that day.
- 94 examples from August: 3 refused, because they use the vaccine list's old address.
- Every built-in situation got the same answer. Start time and memory did not change.

**Decided:** the old address is refused, as the guide asks, and the answer gives the new one.

**Decided, 31 Dec 2026:** immunisation is now part of Nigeria Core, so invented records, the exercises and records made from a spreadsheet follow it. The immunisation guide 0.9.0 stays built in, so software that names it gets the same answers.
