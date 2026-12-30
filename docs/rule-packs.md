# Rule packs

Harmattan's own rules are meant to suit all of Nigeria. Your programme or state may ask for more: a facility number on every patient, for example. A rule pack lets you add that yourself, without changing Harmattan or writing a program.

A pack is one JSON file, a plain text file that software can read. You give it to Harmattan along with your records:

```bash
harmattan check my-records --pack my-pack.json
```

## Layers
Rules are applied in order, from the ones everybody shares to the ones only you use:

| Order | Layer | Pack | Who sets it |
|---|---|---|---|
| 1 | FHIR standard and the national guides | built in | HL7, NDHI and NPHCDA. No pack can change these |
| 2 | National | `ng-national`: IDs, phones, names, dates, places | Harmattan |
| 3 | Programme | `ng-immunisation`: vaccines. Others can be added | A programme |
| 4 | State | added by its user | A state |

States differ, so a state pack comes from the state that uses it. Harmattan doesn't invent one.

## What a layer may do
- **Add** a rule about a Patient, Immunization, Medication, MedicationRequest, MedicationDispense, Coverage or Claim. These are the only kinds Harmattan has rules for.
- **Tighten** a rule, from flag to reject.
- **Loosen** a rule, from reject to flag, only with a written `exception` and a source.

It may never switch a rule off, change a FHIR rule, or turn "could not check" into a pass.

**Why loosening is allowed at all:** FHIR's own profiles can't break the rules beneath them, and ours can't break FHIR's. Harmattan's Nigerian rules are not a national standard, so a programme may know better. It must say why, and every report names the pack that decided.

## When packs disagree
- Later layers speak last, whatever order the files are given in.
- Two packs on the same layer that give one rule different answers stop the program. The message shows both answers and both sources.
- One bad pack stops the run. Harmattan never carries on with half the rules.

## The file
`packs/pack.schema.json` describes it for editors and other tools. `packs/example/outreach.json` is a working, invented example, and `packs/example/facility-number.json` shows how the owner of a numbering scheme adds a format check.

| Part | Meaning |
|---|---|
| `pack`, `version`, `layer` | Name, a version such as 1.0.0, and `programme` or `state` |
| `needs` | The exact version of each pack it builds on. `ng-national` is always needed |
| `change` | Rules given another answer: `code`, `answer`, `why`, `fix`, `source`, `date`, `review`, and `exception` when gentler |
| `add` | New rules, below |

A new rule has everything a built-in rule has: `code`, `title`, `answer`, `why`, `fix`, `source`, `date` (last changed) and `review`. It also has:

| Part | Meaning |
|---|---|
| `kind`, `part` | The record and the part it is about, such as `Patient` and `telecom` |
| `check` | FHIRPath, the health standard's own rule language. **True means the record is fine** |
| `good`, `bad` | One invented record that passes and one that doesn't |

**What a check's result means:** true, no finding. False or nothing found, the rule speaks. An error, a time-out or an answer that isn't true or false: "not checked", never a pass.

**Review:** set `review` to `awaiting_clinician`, `not_needed` or `reviewed`. A reviewed rule names the clinician, their role and the date in `reviewedBy`, and reports say that the pack made the claim. Only a person may set it, never an AI agent.

## Checks before a pack is used
1. Unknown words, missing parts, a wrong version or a second copy of a pack are refused.
2. Every field in a `check` must exist in FHIR. A misspelt field would otherwise refuse everyone in silence.
3. The `good` example must pass and the `bad` one must fail.
4. Codes starting `NG-` or `FHIR-` are ours.

## Safety
| Danger | Defence |
|---|---|
| A pack that runs code | None can. Checks have no network, files or access to other records |
| A check that prints patient data | FHIRPath's `trace` exists to print what it reads. Our library keeps it silent; packs that use it are refused anyway |
| A slow or huge check | 1 MB a file, 200 rules, 2,000 characters a check, a quarter of a second on each record |
| Odd text that tricks a screen | Control characters are refused; pages escape everything |
| Someone swaps a pack | Its content changes the rules ID, which `--rules-id` can require |
| A fake official pack | Official packs are inside the program, so a signed release covers them. Packs you add show their own name |

When you share a pack, send its rules ID by another route, so the other side can confirm it is the same file.

## Repeating an old result
Every report gives the program version, each pack's version and a **rules ID** made from the exact files. The same program version, packs, records and `--as-of` date give the same answers. `--rules-id` refuses to run with anything else.

The checks behind built-in rules are program code, so an old result needs the old program version too. The ID alone doesn't prove that.

## Comparing two versions
`harmattan rules --json > before.json` saves the rules in use. Later, `harmattan rules --compare before.json` lists what was added, removed or changed. To compare two national guides, use `harmattan guides`.

## Where packs work
`check`, `rules`, `explain`, `version`, `serve`, `live` and `agent` take `--pack`, more than once if needed. `try`, `test` and `receive` refuse it: their situations are for the national rules, and a stricter pack would fail software unfairly.

## Giving a rule back to the national guide
A FHIR guide holds rules as constraints. Ours map across without changing the check:

| Harmattan | FHIR `ElementDefinition.constraint` |
|---|---|
| `code` | `key` |
| `answer`: reject, flag | `severity`: error, warning |
| `title` | `human` |
| `why` | `requirements` |
| `check` | `expression` |
