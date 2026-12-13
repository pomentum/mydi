# Developing mydi

The rules for working on mydi, for people and for coding agents. [AGENTS.md](AGENTS.md) and [CLAUDE.md](CLAUDE.md) point here and do
not repeat them.

## Layout

```
go.mod, go.sum          the module github.com/pomentum/mydi, every dependency pinned
doc.go                  the package's documentation, as pkg.go.dev shows it, and its go:generate line
mydi.go                 generated: every name src/ exports, forwarded, so programs import the root (go generate at the root)
example_test.go         the examples pkg.go.dev shows, which Go reads only beside the package
src/                    the library's code (package src)
  event.go              events as JSON, Encode, Decode, the running-status Parser
  port.go               drivers and ports, IDOf, Virtual ports of files
  alsa_linux.go         System on Linux and the Pi: ALSA's raw MIDI device files
  winmm_windows.go      System on Windows: Winmm.dll, input stamped by the system
  system_other.go       System elsewhere: no port
  device_port.go        a USB device's port, found by its identity
  devices.go            a MIDI device coming or going, and until when Windows may hold writes for it
  hub.go                the Hub: ports opened when used, Send, SendTimed, Release, Panic, Clock, Listen, Close
  scheduler.go          the time thread (ADR-0003): one queue on one timeline, its counts
  timeline_*.go, tick_*.go  the timeline and the timer per system (the performance counter and MMCSS on Windows)
  writer.go, lander.go  each port's writer (ADR-0006, ADR-0007) and its landing (ADR-0008)
  follow.go             the Follower: a device's clock in, tempo and phase out (ADR-0004 part C)
  remake.go             the Remaker: the clock sent on, counted (ADR-0004 part D, ADR-0005)
  echo.go               the echo test, a loop guard (ADR-0005 part B)
  following.go, tell.go a followed clock on the hub, and what its listeners hear (ADR-0004 part E)
  place.go              where a followed source is, published for a program to read (ADR-0011 part B)
  song.go, play.go      Standard MIDI Files read (ReadSong), and a song played on a port (PlaySong) (ADR-0012)
  loopback.go, measure.go the measures: where a system stamps input, the clock's own timing
  internal/forwards/    the generator of mydi.go
tests/                  every test, black-box (package mydi_test); tests/testdata/ holds recorded devices
cmd/mydi/               the measuring tool (ADR-0001 part E)
docs/guide/             how it works (drawn), how to use and measure it
docs/adrs/              the decisions, ADR-0000.md onwards; template.md
docs/trials/            the uses mydi sets out to cover, TST-0001 onwards
docs/research/          the measurements and research behind the decisions, RES-0001.md onwards
.github/                CI and the release (workflows/), the issue forms, the pull request template
LICENSE, LICENSES/, REUSE.toml  the licence, Apache-2.0, stated per path (the REUSE specification)
```

## Commands

`go.mod` names Go 1.27.1, the least version mydi builds with; the tests, CI and the release use Go 1.27.5, its newest patch, which
fixes the standard library's known vulnerabilities that `govulncheck` finds in 1.27.1. With another Go on the machine, run everything
in the pinned image, from the repository's root:

```sh
MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD:/src" -w /src -e CGO_ENABLED=0 \
  golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f \
  sh -c 'gofmt -l . && go vet ./... && GOOS=windows go vet ./... && go test ./...'
```

That is what CI runs (`.github/workflows/ci.yml`), the tests with coverage: each run's summary page shows the total and every
file's share, and its artifact `coverage` holds the whole report line by line (`coverage/index.html`). The Windows files count as
not covered there, since their tests run on Windows. It also builds `cmd/mydi` for Linux, Windows and arm64, and the Windows test
binary. `MSYS_NO_PATHCONV=1` is for Git Bash on Windows; elsewhere it does nothing.

