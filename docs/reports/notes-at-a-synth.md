# Notes at a synth, beside a heavy program, for an hour (2026-12)

**Question.** How close to their time do notes played through mydi sound at a hardware synth, on a quiet machine and beside a program
that loads it, over an hour? **Date: 2026-12-13** (recorded; the runs before it). **Evidence:** [V-exp] measured by a real-time program
built on mydi, which plays notes to a synth while a 100M-parameter model runs inference beside it, on one Windows 11 machine (the owner's),
one USB MIDI synth, mydi at its defaults (the 1 ms landing of [ADR-0008](../adrs/0008-a-landing-that-stands-down.md), the lead off). The
recorders and the analysis were that program's own throwaway tools, not mydi's; the mydi version of each run is not recorded here.

Every other report times clock pulses. This one times notes, the use [TST-0001](../trials/TST-0001.md) names first, and at the
synth's own output rather than at the hub.

## Method

- **At the send call:** each note's write against its time, as the program saw it, on a quiet machine for six hours and under a full CPU
  load (every core busy) for one run and six 30-minute blocks.
- **At the synth:** the synth's own USB audio recorded at 48 kHz, each note's onset found by template matching, and the straight-line
  drift between the synth's audio clock and the machine's (about 54 ppm) removed, so what remains is each note's error against its
  time. One hour a block, a note every 250 ms (14,400 notes). The load beside it: the model alone, or the model and 16 or 24 stand-in
  threads (busy work standing in for the rest of a program).
- **With a DAW:** 10-minute blocks with a DAW looping its bundled 15-track demo project, its main output turned down, its CPU meter at
  12 to 25%. In the hour blocks the DAW was open but idle.

## Results

**At the send call.** A quiet machine: 99th percentile about 1 ms, the worst in six hours 2.8 ms. Under a full CPU load the worst was
146 ms once; the six 30-minute blocks that followed had worsts of 10.6 to 17.4 ms, and the 146 ms did not come again. The lead
(`SetLead`) gained nothing.

**At the synth, an hour a block:**

| Beside it | Runs | 99th percentile | 99.9th | Worst | Notes over 10 ms |
|---|---|---|---|---|---|
| Nothing | 1 | 0.40 ms | 0.59 ms | 2.2 ms | 0 |
| The model and 16 stand-in threads | 1 | 1.36 ms | 3.27 ms | 17.0 ms | 2 (17.0, 10.5) |
| The model and 24 stand-in threads | 2 | 1.15, 1.30 ms | 3.74, 2.26 ms | 4.1, 3.3 ms | 0 |

**With a DAW playing, 10 minutes a block:**

| Beside it | 99th percentile | Worst |
|---|---|---|
| The DAW alone | 0.72 ms | 2.6 ms |
| The DAW and the model | 0.68 ms | 1.1 ms |
| The DAW, the model and 16 stand-in threads | 3.08 ms | 7.0 ms |

**The landing.** The writer's `StoodDown` count ([ADR-0008](../adrs/0008-a-landing-that-stands-down.md) part C) was 0 in the quiet,
model-alone and DAW blocks, and 1,344 to 3,543 of 4,800 timed writes in the harshest. It did not foretell a bad tail by itself: a block
with 1,344 was clean, one with 2,978 was not. The longest driver call (`LongestWriteMs`) was 5.8 ms in the worst block, against 0.3 to
0.7 ms with no stand-in threads.

**Not repeated.** Three earlier 10-minute blocks with the model and the stand-in threads gave a 99th percentile of 3 to 7 ms; the hour
blocks did not show it again. The cause was not tested.

## Reading it

On a quiet machine notes land at the synth well inside [ADR-0003](../adrs/0003-one-time-thread.md)'s budget (0.40 ms at the 99th
percentile, close to ADR-0008's 0.33 ms for pulses), and stay there beside a DAW playing a light project. The tail is what load costs: the
99.9th percentile moves to 2 to 4 ms and, once in an hour, a note comes 17 ms late. Against the limits the program set itself (a 99th
percentile within 2 ms, a 99.9th within 5 ms, the worst note in an hour within 10 ms), mydi meets all three on a quiet machine and misses
the worst note in the one hour block with 16 stand-in threads and the model.

Why that note came 17 ms late (about 1,890 s in) cannot be told from what mydi keeps: its timing holds counts, not when a write was
late [Inf]. [ADR-0009](../adrs/0009-stand-downs-in-time-and-late-writes-kept.md) proposes keeping the late writes with their times.

At a note every 250 ms, ADR-0008's window of 96 writes spans 12 to 24 seconds (as the note offs are timed too or not), against 2 seconds
for a clock's pulses at 120 BPM: the writer stands down and comes back 6 to 12 times slower for notes than the constants were measured for
[Inf, from `src/lander.go`]. That may be why its count and the tail disagree; ADR-0009 proposes a window in time.

## What it does not show

The delay from a note to its sound (only each note's error against its time, the steady part removed with the drift); a DAW playing a
heavy project for an hour; Linux, macOS or a Raspberry Pi with a device; another synth or USB audio path; a real-time kernel; many ports
at once. The quiet and 16-thread hour blocks were run once each, so they are observations, not a pass or a fail.
