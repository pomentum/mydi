# ADR-0010: What v1.0.0 promises, and what it rests on

| Part | Decision | Status |
|---|---|---|
| A | From `v1.0.0` every name the root exports is kept, with its meaning, for all of `v1`; a break takes `v2` and its module path. Before the tag, each exported name is reviewed and those that exist only for the tests to reach are made internal or kept on purpose | Proposed |
| B | Timing is not part of the promise: the release says what was measured, on what, and what was not, and the counts in `Hub.Timing` are the promise that a late write is seen | Proposed |
| C | `v1.0.0` is tagged once the list below is done, or each item left is named in its release notes as not done | Proposed |

**Status:** Proposed, 2026-12-13.
**Date:** 2026-12-13
**Deciders:** the owner
**Evidence:** the reports in [docs/reports](../reports/README.md), [notes at a synth](../reports/notes-at-a-synth.md) above all; the
trials in [docs/trials](../trials/README.md); `mydi.go`, 98 exported names [V-code].

## Context

`v0.1.0` came out on 2026-11-20 ([ADR-0001](0001-mydi-a-go-midi-library-of-its-own.md) part A: `v0.x` while it settles, a minor for a
break). The owner wants `v1.0.0`. Under semantic versioning that is a promise about the API, not about time: a program built on `v1`
builds on every later `v1`. What a MIDI library is chosen for, though, is timing, and timing depends on the machine, which mydi does not
own.

The timing evidence today [V-exp]: clock pulses through a synth on Windows, idle, loaded, as a service and for an hour, inside the program
mydi began in ([the Windows report](../reports/midi-clock-on-windows.md)); pulses through a drum machine as a library, a minute each
([the drum machine](../reports/clock-through-a-drum-machine.md)); a device's clock followed
([following](../reports/following-a-midi-clock.md)); and notes at a synth for an hour beside a heavy program ([notes at a synth](../reports/notes-at-a-synth.md)). All on Windows 11, one
machine, at the defaults. Linux has its tests in CI and no device measured; its time thread runs on Go's timers
([ADR-0003](0003-one-time-thread.md) part E is still proposed).

Some exported names are there because the tests are black-box and reach the library only through what it exports: `Lander`,
`NewLander` and `LanderConfig` are used by `tests/lander_test.go` alone, and `DefaultLander` is a variable a program could change
under a running hub [V-code]. [ADR-0009](0009-stand-downs-in-time-and-late-writes-kept.md) would change `LanderConfig` and grow
`PortTiming`; under `v1` that waits for `v2`.

## Decision

### A. The API promise

From `v1.0.0` the names `mydi.go` forwards keep their signatures and meaning across `v1`: a removed or changed name, a field's meaning or
a JSON key changed, is a break and takes `v2`. Before the tag every exported name is reviewed against ADR-0001 part C (what a MIDI
program needs): kept, made internal (with its test moved behind the hub's behaviour or into `src/` as an internal test, which needs
DEVELOPMENT.md's test rule changed for it), or kept on purpose and documented as such. A variable a program could change while the hub
runs becomes a constant or a function.

### B. Timing, stated

The release notes and the README say what the numbers cover: one Windows 11 machine, one USB synth, one drum machine, the defaults; the
99th percentile at the synth on a quiet machine and beside a load, the worst in an hour; and what was not measured. They promise no
figure. What they promise is that mydi counts what it cannot keep: every late or stood-down write is in `Hub.Timing`
([ADR-0003](0003-one-time-thread.md) part D).

### C. What v1.0.0 rests on

| # | Item | Who | Before the tag |
|---|---|---|---|
| 1 | ADR-0009 decided: accepted and built, or rejected, since it changes exported names | the owner, then code | Yes |
| 2 | The exported names reviewed (part A) | code, the owner signs off | Yes |
| 3 | Each hour block of [notes at a synth](../reports/notes-at-a-synth.md) run a second time (quiet; the model and 16 stand-in threads), so each is a pass or a fail | the owner, on the machine | Yes |
| 4 | An hour with a DAW playing a heavy project, a MIDI track of its own sending to the same synth | the owner, on the machine | Yes, or named as not done |
| 5 | A device on Linux: `mydi timing --port <id> --back <id>` through a synth or a drum machine, idle and loaded, on a PC and a Raspberry Pi | the owner, on the device | Yes, or Linux named as untested on devices |
| 6 | A method in [the measuring guide](../guides/measuring.md) for the delay from a note to its sound, by audio capture | code and the owner | No |
| 7 | The release notes and README as part B says, and `CHANGELOG.md` dated with the tag | code | Yes |

A timing test in CI is not on the list: DEVELOPMENT.md keeps timing as measures, since a shared runner's timing is noise; the landing's
logic is tested on a virtual timeline (`lander_test.go`).

## Options considered

| Option | For | Against |
|---|---|---|
| Tag `v1.0.0` now | Users get the promise at once | ADR-0009 and the test-only names would be frozen, or wait for `v2` |
| **Tag after the list (chosen)** | The API is settled before it is frozen; the evidence says what it covers | Weeks of runs on the owner's machine and devices |
| Promise timing figures | What users choose a MIDI library for | mydi does not own the machine; a figure true on one is false on another |
| Stay at `v0.x` until Linux is measured on devices | Both systems even | Holds the promise back for a system no user has asked about yet |

## Consequences

- Easier: a program pins `v1` and builds on it; the release says plainly what was and was not measured.
- Harder: every exported name is now forever within `v1`; a change to the landing's settings after the tag waits for `v2` or is added
  beside the old.
- Revisit when: a user needs a change the promise forbids; or Linux is measured on a device and differs.

## Action items

- [ ] The list in part C, in its order.
- [ ] A trial for notes beside a heavy program, if the owner wants it covered as a use (TST-0001 covers notes and a clock, quiet).
