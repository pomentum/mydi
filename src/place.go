package src

import (
	"math"
	"runtime"
	"sync/atomic"
)

// Place is where a followed source is (ADR-0011 part B): the song pulse Pulse (24 a quarter note, counted from the song's start, a Song
// Position's place included) falls at At on the hub's timeline, in nanoseconds, on the follower's line through the source's pulses as
// the system stamped them coming in; its pulses come every Interval nanoseconds; Moving says the source is changing its tempo faster
// than the line follows. A program adds its own offsets: how far ahead the source sounds after sending its pulse, and how long its own
// device takes to sound.
type Place struct {
	Pulse    int64
	At       int64
	Interval float64
	Moving   bool
}

// TimeOf is when the song pulse falls on the line, nanoseconds on the hub's timeline.
func (p Place) TimeOf(pulse int64) int64 {
	return p.At + int64(math.Round(float64(pulse-p.Pulse)*p.Interval))
}

// published is a following's place for a program to read without the following's lock, under a sequence count: odd while it is being
// written, and read again when it changed under the reader. Writing it allocates nothing.
type published struct {
	seq      atomic.Uint64
	ok       atomic.Bool
	moving   atomic.Bool
	pulse    atomic.Int64
	at       atomic.Int64
	interval atomic.Uint64 // math.Float64bits
}

// set publishes the place; with one writer at a time, the following's lock.
func (p *published) set(place Place, ok bool) {
	p.seq.Add(1)
	p.ok.Store(ok)
	p.moving.Store(place.Moving)
	p.pulse.Store(place.Pulse)
	p.at.Store(place.At)
	p.interval.Store(math.Float64bits(place.Interval))
	p.seq.Add(1)
}

func (p *published) get() (Place, bool) {
	for {
		seq := p.seq.Load()
		if seq&1 == 0 {
			place := Place{Pulse: p.pulse.Load(), At: p.at.Load(), Interval: math.Float64frombits(p.interval.Load()), Moving: p.moving.Load()}
			ok := p.ok.Load()
			if p.seq.Load() == seq {
				return place, ok
			}
		}
		runtime.Gosched()
	}
}

// Place is where the source is now; ok is false while its transport is not running (before Start, after Stop), before the first pulse
// after Start or Continue, and while the follower is not locked. It takes no lock the input or the time thread takes, so a program may
// ask as often as it likes; it changes with the source's pulses (ADR-0011 part B).
func (f *Following) Place() (p Place, ok bool) {
	return f.place.get()
}

// publishLocked publishes the source's place as it is now: the follower's line, mapped to the song's pulses through the re-maker's
// base and the teller's count, the same mapping the clock is sent on by. With the following's lock held.
func (f *Following) publishLocked() {
	re := f.re
	var p Place
	ok := !f.stopped && re.running && !re.waitFirst && re.f.State() == FollowLocked
	if ok {
		last := re.f.LastIndex()
		p = Place{Pulse: f.tell.song + last - re.base, At: re.f.At(last), Interval: re.f.Interval(), Moving: re.f.Moving()}
	}
	f.place.set(p, ok)
}
