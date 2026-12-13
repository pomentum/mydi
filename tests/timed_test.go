package mydi_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/pomentum/mydi"
)

func noteOn(channel, note int) mydi.Event {
	return mydi.Event{Type: "noteOn", Channel: channel, Note: intp(note), Velocity: intp(100)}
}

func noteOff(channel, note int) mydi.Event {
	return mydi.Event{Type: "noteOff", Channel: channel, Note: intp(note)}
}

// writtenAt is what was written and when.
func (f *fake) writtenAt() ([][]byte, []int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.written...), append([]int64(nil), f.times...)
}

func TestTimedEventsArePlayedAtTheirTimesOnTheHubsTimeline(t *testing.T) {
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	now := mydi.Now()
	// given out of time order: each goes at its own time, however they are listed
	at := []int64{now + int64(150*time.Millisecond), now + int64(50*time.Millisecond), now + int64(100*time.Millisecond)}
	events := []mydi.Timed{{At: at[0], Event: noteOn(1, 3)}, {At: at[1], Event: noteOn(1, 1)}, {At: at[2], Event: noteOn(1, 2)}}
	if err := h.SendTimed("song", "synth", events); err != nil {
		t.Fatal(err)
	}
	if n := len(f.messages()); n != 0 {
		t.Fatalf("SendTimed waited for a write: %d written", n)
	}
	waitFor(t, func() bool { return len(f.messages()) == 3 })
	messages, times := f.writtenAt()
	for i, want := range []int64{at[1], at[2], at[0]} {
		if note := int(messages[i][1]); note != i+1 {
			t.Fatalf("write %d is note %d", i, note)
		}
		// never early, but for the clock's own grain; how late is the measure's to say, not a test's
		if times[i] < want-int64(time.Millisecond) || times[i] > want+int64(200*time.Millisecond) {
			t.Fatalf("write %d at %+d ns from its time", i, times[i]-want)
		}
	}
	if past := h.Timing().PastDue; past != 0 {
		t.Fatalf("%d counted past due", past)
	}
}

func TestTimedEventsAtTheSameTimeArePlayedInTheOrderGiven(t *testing.T) {
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	at := mydi.Now() + int64(60*time.Millisecond)
	var events []mydi.Timed
	for note := 10; note < 30; note++ {
		events = append(events, mydi.Timed{At: at, Event: noteOff(1, note)}, mydi.Timed{At: at, Event: noteOn(1, note)})
	}
	if err := h.SendTimed("song", "synth", events); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(f.messages()) == len(events) })
	for i, m := range f.messages() {
		want, _ := mydi.Encode(events[i].Event)
		if !bytes.Equal(m, want) {
			t.Fatalf("write %d is % X, not % X", i, m, want)
		}
	}
}

func TestATimePastIsPlayedAtOnceInTimeOrderAndCounted(t *testing.T) {
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	now := mydi.Now()
	events := []mydi.Timed{
		{At: now - int64(time.Second), Event: noteOn(1, 2)},
		{At: now - int64(2*time.Second), Event: noteOn(1, 1)},
	}
	if err := h.SendTimed("song", "synth", events); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(f.messages()) == 2 })
	if m := f.messages(); m[0][1] != 1 || m[1][1] != 2 {
		t.Fatalf("% X", m)
	}
	if past := h.Timing().PastDue; past != 2 {
		t.Fatalf("%d counted past due, not 2", past)
	}
}

func TestATimedCallThatIsRefusedPlaysNothing(t *testing.T) {
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	soon := mydi.Now() + int64(10*time.Millisecond)
	good := mydi.Timed{At: soon, Event: noteOn(1, 60)}
	ownAt := noteOn(1, 61)
	ownAt.At = 5
	for name, bad := range map[string]mydi.Timed{
		"past 60 s":        {At: mydi.Now() + int64(61*time.Second), Event: noteOn(1, 61)},
		"its own at":       {At: soon, Event: ownAt},
		"does not encode":  {At: soon, Event: mydi.Event{Type: "reboot"}},
		"a note not given": {At: soon, Event: mydi.Event{Type: "noteOn", Channel: 1}},
	} {
		if err := h.SendTimed("song", "synth", []mydi.Timed{good, bad}); err == nil {
			t.Fatalf("%s: taken", name)
		}
	}
	time.Sleep(60 * time.Millisecond)
	if m := f.messages(); len(m) != 0 {
		t.Fatalf("a refused call played % X", m)
	}
	// 60 s ahead, to the call, is taken
	if err := h.SendTimed("song", "synth", []mydi.Timed{{At: mydi.Now() + int64(59*time.Second), Event: noteOn(1, 62)}}); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseCancelsTimedEventsAndEndsTheNotesHeld(t *testing.T) {
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	now := mydi.Now()
	if err := h.SendTimed("song", "synth", []mydi.Timed{
		{At: now + int64(10*time.Millisecond), Event: noteOn(1, 60)},
		{At: now + int64(20*time.Second), Event: noteOn(1, 61)},
		{At: now + int64(20*time.Second), Event: noteOff(1, 60)},
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.has([]byte{0x90, 60, 100}) })
	h.Release("song")
	waitFor(t, func() bool { return f.has([]byte{0x80, 60, 0}) && f.has([]byte{0xB0, 123, 0}) })
	if f.has([]byte{0x90, 61, 100}) {
		t.Fatal("a cancelled event was played")
	}
}
