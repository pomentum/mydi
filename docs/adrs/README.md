# Decisions

mydi's architecture decision records, one file per decision, named by its id alone (`ADR-NNNN.md`), written as [ADR-0000](ADR-0000.md)
says, from [template.md](template.md). Code cites a decision by its number and part (`ADR-0003 part D`). The evidence each names is a
test of the package or a report in [docs/research](../research/README.md).

| ADR | Decision | Status |
|---|---|---|
| [0000](ADR-0000.md) | Record architecture decisions, with parts, statuses and labelled evidence | Accepted |
| [0001](ADR-0001.md) | mydi, a Go MIDI library of its own: its module and versions, its code in `src/` forwarded at the root, pure Go, its public API, tests at two levels, the measuring tool | Accepted (`v0.1.0`) |
| [0002](ADR-0002.md) | Events as JSON, one MIDI 1.0 message each, played at their time; held notes released per owner; ALSA, WinMM and virtual ports; a USB device's port by its identity | Accepted (A, D not this library's) |
| [0003](ADR-0003.md) | One time thread owns every timed write, on the system's own clock and timer, at a priority the system serves on time; stalls counted | A to D Accepted; E Proposed |
| [0004](ADR-0004.md) | Following a device's MIDI clock: the system's stamps, a robust line, the count kept from Start to Stop, listeners told the transport and tempo | Accepted; amended by 0005 |
| [0005](ADR-0005.md) | A followed clock that moves is sent on from the source's own pulses; the echo test a loop guard; two criteria per pulse | Accepted |
| [0006](ADR-0006.md) | A driver that holds a write holds only its port; what waited released by its kind; a stuck call given up; the process above normal | C, D, F Accepted; A, B, E superseded by 0007 |
| [0007](ADR-0007.md) | Every port its own writer from the start, each timed write handed about 2 ms ahead | Accepted |
| [0008](ADR-0008.md) | Each writer lands its writes on their time, standing down while it lands late | Accepted |
| [0009](ADR-0009.md) | A writer's landing window and stand-downs kept in time, not writes; each port's late writes kept with their times | A deferred; B proposed, an addition within `v1` |
| [0010](ADR-0010.md) | What `v1.0.0` promises (the API, not timing figures) and the list it is tagged after; the lander, remaker and echo test out of the API | Accepted |
| [0011](ADR-0011.md) | Writes sent at a time on the hub's timeline (`SendTimed`); a followed clock's pulses placed on it (`Following.Place`) | Accepted, an addition within `v1` |
| [0012](ADR-0012.md) | Standard MIDI Files read (`ReadSong`) and played (`Hub.PlaySong`), part of mydi | Accepted, an addition within `v1` |
| [0013](ADR-0013.md) | System exclusive sent and heard on Windows, through the driver's long messages | Accepted, an addition within `v1` |
