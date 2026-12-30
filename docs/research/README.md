# Research

The evidence behind Harmattan's rules and design. All of it was read or run on 28 December 2026, so check a source again before you rely on it.

| Page or folder | What it holds |
|---|---|
| [Running systems](running-systems.md) | How health systems are tested and watched, and what we measured on HAPI FHIR and OpenHIM |
| [Medicines and insurance](medicines-and-insurance.md) | What Nigerian sources say about medicines, claims and the national guides |
| [`reality-check/`](reality-check) | 20 invented records and what HL7's checker said about each. The tests in `internal/engine` use the same records |
| [`demo-results.json`](demo-results.json) | How each scenario in the [demo clinic](../demo-clinic.md) ended |
| [`checker-comparison/`](checker-comparison) | The program and results behind [decision 0001](../adr/0001-standard-checker.md) |

## The reality check
- `cases/` holds 14 records we made and the 6 examples from Nigeria's immunisation guide 0.9.0. Every patient is invented. `cases.json` says what a sensible answer to each of our 14 would be, and why.
- `results/` holds the answers. The `r_` files come from HL7's public checker. The `server_` file comes from HAPI FHIR 9.0.0 with default settings.
- `make.py` makes our 14 records. `remote.py` sends one to HL7's checker. `server_test.py` and `server_test2.py` play clinic situations on a FHIR test server at `127.0.0.1:18080`.

Found a newer source, or a mistake? Open an issue with the link.
