# Security policy

## Report a problem privately
[Report it privately on GitHub](https://github.com/harmattan-fhir/harmattan/security/advisories/new). Please don't open a public issue.

Report these the same way:
- a way to read, change or leak a record
- a wrong record that Harmattan accepts because of a flaw, not a missing rule
- real patient data anywhere in this project

Say which version, what you did and what happened. Use invented patients.

## What happens next
We aim to answer within 7 days and to agree a date for making it public with you. Fixed problems are published as GitHub security advisories and listed in the [changelog](../CHANGELOG.md). We credit you unless you ask us not to.

## Versions that get fixes
| Version | Security fixes |
|---|---|
| The newest release | Yes |
| Anything older | No. Move to the newest release |

A release stops getting fixes on the day the next one comes out. Moving up within version 1 never removes a command, a report field or an HTTP call, so it is safe to do. [How to update](../docs/install.md#keep-it-up-to-date)

## Check a release
Every release lists the checksum of each file in `SHA256SUMS`, and carries a signed record of the workflow that built it:
```bash
gh attestation verify harmattan_1.1.0_linux_amd64.tar.gz --repo harmattan-fhir/harmattan
```
The images have one too: `gh attestation verify oci://ghcr.io/harmattan-fhir/harmattan:1.1.0 --repo harmattan-fhir/harmattan`.

## The libraries we use
- Few, listed in `go.mod` with their licences in `THIRD_PARTY_NOTICES.txt`. A new one needs a reason.
- Every change, and every Monday, is scanned for known weaknesses with `govulncheck`. A weakness that Harmattan can reach stops a release until it is fixed.
- Updates arrive as pull requests a week after they are published, and pass every test before they merge.
- Release and test workflows use actions pinned to an exact commit.

How Harmattan protects records is in [Security and privacy](../docs/security.md).
