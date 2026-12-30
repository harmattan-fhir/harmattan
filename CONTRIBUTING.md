# Contributing to Harmattan

Thank you for thinking of helping. Harmattan finds mistakes in health records before they reach a patient, and it is only as good as the situations it knows about.

You can help without writing code. If you work in a Nigerian clinic, the most useful thing you can give is a situation that software gets wrong and we don't cover yet.

There is no agreement to sign. You keep the copyright in your work, share it under the project's Apache 2.0 licence, and [sign off](#sign-your-work) each commit.

## Three rules that keep patients safe
1. **Invented patients only.** Never put a real person's record, or part of one, in code, tests, screenshots or messages. Hiding the name isn't enough.
2. **Never quote a record back.** Reports and errors name the part, such as `birthDate`, never what it says.
3. **"Could not check" is never a pass.**

## Get started
You need Go 1.26.12 or later.

```bash
go test ./internal/rules
```
```bash
go run ./cmd/harmattan try
```
The first takes seconds. The second shows every situation at work.

Without Go, use Docker: `docker build -t harmattan:dev .`, then `docker run --rm --network none harmattan:dev try`.

## Ways to help
| You are | You can |
|---|---|
| A clinician or records officer | [Tell us what happens in your clinic](https://github.com/harmattan-fhir/harmattan/issues/new?template=1-situation.yml), or review a rule in your field |
| A developer | Fix a bug, add a rule, or test Harmattan with your system |
| A student | Try the [exercises](docs/exercises/README.md) and [tell us where you got stuck](https://github.com/harmattan-fhir/harmattan/issues/new?template=6-page.yml) |
| A writer or designer | Make a page or a message clearer, or [write an article](#write-an-article) |
| A programme or state team | Write a [rule pack](docs/rule-packs.md) |

## Suggest a situation
[Fill in the short form](https://github.com/harmattan-fhir/harmattan/issues/new?template=1-situation.yml). It asks:
- what happened, with every personal detail changed
- how often you see it
- what the software did, and what it should have done
- where the rule is written down, if you know

## Where things are
| Folder | What it holds |
|---|---|
| `packs/ng/rules.json` | what each national rule says |
| `packs/ng-immunisation/rules.json` | what each vaccine rule says |
| `packs/ng-medicines/rules.json`, `packs/ng-insurance/rules.json` | what each medicine and insurance rule says |
| `packs/ng-codes/rules.json` | what each rule for diagnosis and lab codes says |
| `packs/ng/requirements.json` | what Nigeria asks of health software, with sources |
| `ROADMAP.md` | what comes next, with the evidence; the website shows the same page |
| `insights` | the articles on the website, one file each |
| `packs/ng/seen.txt` | the version of each national guide we last looked at |
| `packs/example/outreach.json` | an invented programme pack to copy |
| `packs/ng/reference.json` | states, local government areas and vaccines |
| `internal/rules/check.go` | how each Nigerian rule is checked |
| `internal/patients/patients.go` | the situations |
| `internal/standard` | the FHIR check |
| `internal/engine` | joins both checks into one answer |
| `internal/ready` | the readiness report |
| `cmd/harmattan` | the commands |
| `deploy` | installers, and files for pipelines and servers |
| `internal/clinic` | the demo clinic, its scenarios and what must come of each |
| `docs` | the documentation, which the program and the website both show |
| `brand` | the logo, colours and pictures, and the scripts that make them |

`docs/architecture.md` explains why it is built this way.

## Add a rule
This is for rules that suit all of Nigeria. A rule for one programme or state goes in its own pack, with no Go code: see `docs/rule-packs.md`.

Not writing the code yourself? [Suggest the rule](https://github.com/harmattan-fhir/harmattan/issues/new?template=5-new-rule.yml) instead.

First decide the answer. **Reject** only when the record is certainly wrong. If a real patient could look like this, **flag** it: a wrong reject can turn someone away.

The example below flags an address with a local government area but no state. Harmattan does not have it, so you can add it for real.

**1. Describe it** in `packs/ng/rules.json`, or `packs/ng-immunisation/rules.json` for vaccines, inside `rules`:

```json
{
 "code": "NG-PLACE-005",
 "title": "The address has no state",
 "answer": "flag",
 "why": "People often give only their local government area.",
 "fix": "Add the state that the area belongs to.",
 "source": "Harmattan's judgement",
 "date": "2026-12-28",
 "review": "awaiting_clinician"
}
```
Give the document, version and page in `source`. If nothing written supports the rule, say `Harmattan's judgement`. Always set `review` to `awaiting_clinician`. Only a named clinician's review can change it.

**2. Add its code** to the `implemented` list at the top of `internal/rules/check.go`.

**3. Check for it** in the same file. This goes at the end of `place`:

```go
	if state == "" {
		r.addAt(i, "NG-PLACE-005", "address", at, "")
	}
```
Use `r.add` when there is only one such part, and `r.addAt` when there can be several, so that reports mark the right line. The last value is an optional detail. It must never hold anything the record says.

**4. Show it at work.** Add a situation in `internal/patients/patients.go`:

```go
		{"no-state", "An address with no state", "flag", []string{"NG-PLACE-005"}, []m{with(child("a"), "address", []any{m{"district": "en-aninri"}})}},
```
The list names every rule that should speak, in alphabetical order.

**5. Test the edges** in `TestEdges`, in `internal/rules/rules_test.go`. Always include a case that is close but fine:

```go
		{"an area and no state", at("", "en-aninri"), []string{"NG-PLACE-005"}},
		{"a state and no area", at("EN", ""), nil},
```

The tests fail if you miss any of steps 1 to 4.

**Does the draft national guide refuse a record you only flag?** Add it to `exceptions` in the same file, and say why in your change.

## Write an article
[Insights](https://harmattan-fhir.github.io/harmattan/insights) is open to everyone who works with health records, not only developers. Good subjects are a system you connected, a test and its result, a problem from a clinic, or how you teach FHIR.

1. **Send the outline first.** [Fill in the article form](https://github.com/harmattan-fhir/harmattan/issues/new?template=7-article.yml): the title and three or four lines. A maintainer assigns it to you when it fits. An article without an agreed outline is closed automatically, and a maintainer reopens it once the outline is agreed.
2. **Add one file** to `insights/`, named after the title, such as `insights/a-day-at-the-clinic.md`. It starts like this:

```
# A day at the clinic
What we learned from checking one week of vaccine records.
By Ada Okafor (@ada-okafor) and Musa Bello on 3 February 2027
```
Everyone who wrote it is named, with a comma or "and" between them. A GitHub name in brackets is optional, and links to that person's profile. For a photo, add a square one of 160 by 160 pixels to `insights/people/`, named after the GitHub name, such as `ada-okafor.jpg`. Without one, the page shows initials.

3. **Look at it.** `go run ./cmd/site -show 127.0.0.1:4888` shows the website on your computer, and says what to fix if the file can't be read.
4. **Open a pull request,** the same way as for code. Your names stay on the article. If you wrote it together, name each other in the commit too, with a `Co-authored-by` line, and GitHub shows all of you there.

To correct an article, use **Suggest a correction** under it. You don't need a pull request.

What we ask:
- It is your own work, and it helps the reader do or understand something. An advert doesn't fit, but you may say where you work.
- Say where each number and claim comes from, and link to it.
- Every patient is invented. Get permission before you name a clinic, a company or a person.
- Write links in full, starting with `https`.

You can also publish it on your own site. Link the two, so readers know which came first.

## Before you send a change
```bash
gofmt -l cmd internal packs
```
```bash
go vet ./...
```
```bash
go test ./...
```
The first should print nothing. If you have a C compiler, also run `go test -race ./...`, which takes a few minutes.

`.github/workflows/ci.yml` runs all of these on each change, with a race check, staticcheck, a scan for known weaknesses and a build of the container.

If you changed an HTTP call, change its file in `api/` too, then run `go test ./internal/apidoc -update` to write `docs/api.md` again.

If you changed the FHIR check or its library, also compare it with HL7's own cases. Set `HL7_CASES` to the `validator` folder of [FHIR/fhir-test-cases](https://github.com/FHIR/fhir-test-cases), then run `go test ./internal/standard -run Official -v`.

To check Nigeria's own examples, set `CORE_EXAMPLES` to a folder of the example records from [ng-core](https://github.com/digitalhealth-gov-ng/ng-core), then run `go test ./internal/engine -run NigeriaCore -v`. `packs/ng/core.py` rebuilds the guide file from the published package.

## Send it
1. **Open an issue first** for a new rule, a new library or anything large. Small fixes can come straight in.
2. **Fork the repository** and make a branch for one change.
3. **Commit with a sign-off:** `git commit -s`.
4. **Open a pull request.** Say what changed, why, and how it was tested.

A new library needs a reason: what it does, its licence, and why we shouldn't write that part ourselves.

### Sign your work
A sign-off says that you wrote the change, or have the right to share it. The full text is the [Developer Certificate of Origin](DCO), which Linux and many other projects use. It is one line in the commit message, with your name and the email in your Git settings:
```
Signed-off-by: Ada Okafor <ada@example.org>
```
`git commit -s` adds it for you. Forgot? `git rebase --signoff main` adds it to every commit on your branch, then push again with `git push --force-with-lease`. A check on the pull request says which commits lack one. The email becomes public, so use GitHub's private address if you prefer.

Anyone named as a co-author signs off too.

### Using AI tools
AI tools are welcome. Whoever merges a change should be able to understand it, so keep it clear and describe it in your own words, including the commit messages. The work is yours, so it carries your name rather than the tool's.

`AGENTS.md` has the rules for agents.

## What happens next
| Step | Who | What they look at |
|---|---|---|
| 1. Checks | GitHub | Tests on Linux, macOS and Windows, known weaknesses, code scanning, and sign-offs. On your first pull requests a maintainer has to start them |
| 2. First review | [CodeRabbit](https://coderabbit.ai), an automated reviewer | It follows your change through the code and asks for fixes. If it hasn't started, comment `@coderabbitai review`. Fix what is right, and say why the rest isn't, before a maintainer looks |
| 3. Review | A maintainer, and someone from the field when a rule is about care | Whether it is correct, its source holds up, and people will understand it |
| 4. Merge | A maintainer | All checks pass, every conversation is settled and a maintainer approves. Your commits become one |

A person always decides. If you hear nothing for a week, leave a comment on the pull request. [How the project is run](GOVERNANCE.md) says who can do what.

## Good first tasks
- Add the example rule above.
- Find the official document behind a rule whose source has no link, such as `NG-ID-001`.
- Add an edge case to `TestEdges` for a rule that has none.
- Open a `--sarif` report in your code editor and [tell us what is hard to read](https://github.com/harmattan-fhir/harmattan/issues/new?template=4-idea.yml).

## Say what changed
Add a line under `## Unreleased` in `CHANGELOG.md`, in the same pull request, when people will notice the change. Use Added, Changed, Removed, Fixed or Security, and **Rules** for anything that can change an answer. Write for the person who updates, not for us.

The changelog page on the website and the notes on GitHub are made from this file, so never edit those.

## Make a release
For maintainers. Versions follow the rules at the top of `CHANGELOG.md`.
1. Run `go run ./cmd/release 1.1.0` with the new version. It dates the changelog and writes the version into every file that names it. Merge that as one pull request.
2. Push the tag, such as `v1.1.0`. `release.yml` stops if any file disagrees. Then it tests, builds, signs a record of the build and writes a draft release.
3. Install from the draft on a clean machine, then publish it. `published.yml` updates the website and the MCP Registry.

`standards.yml` looks at Nigeria's guides every Monday and opens an issue when one changes. Read the change, then write its new commit in `packs/ng/seen.txt`. Dependabot does the same for libraries.

## Security problems and real patient data
Don't open a public issue for a security problem, or if you find real patient data in the project. [Report it privately](https://github.com/harmattan-fhir/harmattan/security/advisories/new).
