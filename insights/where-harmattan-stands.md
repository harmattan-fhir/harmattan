# Where Harmattan stands today
What it does, what we tested and what comes next.
By Ifeanyi Ikechukwu (@ikechukwuifeanyi) on 30 December 2026

A record says a child was born on 1 February and had a vaccine on 15 January. Both dates are written correctly, so software can easily accept them. But nobody is vaccinated before they are born.

Harmattan finds mistakes like that. It is a free, open source tool that checks health records against FHIR, the format most health software shares, and against what really happens in Nigeria.

## Why Nigeria needs its own checks
Nigeria is writing a national guide to FHIR, called [Nigeria Core](https://github.com/digitalhealth-gov-ng/ng-core/tree/published). Some things are harder for a format to catch:

- **Wrong, but written correctly.** An area in Enugu placed in Kaduna.
- **Unusual, but true.** A baby with no name yet, because the naming day hasn't come.

Good software refuses the first and accepts the second. Getting that backwards turns real patients away.

## What you can use today
Version 1.1.0 has 42 Nigerian rules, each with a reason and a fix, and 46 situations with invented patients. Use them in:

- [A checker in your browser](https://harmattan-fhir.github.io/harmattan/docs/start)
- [Every code change](https://harmattan-fhir.github.io/harmattan/docs/put-to-work), in GitHub, GitLab or Jenkins
- [A demo clinic](https://harmattan-fhir.github.io/harmattan/docs/demo-clinic) and [a practice exchange](https://harmattan-fhir.github.io/harmattan/docs/practice-server) that fails on purpose
- [Your AI agent](https://harmattan-fhir.github.io/harmattan/docs/agents), where fixed rules give the answer

## What we tested
We sent 23 situations to HAPI FHIR 9.0.0, a widely used server, with its default settings. It kept all 12 unusual but real ones, which is right. It also kept 10 of the 11 wrong ones. HAPI isn't broken: nobody had given it Nigeria's rules. You can [run the same kind of test](https://harmattan-fhir.github.io/harmattan/docs/commands#test) on your own test server.

Nigeria's guide is still a draft, and there is no open national test system yet. We check the guide every week and update our rules when it changes.

## How you can help
- **Software teams:** run it on your test records and tell us what is missing.
- **Nurses, pharmacists and laboratory scientists:** look at the rules in your field.
- **Anyone who has seen software turn a patient away:** [tell us what happened](https://github.com/harmattan-fhir/harmattan/issues/new?template=1-situation.yml), with every personal detail changed.

The [roadmap](https://harmattan-fhir.github.io/harmattan/roadmap) shows what comes next.

## Try it
```bash
docker run --rm --network none ghcr.io/harmattan-fhir/harmattan:1.1.0 try
```
