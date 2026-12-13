# ADR-0009: Stand-downs kept in time, and late writes kept with their times

| Part | Decision | Status |
|---|---|---|
| A | A writer's landing window and its stand-downs are kept in time on its timeline, not in writes: more than 2 writes late in the last 2 s stands it down for 4 s, doubling up to 32 s; the same as ADR-0008 part B for a clock at 120 BPM | Proposed |
| B | Each port keeps its last 32 late writes with their times (when it was due, how late, landed or written standing down, how long the driver's call took), in its timing, in a ring made when the writer starts | Proposed |

**Status:** Proposed, 2026-12-13.
**Date:** 2026-12-13
**Deciders:** the owner
**Evidence:** [notes at a synth](../reports/notes-at-a-synth.md): an hour of notes beside a heavy program, the writer's stand-down count
against the tail [V-exp]; `src/lander.go`, where the window and the stand-downs are counted in writes [V-code]. To come before it is
accepted: the A/B below.

## Context

[ADR-0008](0008-a-landing-that-stands-down.md) part B counts in writes: more than 2 late of the last 96 stands the writer down for 192,
doubling up to 1,536. Its constants were measured on a clock's pulses, 48 a second at 120 BPM, so the window is 2 s and a stand-down 4 s
to 32 s. A port that plays notes writes far less often. At a note every 250 ms the window is 12 to 24 s and a stand-down 24 s to over
6 minutes [Inf, from `src/lander.go`]: the writer sees load come long after it came and keeps standing down long after it went, the
opposite of ADR-0008's aim, a landing back within seconds of a machine going quiet. A port carrying a clock and notes counts both, so
its window shrinks as soon as the clock starts.

Measured with notes, an hour a block through a USB synth ([the report](../reports/notes-at-a-synth.md)) [V-exp]: the stand-down count
was 0 on a quiet machine, and 1,344 to 3,543 of 4,800 timed writes under the harshest load, and it did not foretell the tail (a block with
1,344 was clean, one with 2,978 was not). One note in an hour came 17 ms late; nothing mydi keeps says when, so whether the writer was
landing, standing down or held in the driver at that moment cannot be told.

The rule on stalls ([ADR-0003](0003-one-time-thread.md) part D) asks that a late write be counted; a count alone cannot be laid beside a
system trace or a recording to find what took the thread.

## Decision

### A. The window and the stand-downs in time

The lander is told each landed write's due time on the writer's timeline, which the writer already holds; it reads no clock of its own.
It stands down when more than 2 of the writes due in the last 2 s were late (woken after their time, or written more than 0.3 ms after
it, as now), for 4 s; a stand-down that comes within 2 s of the last one's end lasts twice as long, up to 32 s. The limit stays a count,
not a share: three late writes in 2 s stand a port down whatever its rate, so a port that writes rarely stands down for a burst of late
writes, not for one now and then. `LanderConfig` takes durations in place of counts.

The window holds at most the writes 2 s can hold at the fastest rate the hub sends (a clock at its highest tempo), made when the writer
starts; nothing is allocated per write.

### B. Late writes kept with their times

Each port's writer keeps its last 32 late writes in a ring made when it starts: when the write was due (on the hub's timeline, with the
hub's start beside it, so a program can lay it beside a recording), how late it went out, whether it was landed or written standing
down, and how long the driver's call took. `PortTiming` carries them, oldest first; a write late past 1 ms, or one the driver held past 2 ms, goes in.
The counts stay as they are.

## Options considered

| Option | For | Against |
|---|---|---|
| Keep ADR-0008's counts | Measured, settled | 6 to 12 times slower for notes than measured for; a port's behaviour changes with what else it carries |
| Scale the counts by the port's write rate | Keeps the counts' meaning | The rate itself has to be measured and moves; one more estimate in the writer |
| **The window and the stand-downs in time (chosen)** | The same as ADR-0008 for a clock at 120 BPM; the same seconds for any rate | A sparse port needs a burst of late writes to stand down, so it lands under load more often than now; to be measured |
| No landing for writes that are not pulses | Notes are rarely heard for their spacing as a clock is | The quiet machine's 0.40 ms at a synth is the landing's; gives up a measured gain |
| A full trace of every write | Everything | Allocates or fills memory per write; the time thread's path must not |

## Consequences

- Easier: a port that plays notes stands down and comes back on the seconds ADR-0008 chose; a late note can be found in a recording or a
  system trace by its time.
- Harder: `LanderConfig` changes shape and `PortTiming` grows, both exported, so this lands before `v1.0.0` or waits for `v2`; the window
  is sized for the hub's fastest clock.
- Revisit when: the A/B shows a sparse port landing late under load more than ADR-0008's counts let it; or 32 late writes are too few to
  find a stall in an hour.

## Action items

- [ ] An A/B on Windows before accepting: an hour of notes at a synth, a note every 250 ms, ADR-0008's counts against part A's times, on a
  quiet machine and beside a heavy load; and a clock at 120 BPM with both, which should not differ.
- [ ] `lander_test.go` for part A at a clock's rate and at a note's, on a virtual timeline.
- [ ] Part B's ring in `PortTiming`, its JSON, and `mydi timing` printing the late writes.
- [ ] With part B, find the 17 ms note's like in a rerun of the heavy hour block, beside a Windows performance trace.
