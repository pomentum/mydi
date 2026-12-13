# Research

The measurements and research behind mydi's decisions, one report a file, named by its id alone (`RES-NNNN.md`). They were made while
mydi was the MIDI part of a larger program, an agent that ran its users' work on a person's machine, and are kept as they were written,
reworded where they named that program: **the program** is the process around the hub, **a client** one of the program's users sending
MIDI through it, and **the program's MIDI test** its end-to-end test. The commands they name are those of that time; mydi's own
measures are `mydi timing`, `mydi loopback` and `mydi follow` ([the measuring guide](../guide/measuring.md)). Each claim carries its
evidence label ([ADR-0000](../adrs/ADR-0000.md)).

The decision records carry their own measurements too: each ADR from [0003](../adrs/ADR-0003.md) to
[0008](../adrs/ADR-0008.md) keeps the results, tables and runs that decided it, from every point of view measured:
at the hub (each pulse against its grid), at the device (pulses sent back by a synth, its tempo display), through a loopback, as a
service, under load, and for an hour.

| Report | What it answers | Decisions |
|---|---|---|
| [A tight MIDI clock from the hub on Windows](RES-0002.md) | How the best tools keep time, why Windows makes it hard, what Go adds, and how well the hub's clock keeps time: idle, loaded, as a service, for an hour through a synth | [0003](../adrs/ADR-0003.md), [0006](../adrs/ADR-0006.md), [0007](../adrs/ADR-0007.md), [0008](../adrs/ADR-0008.md) |
| [Following a device's MIDI clock](RES-0003.md) | Where the system stamps input, the follower and the re-made clock on generated and recorded sources, then real devices | [0004](../adrs/ADR-0004.md), [0005](../adrs/ADR-0005.md) |
| [MIDI timing and the clock's grid](RES-0001.md) | How the hub keeps its grid, what stalls it, and the plan in order of cost, written before the Windows measures | [0003](../adrs/ADR-0003.md) |
| [The clock spike](clock-spike/README.md) | The throwaway Windows program that compared timing strategies first (Go's timers, waitable timers, MMCSS, priorities), with its results; a module of its own, run as its README says | [0003](../adrs/ADR-0003.md) |
| [The clock through a drum machine, as a library](RES-0004.md) | mydi on its own, measured with `mydi timing --back` through a drum machine over USB, idle and loaded, and following its clock (2026-11-20) | [0003](../adrs/ADR-0003.md), [0008](../adrs/ADR-0008.md) |
| [Notes at a synth, beside a heavy program, for an hour](RES-0005.md) | How close to their time notes sound at a USB synth, measured from its audio: quiet, beside a model and busy threads, beside a DAW (2026-12) | [0009](../adrs/ADR-0009.md), [0010](../adrs/ADR-0010.md) |