CI runs on every push and pull request, in four jobs: `go` (the above; the check `main`'s protection requires), `vulnerabilities`
(`govulncheck`, pinned, for Linux and Windows), `secrets` (`gitleaks`, its archive checked against a digest, over the files and the
history) and, for a pull request or a push to `main`, `commits` (each commit's subject and trailers against the rules under Git below;
merges keep git's own subject).

A tag `vX.Y.Z` pushed on `main`, or a release candidate `vX.Y.Z-rc.N`, runs the release (`.github/workflows/release.yml`). It refuses a
tag that is not one, a commit not on `main`, a commit whose `go`, `vulnerabilities` or `secrets` did not pass, and a version with no
dated section in `CHANGELOG.md`; then it runs the tests in the pinned image, makes the GitHub release with that section as its notes
and the coverage report, and waits until the module proxy serves the version. No binaries are attached: mydi is a library, and `cmd/mydi`
is installed with `go install`. A release candidate is a prerelease, its section `## vX.Y.Z-rc.N (date)`; a version is the latest
release.

### The tests that need Windows

WinMM, the performance counter, the waitable timer and MMCSS are Windows's own, and CI has no Windows runner. Build the test binary in
the image and run it on a Windows machine:

```sh
# in the image
GOOS=windows go test -c -o bin/mydi.test.exe ./tests
# then on Windows, from tests/ (testdata/ is read relative to the folder it runs in)
cd tests && ../bin/mydi.test.exe
../bin/mydi.test.exe -test.run TestWindows -test.v
```

### Measures, run only when asked

These depend on the machine and what else runs on it, so they are measures, not checks: they fail on nothing but a clock that does not
run, and no CI runs them.

```sh
# the clock against its grid, 20 s at 120 BPM; _LOAD=n adds n goroutines allocating flat out (or together at _MBPS megabytes a
# second), _SECONDS sets its length, _PORT=<id> plays it on a real port too, _NOTES=n writes n note offs a second beside it
MYDI_TIMING=1 ../bin/mydi.test.exe -test.run TestClockTiming -test.v
MYDI_TIMING=1 MYDI_TIMING_LOAD=4 MYDI_TIMING_MBPS=200 ../bin/mydi.test.exe -test.run TestClockTiming -test.v
# the follower's jittered cases drawn with more seeds than the default twenty
MYDI_FOLLOW_SEEDS=200 go test -run "TestTheFollower|TestARamp|TestAJump|TestDropouts" ./tests
```

`cmd/mydi` measures a machine end to end; [the measuring guide](docs/guide/measuring.md) explains its reports.

## Rules

- **Pure Go.** No cgo; the standard library and `golang.org/x/sys` only. A new dependency is pinned exactly, needs an ADR saying why,
  and adds a row to [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) in the same commit.
- **The code is in `src/`, the API at the root.** Programs import `github.com/pomentum/mydi`; `mydi.go` forwards every name `src/`
  exports and is generated: after adding, renaming or removing an exported name, run `go generate` at the root and commit `mydi.go`
  (CI and `TestTheRootForwardsEveryNameSrcExports` refuse it out of step). Methods come with their types, so a new method needs nothing.
  A name `src/` exports for the tests alone, not for programs, carries the directive `//mydi:unforwarded` as the last line of its doc
  comment, and `mydi.go` leaves it out: the API, and what `v1` promises, is the root's names only ([ADR-0010](docs/adrs/ADR-0010.md)).
- **The API is what a MIDI program needs.** Who may use a port, who owns what is sent and where input goes are the caller's
  (`NewHub`'s arguments); the library decides none of them (ADR-0001 part C). An exported name is documented; a change to one is a
  change of version (`v0.x` while it settles: a minor for a break, a patch otherwise).
- **The time thread never waits on a driver.** It hands each write to the port's writer (ADR-0007); a new timed write goes through it.
  Nothing on its path allocates per pulse or reads the wall clock (ADR-0003 parts A and B).
- **Stalls are counted, not hidden** (ADR-0003 part D): a new way a write can be late adds its count to `Timing`.
- **A note started is a note ended**: anything that drops writes keeps note offs and All Notes Off (ADR-0006 part C).
- **Tests are black-box** (`package mydi_test`), live in `tests/` (the examples alone beside the package), reach the library only through what it exports (the root's names, and `mydi/src`'s for
  those marked `//mydi:unforwarded`), and wait for conditions, never fixed
  sleeps, except before a check that something did not happen. A test that needs a device plays a recording (`tests/testdata/`) or a
  virtual port, never the machine's own ports.
- **Decisions first.** A change to how time is kept, how ports are written or how a clock is followed gets an ADR (from
  `docs/adrs/template.md`, named `ADR-NNNN.md` by the next number) before the code, with its evidence; a measurement goes in
  `docs/research/` as `RES-NNNN.md`, with its evidence label ([ADR-0000](docs/adrs/ADR-0000.md)).
- **Docs with the change**: the README and the guides when the API or a command changes; this file when the layout, commands or rules
  do; `doc.go` for what pkg.go.dev shows.
- **Nothing private.** No names of a machine, its devices' owners, paths of a person's machine, or credentials, in code, tests,
  recordings, reports or commit messages. A recording names its device by kind ("a drum machine"), never by its owner's setup.
- **LF line endings** everywhere (`.gitattributes`).

## Git

- Commit messages are conventional commits, lower case, plain English: `feat(clock): ...`, `fix(follow): ...`, `docs: ...`; types
  `feat`, `fix`, `docs`, `test`, `perf`, `refactor`, `ci`, `chore`.
- Commits are the owner's. No AI co-author line or attribution in a message or trailer.
- Never rebase; merge. Topic branches are `wip/<topic>`, merged into `main`.
- No push, tag or release without the owner's approval. A release is a tag `vX.Y.Z` on `main`, its entry in `CHANGELOG.md` dated in the
  same change; the release workflow makes the GitHub release from it, and the Go module proxy and pkg.go.dev take it from there.
