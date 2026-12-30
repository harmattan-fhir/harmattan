# Go library

This page is for developers who write Go. You can call Harmattan's checks from your own program or tests, without starting another service. The library opens no network connection, writes no file and keeps no record.

If you write in another language, use the [commands](commands.md) or the [HTTP services](api.md).

```go
c, err := harmattan.New(harmattan.Options{}) // takes a few seconds; make one and keep it
if err != nil {
	return err
}
r, err := c.Check(ctx, harmattan.Input{JSON: raw})
if err != nil {
	return err // nothing was checked, so this is not a pass
}
if !r.Answer.Usable() {
	for _, x := range r.Results {
		for _, f := range x.Findings {
			fmt.Println(f.Code, f.Where, f.Fix)
		}
	}
}
```

To use your own copy of the project, point your module at it:
```bash
go mod edit -replace github.com/harmattan-fhir/harmattan=../harmattan
```

## What is there
| Name | What it does |
|---|---|
| `New` | Loads the standard and the rules. `Options` adds rule packs, or insists on one rules ID |
| `Checker.Check` | Checks one record, a bundle, or many records in a row, up to 20 MB |
| `Answer.Usable` | True for accept and flag only |
| `Checker.Rules`, `Checker.RulesID` | Every rule in use, and the ID that names them |
| `Situations` | Every Nigerian situation, with the answer to expect |
| `InventPatients` | Ordinary invented children from a seed |

One `Checker` can serve many goroutines at once.

## Test your own software
```go
all, err := harmattan.Situations()
for _, s := range all {
	out := yourSoftware(s.JSON)
	r, err := c.Check(ctx, harmattan.Input{JSON: out, AsOf: s.AsOf})
	// compare r.Answer with s.Expect
}
```
Pass `AsOf`, or the situations go out of date.

## Before you rely on it
- **Invented patients only.** `Report.Warning` is set when records look real. It can miss some. Show it to a person.
- **No answer is a certificate.** It is a practice check.
- **It never repeats what a record says.** `Where` uses the standard's own words. A field the standard does not have is described by its line in `Detail`.
- **It never changes a record.** `Fix` is advice for a person.
- **Names stay** through version 1. Nothing is removed or changed without a new major version. A changed rule can still change an answer, and the [changelog](https://github.com/harmattan-fhir/harmattan/blob/main/CHANGELOG.md) lists each one.
- **Two licences come with it.** The code is Apache 2.0. The ward list built into it is CC BY-SA 4.0 and must be credited: see `NOTICE`.

Everything under `internal/` is private, so it can improve without breaking your program.
