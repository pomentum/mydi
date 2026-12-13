## What and why

<!-- What this changes, and the problem it solves. Link the issue, and the ADR it follows. -->

## How it was checked

<!-- The tests and checks you ran, or the manual check. For a claim about timing or behaviour, say whether it is verified (test,
measurement, source) or inferred, and where a measurement ran. -->

## Checklist

- [ ] The checks DEVELOPMENT.md names pass (gofmt, vet for Linux and Windows, the tests), in the pinned Go image when your Go differs
- [ ] After adding, renaming or removing an exported name: `go generate` at the root, and `mydi.go` in the change
- [ ] A change to how time is kept, how ports are written or how a clock is followed has an ADR in `docs/adrs/` first
- [ ] The docs the change touches are in this change: the README and the guides, `DEVELOPMENT.md`, `doc.go`, `CHANGELOG.md` under `## Unreleased`
- [ ] A dependency added is pinned, has an ADR and a row in `THIRD_PARTY_NOTICES.md`
- [ ] No secrets, keys, tokens, real hosts, local paths or names of a person's machine or devices; neutral data only
- [ ] Commits are conventional and lower case, authored by the owner, with no AI attribution
