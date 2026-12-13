# Contributing to mydi

Thank you for helping. Bug reports, questions, documentation fixes and pull requests are welcome.

## Before you start

- **A security problem** goes through private reporting, never a public issue: see [SECURITY.md](SECURITY.md).
- **A bug or a feature request:** open an issue. For a larger change, open the issue first, so the design can be agreed before the
  code is written.
- **A change to how time is kept, how ports are written or how a clock is followed** needs an architecture decision record first:
  read [docs/adrs/README.md](docs/adrs/README.md).

## Where the rules are

The rules for working on mydi are written once, for people and coding agents alike, in [DEVELOPMENT.md](DEVELOPMENT.md): the layout,
the commands, the rules of the code and the tests, and git. [AGENTS.md](AGENTS.md) sums up the hard ones for coding agents.

## A pull request

1. Fork the repository and branch from `main`. To bring the branch up to date, merge `main` into it. Never rebase: no `git rebase`,
   no `git pull --rebase`, no interactive history editing.
2. Make the change with its tests and its docs: the [changelog](CHANGELOG.md) under `## Unreleased`, and the README, the guides,
   `doc.go` or `DEVELOPMENT.md` where the change touches them.
3. Run the checks DEVELOPMENT.md names (gofmt, vet for Linux and Windows, the tests), in the pinned Go image when your Go differs.
   They are what CI runs.
4. Write commit messages as [conventional commits](https://www.conventionalcommits.org/): `type(scope): summary`, lower case, no
   trailing period, of the types DEVELOPMENT.md lists. CI checks each one.
5. Open the pull request.

## Data and privacy

Code, tests, recordings, commit messages and docs use neutral data only: no names of a machine or of a device's owner, no real hosts,
addresses or local paths, and never a password, key or token. A recording names its device by kind ("a drum machine").

## Licence

By contributing, you agree that your contribution is licensed as the rest of the repository is: [`LICENSE`](LICENSE) names the main
licence, and [`REUSE.toml`](REUSE.toml) says which licence covers which path.
