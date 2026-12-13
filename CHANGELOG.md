# Changelog

Every release of mydi, newest first. Versions follow [semantic versioning](https://semver.org/). From `v1.0.0` every name the root
package exports is kept, with its meaning, for all of `v1`; a breaking change takes `v2` and its module path
([ADR-0010](docs/adrs/ADR-0010.md)). Add each change under `## Unreleased` in the commit that makes it.

## v1.2.0 (2026-12-13)

System exclusive on Windows, and a fix for what its absence broke.

- System exclusive is sent and heard on Windows, as messages of up to 1,024 data bytes ([ADR-0013](docs/adrs/ADR-0013.md)).
- On Windows, a system exclusive closed the port it was sent to, stopped its clock and dropped what was queued, so a `.mid` file that
  begins with a reset, as about half do, lost notes. A message a device does not take is now left out on its own.
- A release no longer attaches the `mydi` command's binaries: install it with `go install github.com/pomentum/mydi/cmd/mydi@latest`.

## v1.1.0 (2026-12-13)

Additions within `v1`: writes at a time on the hub's timeline, where a followed source is, and Standard MIDI Files read and played.

- `Hub.SendTimed` sends events each at its own time on the hub's timeline (`Timed`, nanoseconds as `Now` reads it), up to 60 s ahead,
  with no rounding; a time already past is played at once and counted in `Timing.PastDue` ([ADR-0011](docs/adrs/ADR-0011.md) part A).
- `Following.Place` says where a followed source is (`Place`: a song pulse, its time, the pulse interval, whether the tempo is moving),
  and `Place.TimeOf` when any later pulse falls, so a program places notes on the source's beats ahead of them (ADR-0011 part B).
  `Hub.Following` gives a source's following, one made by `FollowFrom` included.
- Standard MIDI Files (`.mid`, format 0 and 1): `ReadSong` reads one into a `Song`, its messages in time order through its tempos, and
  `Hub.PlaySong` plays it on a port, returning a `Playing` to stop it ([ADR-0012](docs/adrs/ADR-0012.md)).
- A source's Stop that comes late, one pulse sent on past it, no longer moves the song's place a pulse ahead of the source's.
- `Hub.Close` ends the followings (`Following.Place` answers false), and a closed hub opens no port again: a call that would have
  answers `ErrNoPort`.
- Fixed two data races in `v1.0.0`: the time thread read a following's job time while the following wrote it, and a port's output was
  read without the port's lock while its writer closed it after a failed write.
- On a Linux kernel without ALSA's files in `/proc` (WSL's, for one), a port is named by its card's id, read from `/sys`, and no
  longer by the card's number, which changes with the order devices are plugged in.
- Not done before `v1.1.0`: native Linux and the Raspberry Pi are untested with a device (tried in WSL 2,
  [RES-0006](docs/research/RES-0006.md)), and notes placed with `Following.Place` are not measured at a device.

## v1.0.0 (2026-12-13)

The API settles: what the root package `github.com/pomentum/mydi` exports is kept for all of `v1`. Timing is not part of the promise;
what it was measured to do, and what was not measured, is in the README and [notes at a synth](docs/research/RES-0005.md).

- Breaking: 14 names the tests alone used leave the API ([ADR-0010](docs/adrs/ADR-0010.md) part A): the lander's
  (`Lander`, `NewLander`, `LanderConfig`, `DefaultLander`), the remaker's (`Remaker`, `NewRemaker`, `Send`) and the echo test's (`Echo`,
  `NewEcho`, `Dither`, `EchoNone`, `EchoYes`, `EchoSuspect`, `EchoUnknown`). A program uses them through the hub, as before:
  `SetLanding`, `Hub.Follow` with its `RemakeConfig` and `EchoConfig`, `Hub.FollowFrom`, and the counts in `Hub.Timing` and
  `Hub.Follows` are unchanged. The v1 promise covers the root's names only, not `mydi/src`.
- Notes at a synth measured again for an hour, quiet and beside 16 busy goroutines, the clock through a drum machine for 10 minutes,
  and the cost in CPU and memory ([RES-0005](docs/research/RES-0005.md)). ADR-0009's faster stand-down is deferred: in those hours the
  writer never stood down, and the late notes came from the driver's call or a late wake.
- CI checks every push and pull request: the Go job as before, `govulncheck`, a secret scan with `gitleaks`, and each commit's message.
  A tag `vX.Y.Z` on `main` makes the GitHub release from this file, with `mydi` for Linux (amd64, arm64) and Windows (amd64), their
  checksums and the coverage report.
- Not done before `v1.0.0`, and so not promised: Linux and the Raspberry Pi are untested with a device (their tests pass, on virtual
  ports and recordings); an hour beside a DAW playing a heavy project, with a track of its own to the same synth; the hour beside a
  model and busy threads a second time; a method in the measuring guide for the delay from a note to its sound.
- The tests, CI and the release build with Go 1.27.5, which fixes a vulnerability of `encoding/json` in 1.27.1 that `govulncheck`
  finds reachable (GO-2026-7038); `go.mod` still names 1.27.1 as the least version. A program built with mydi takes its own Go's
  standard library: build with Go 1.27.5 or later.
- The repository follows the organisation's template: the decisions are `docs/adrs/ADR-NNNN.md`, the reports `docs/research/RES-NNNN.md`
  and the guides `docs/guide/`; `CONTRIBUTING.md`, issue forms, a pull request template, `.editorconfig`, `.gitleaks.toml`, and the
  licence stated per path (`REUSE.toml`, `LICENSES/`).

## v0.1.0 (2026-11-20)

The first release.

- Events as JSON, one MIDI 1.0 message each, with `Encode`, `Decode` and a running-status `Parser`.
- The machine's ports: ALSA's raw MIDI on Linux, WinMM on Windows, no cgo; virtual ports of files for tests and tryouts; a USB device's
  port found by its identity.
- The `Hub`: ports opened when used, events played now or at their time, held notes released per owner, input handed on with its time.
- One time thread for every timed write, on the system's own clock and timer at a priority Windows serves on time, its stalls counted
  (`Hub.Timing`).
- A writer per port, so a driver that holds a write holds only its port; each timed write handed ahead and landed on its time, standing
  down under load.
- A device's clock followed and sent on (`Hub.FollowFrom`, `Hub.Follow`), every pulse counted from Start to Stop, its transport, tempo,
  bars and beats told to listeners; an echo test for a clock that comes back.
- Measures of a machine's timing and of where its system stamps input, as functions and as the `mydi` command (`timing`, `loopback`,
  `follow`).
