# Clinic simulator

A clinic loses power halfway through saving a record. A phone with poor signal sends the same child twice. A change made offline arrives days late and replaces a newer one. These are ordinary days, and they are where records get lost or doubled.

The clinic simulator acts out nine of these days on your **test** system. It sends invented patients the way a clinic would, then looks at what your system kept. It is for teams whose software receives and stores records.

```bash
harmattan simulate https://test.example.org/fhir --test-system
```

## Why it exists
- Nigeria's electronic vaccine system had slow sync, frequent data loss, and records waiting on devices until the internet came back ([study](https://pmc.ncbi.nlm.nih.gov/articles/PMC10948127/)).
- About 40% of working primary health centres have no electricity, and most others get 6 to 10 hours a day ([minister of state, Aug 2026](https://allafrica.com/stories/202608270194.html)).
- 10.66% of 1.52 million fingerprinted records in Nigeria's HIV repository were duplicates ([study](https://pmc.ncbi.nlm.nih.gov/articles/PMC12380403/)).

## What a standard server does
We tried these cases on HAPI FHIR 9.0.0, a common open source server, with its default settings. FHIR has safety features that prevent most of these problems, but the software sending the record must ask for them:

| Case | Plain request | With the standard's safety feature |
|---|---|---|
| Same upload sent twice | 2 copies | 1 copy (`If-None-Exist`) |
| Old edit arrives after a newer one | newer name lost | refused, newer name kept (`If-Match`) |
| Twins on one phone, repeat guarded by phone number | not tried | one twin lost; both kept when the guard also uses the name |
| Dose arrives before the child | refused | kept when both are sent together |
| One bad record in a day's upload | batch: the good ones kept | transaction: all of them refused |

A server isn't wrong to make two copies of a plain upload: the standard says to. What matters is whether it honours the safety features, so the simulator sends the way careful software should.

## The nine days
Nigeria's draft core guide (version 0.1.0, 9 Aug 2026) asks a server for three things: not to save the same record twice (conditional create), not to let an old change replace a newer one (versioned update), and to save a group of records fully or not at all (transactions). FHIR R4 defines what each one does. Anything neither covers is marked as Harmattan's judgement.

| Situation | What Harmattan does | What the system must do | Source |
|---|---|---|---|
| `quiet-day` | Saves a child normally and finds the child by number | Keep one, unchanged, and find it. If not, nothing else is judged | FHIR R4 search |
| `power-cut` | Stops halfway through sending a child. Then saves the child, loses power before the dose, restarts and sends both again | Keep no half record; end with one child and one dose | Draft core: conditional create |
| `sent-twice` | Sends a child and a dose, ignores the answers, sends them again | Keep one of each | Draft core: conditional create |
| `wrong-order` | Sends a dose for a child the system has never seen, then the child, then the dose again | Refuse the first, or it belongs to nobody. Keep the rest, linked | Harmattan's judgement; FHIR lets servers choose |
| `two-clinics` | Two clinics each record the same dose | Keep both. A person decides if they are one | Harmattan's judgement |
| `old-edit` | A nurse names a baby. An older edit, made offline before the naming, arrives later | Refuse the old edit; keep the name | Draft core: versioned update; FHIR R4 lost updates |
| `days-offline` | Three clinics upload several days of work at once, some of it twice | Keep every child and dose once, with the real dates | Draft core: conditional create |
| `bad-line` | Sends slowly in pieces, then sends one child several times at the same moment, as an impatient app does | Keep one | Draft core: conditional create |
| `named-baby` | A baby registered without a name returns with one and is registered again | Keep both, never merge them by itself | Harmattan's judgement |

## Rules
1. **Test systems only.** It needs `--test-system`, as `harmattan test` does. Invented records only, removed at the end; anything it can't remove is named.
2. **One seed.** The seed decides names, numbers, dates, where each cut falls and what is repeated. Each run picks a new one and prints it; `--seed` repeats it. A real server's timing is not ours, so results that depend on timing can still differ.
3. **Not tested is never a pass.** If the system takes no changes by PUT, `old-edit` is "not tested".
4. **Every record carries its own number,** made by the clinic. That is what makes a repeat safe. A phone number can't do it: families share phones.
5. **A busy system may say so.** After 429 or 503 the simulator waits and sends again, as good software does.

## What it does not test
- Whether staff are *shown* a possible duplicate. We can't see their screen, so the report asks the reader to check.
- Software that sends. The practice server covers it, with the same faults from the other side.
- Load testing.
