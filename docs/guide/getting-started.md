# Getting started

```sh
go get github.com/pomentum/mydi@latest
```

## The hub

A `Hub` holds the ports a program may use. It opens each when first used and closes it when the hub closes.

```go
hub := mydi.NewHub(driver, allowed, listen, logf)
defer hub.Close()
```

- `driver` is where the ports come from: `mydi.System{}` for the machine's own (ALSA on Linux, WinMM on Windows), a
  `&mydi.Virtual{Dir: dir, Names: []string{"synth"}}` for ports that are files, or your own `Driver`.
- `allowed(id)` says whether the program may use a port. A port opened is often a port another program loses, so open only what you
  mean to (`func(string) bool { return true }` allows all).
- `listen(Received)` is called with what an allowed port plays in, once `hub.Listen()` has opened the inputs. Call `Listen` again every
  few seconds to pick up a device plugged in; it also reopens a followed input whose device came back (`Revive` does that alone, for a hub that does not listen).
- `logf` is a `log.Printf`-shaped function for what the hub has to say.

`hub.Ports()` lists the allowed ports with their ids, names and directions; `hub.MachinePorts()` lists them all. An id is the port's name
made safe (`mydi.IDOf`), so it stays the same across runs while the device keeps its name.

## Events

An `Event` is one MIDI 1.0 message as JSON, so a program can take them from anywhere:

```json
{"type": "noteOn", "channel": 1, "note": 60, "velocity": 100}
{"type": "noteOff", "channel": 1, "note": 60, "at": 500}
{"type": "cc", "channel": 1, "controller": 74, "value": 20}
```

Types: `noteOn`, `noteOff`, `polyPressure`, `cc`, `program`, `channelPressure`, `pitchBend`, `start`, `continue`, `stop`, `sysex`.
Channels are 1 to 16. `at` plays the event that many milliseconds after the send; without it, at once. `mydi.Encode` and
`mydi.Decode` turn an event into its bytes and back; `mydi.Parser` reads a byte stream with running status.

A `sysex` carries the 1 to 1,024 bytes between `F0` and `F7`. A device that takes none refuses it alone: `Send` answers with an error,
a timed one, or a song's, is left out and logged, and the port stays open.

## Owners and held notes

`hub.Send(owner, port, events)` sends as an owner, any string: a client, a song, a track. The hub remembers the notes each owner holds and
its pending events. `hub.Release(owner)` cancels its pending events and ends its notes (a note off for each, then All Notes Off on each
channel it used); `hub.Panic(port)` ends every note on a port; `hub.Close` ends everything. Release an owner when it goes away, and no
note is left stuck.

## Sending at a time

A program that knows each note's time, from a file or a beat, gives it on the hub's timeline: nanoseconds, as `mydi.Now()` reads it.

```go
start := mydi.Now() + int64(100*time.Millisecond)
err := hub.SendTimed("song", "synth", []mydi.Timed{
	{At: start, Event: mydi.Event{Type: "noteOn", Channel: 1, Note: &note, Velocity: &velocity}},
	{At: start + int64(500*time.Millisecond), Event: mydi.Event{Type: "noteOff", Channel: 1, Note: &note}},
})
```

Each event is played at its own time, with no rounding, and events at the same time in the order given. A time may be at most 60 s
ahead, so a longer part goes in windows, which join without drift since each time is its own. A time already past is played at once and
counted in `hub.Timing().PastDue`. `SendTimed` returns without waiting for any write; `Release` cancels what is pending, as for `Send`
([ADR-0011](../adrs/ADR-0011.md)).

## Playing a `.mid` file

```go
data, err := os.ReadFile("bass.mid")
song, err := mydi.ReadSong(data)
playing, err := hub.PlaySong("bass", "synth", song, mydi.Now()+int64(100*time.Millisecond))
// playing.Stop() ends it; <-playing.Done() waits for its end
```

