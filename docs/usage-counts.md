# What it counts

Harmattan counts which rules speak, so you can see what your software gets wrong most. The counts stay on your machine. Nothing is sent.

| It keeps | It never keeps |
|---|---|
| Rule codes and answers | Anything a record says |
| Rough timings | Names, IDs, dates or places |
| Program and rule versions | File, clinic or state names |

Rules from packs you add are counted together as "other packs", because their codes could name a state.

```bash
harmattan improve show
```
This prints everything it holds. `improve clear` removes it, `improve off` stops it, and so does setting `HARMATTAN_COUNTS=off`.

## When you disagree with an answer
Harmattan writes a short report with the rule, the version and an invented example. You read it and post it yourself. See [how to write one](answers.md#if-you-disagree).

## What we don't do
We don't train AI models on your records, and rules never change by themselves. A person proposes each change, with a source and an example that shows it.