`ReadSong` reads Standard MIDI Files of format 0 and 1: `song.Messages` are every track's messages in time order, each with its time
through the file's tempos, and `song.Tracks`, `Tempos`, `Meters` and `Length` say the rest. A damaged file gives what can be read and
says the rest in `song.Problems`; refuse it there if only sound files will do. Give each playing an owner of its own, since stopping it
releases that owner: its notes are ended. When a song ends or is stopped, the sustain and sostenuto pedals it pressed are also let go
and the pitch it bent is centred, so nothing is left ringing.

To play a song on a followed clock instead of its own tempo, place each message from its tick, as below, and send it with `SendTimed`:

```go
pulses := float64(m.Tick) * 24 / float64(song.PPQ) // PPQ is 0 for a file in SMPTE time, which has no beats
whole := math.Floor(pulses)
at := place.TimeOf(barStart+int64(whole)) + int64((pulses-whole)*place.Interval)
```

`barStart` is the source's song pulse the file's first beat falls on, the next bar's, say ([Playing on the source's beats](#playing-on-the-sources-beats),
[ADR-0012](../adrs/ADR-0012.md)).

## The clock

```go
hub.Clock("synth", 120, true)   // 24 pulses a quarter note at 120 BPM (20 to 300), with Start
hub.Clock("synth", 96, true)    // a new tempo, on the same grid
hub.Clock("synth", 0, false)    // Stop
```

The clock is made by the hub's time thread on a grid that does not drift ([ADR-0003](../adrs/ADR-0003.md)).
`hub.Timing()` says how well it kept time: pulses late by more than 1 and 5 ms, the longest gap, each port's writer's counts.

## Following a device's clock

```go
err := hub.FollowFrom("synth", "drum-machine", mydi.FollowOptions{Meter: "4/4", Beats: "bar"})
```

The port `synth` stops its own clock and sends on the clock that comes into `drum-machine`, every pulse counted from Start to Stop.
`listen` hears what happens as events of type `clock`: `start`, `stop`, `continue`, `position`, `tempo`, `lost`, `back`, `count`, and
`bar` or `beat` when asked. Set `LoopGuard` where the hub's own clock can come back into the source (a soft thru, a chain closed round).

### Playing on the source's beats

`hub.Follow` returns the following, whose `Place` says where the source is, so a program can place notes on beats not heard yet:

```go
following, err := hub.Follow("drum-machine", []string{"synth"}, mydi.RemakeConfig{}, mydi.DefaultFollow)
// later, once the source plays
if place, ok := following.Place(); ok {
	bar := (place.Pulse/96 + 1) * 96 // the next bar's first pulse: 24 a quarter note, four to the bar
	err = hub.SendTimed("bass", "synth", []mydi.Timed{{At: place.TimeOf(bar), Event: noteOnEvent}})
}
```

The times are of the source's pulses as the system stamped them coming in. A program adds its own offsets: how long its own device takes
to sound (about 16 ms for the synth measured in [RES-0005](../research/RES-0005.md)), and how far the source's sound is from its pulses.
`ok` is false while the source is not playing or not locked; `place.Moving` says its tempo is changing faster than the line follows.
The hub never moves a write already queued: after a change of tempo or a Stop, a program releases or keeps what it sent. After
`FollowFrom`, `hub.Following("drum-machine")` gives the source's following.

`hub.Clock(port, ...)` takes the port back to its own clock; `hub.Follows()` reports each following. The follower itself
(`mydi.Follower`) is plain code, usable on any pulse times ([ADR-0004](../adrs/ADR-0004.md)).

## Virtual ports

`mydi.Virtual` ports are files in a folder: what a port plays is appended to `<name>.out.jsonl`, and a line appended to
`<name>.in.jsonl` is played in, as an event or as the output writes it (with its bytes, so a device's clock can be played in and
followed). Use them in tests and to try a program with no device. With `Beside: mydi.System{}`, the machine's ports are listed after the
virtual ones.
