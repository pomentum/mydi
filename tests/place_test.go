package mydi_test

import (
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pomentum/mydi"
)

// followed is a hub following the stand-in's "daw", and a player of its song one message at a time, so a test looks at the place right
// after a message is taken.
func followed(t *testing.T) (*fake, *mydi.Following, func(song []heard, start int64, after func(i int))) {
	t.Helper()
	f := &fake{}
	h := mydi.NewHub(f, only("synth", "daw"), nil, nil)
	t.Cleanup(h.Close)
	following, err := h.Follow("daw", []string{"synth"}, mydi.RemakeConfig{}, mydi.DefaultFollow)
	if err != nil {
		t.Fatal(err)
	}
	return f, following, func(song []heard, start int64, after func(i int)) {
		for i := range song {
			f.playInto(song[i:i+1], start)
			after(i)
		}
	}
}

// near fails when two times on the timeline are further apart than this.
func near(t *testing.T, what string, got, want int64, by time.Duration) {
	t.Helper()
	if d := time.Duration(got - want); d < -by || d > by {
		t.Fatalf("%s: %v from %v", what, d, want)
	}
}

// steady is a source's pulses at the tempo, n of them, from its first.
func steady(bpm float64, n int) []int64 {
	times := newSource().play(n, bpm, nil).times
	first := times[0]
	for i := range times {
		times[i] -= first
	}
	return times
}

func TestAFollowedSourcesPlaceIsItsSongPulseOnTheLine(t *testing.T) {
	const bpm = 240
	times := steady(bpm, 24*6)
	_, following, play := followed(t)
	if _, ok := following.Place(); ok {
		t.Fatal("a place before anything was heard")
	}
	start := mydi.Now() + int64(50*time.Millisecond)
	// Start, the pulses, Stop
	song := transport(times)
	heardPulses := 0
	looked := 0
	play(song, start, func(i int) {
		m := song[i].m[0]
		if m == 0xF8 {
			heardPulses++
		}
		p, ok := following.Place()
		switch {
		case m == 0xFC:
			if ok {
				t.Fatalf("a place after Stop: %+v", p)
			}
		case m == 0xF8 && heardPulses > 40:
			k := int64(heardPulses - 1)
			if !ok || p.Pulse != k || p.Moving {
				t.Fatalf("pulse %d: %+v, %t", k, p, ok)
			}
			if want := interval(bpm); math.Abs(p.Interval-want) > want*0.02 {
				t.Fatalf("interval %.0f ns, not %.0f", p.Interval, want)
			}
			near(t, "the pulse heard", p.At, start+times[k], 3*time.Millisecond)
			if k+48 < int64(len(times)) {
				near(t, "a beat ahead", p.TimeOf(k+24), start+times[k+24], 3*time.Millisecond)
				near(t, "two beats ahead", p.TimeOf(k+48), start+times[k+48], 4*time.Millisecond)
			}
			looked++
		}
	})
	if looked < 80 {
		t.Fatalf("looked at %d places", looked)
	}
}

func TestAFollowedSourcesPlaceCountsFromItsSongPosition(t *testing.T) {
	const bpm = 240
	times := steady(bpm, 24*6)
	_, following, play := followed(t)
	first, second := 24*4, 24*2
	// four beats, Stop, a Song Position of 8 sixteenths (pulse 48), Continue, two beats more on the same grid
	song := transport(times[:first])
	stop := song[len(song)-1].at
	song = append(song, heard{stop + ms, []byte{0xF2, 8, 0}}, heard{stop + 2*ms, []byte{0xFB}})
	for _, at := range times[first : first+second] {
		song = append(song, heard{at, []byte{0xF8}})
	}
	start := mydi.Now() + int64(50*time.Millisecond)
	after := -1 // pulses heard since Continue, less one
	looked := 0
	play(song, start, func(i int) {
		switch song[i].m[0] {
		case 0xFB:
			after = 0
		case 0xF8:
			if after < 0 {
				return
			}
			p, ok := following.Place()
			if !ok || p.Pulse != int64(48+after) {
				t.Fatalf("pulse %d after Continue: %+v, %t", after, p, ok)
			}
			near(t, "the pulse heard", p.At, start+song[i].at, 3*time.Millisecond)
			after++
			looked++
		}
	})
	if looked != second {
		t.Fatalf("looked at %d places", looked)
	}
}

func TestALateStopDoesNotMoveASourcesPlace(t *testing.T) {
	const bpm = 120
	times := steady(bpm, 24*6)
	_, following, play := followed(t)
	first, second := 24*4, 24*2
	step := times[1] - times[0]
	// four beats; Stop half a pulse after the next pulse's place, so one goes out past it; Continue, two beats more
	stop := times[first] + step/2
	song := transportTo(times[:first], stop)
	song = append(song, heard{stop + 2*ms, []byte{0xFB}})
	restart := times[first+10]
	for i := range second {
		song = append(song, heard{restart + times[i], []byte{0xF8}})
	}
	after, looked := -1, 0
	play(song, mydi.Now()+int64(50*time.Millisecond), func(i int) {
		switch song[i].m[0] {
		case 0xFB:
			after = 0
		case 0xF8:
			if after < 0 {
				return
			}
			if p, ok := following.Place(); ok {
				if p.Pulse != int64(first+after) {
					t.Fatalf("pulse %d after Continue: song pulse %d, not %d", after, p.Pulse, first+after)
				}
				looked++
			}
			after++
		}
	})
	if added := following.Report().Remaker.Added; added == 0 {
		t.Fatal("no pulse went out past the Stop: nothing was tried")
	}
	if looked < second/2 {
		t.Fatalf("looked at %d places", looked)
	}
}

func TestAFollowedSourcesPlaceSaysItIsMovingAndIsGoneWhenTheSourceIs(t *testing.T) {
	const fast, slow = 240, 200
	src := newSource().play(24*3, fast, nil).play(24*3, slow, nil)
	times := src.times
	first := times[0]
	for i := range times {
		times[i] -= first
	}
	_, following, play := followed(t)
	song := transport(times)
	song = song[:len(song)-1] // the source goes quiet with no Stop
	start := mydi.Now() + int64(50*time.Millisecond)
	moving := 0
	play(song, start, func(int) {
		if p, ok := following.Place(); ok && p.Moving {
			moving++
		}
	})
	if moving == 0 {
		t.Fatal("the change of tempo was never said to move")
	}
	waitFor(t, func() bool {
		_, ok := following.Place()
		return !ok
	})
}

func TestADrumMachinesRecordedPlaceFollowsItsStartAndStop(t *testing.T) {
	// the recorded drum machine from a second before its first Start to just after its Stop, about seven seconds, in real time
	var song []heard
	for _, m := range recorded(t, "drum-machine-start-stop.txt") {
		if at := time.Duration(m.at); at >= 10900*time.Millisecond && at <= 17700*time.Millisecond {
			song = append(song, m)
		}
	}
	_, following, play := followed(t)
	start := mydi.Now() + int64(50*time.Millisecond) - song[0].at
	since, looked, stopped := -1, 0, false
	play(song, start, func(i int) {
		p, ok := following.Place()
		switch song[i].m[0] {
		case 0xFA:
			since = 0
		case 0xFC:
			since, stopped = -1, true
			if ok {
				t.Fatalf("a place after Stop: %+v", p)
			}
		case 0xF8:
			if since < 0 {
				return
			}
			if since >= 24 {
				if !ok || p.Pulse != int64(since) {
					t.Fatalf("pulse %d after Start: %+v, %t", since, p, ok)
				}
				near(t, "the drum machine's pulse", p.At, start+song[i].at, 4*time.Millisecond)
				looked++
			}
			since++
		}
	})
	if !stopped || looked < 100 {
		t.Fatalf("stopped %t, looked at %d places", stopped, looked)
	}
}

func TestAskingForThePlaceWhileTheSourcePlaysAllocatesNothingAndIsWhole(t *testing.T) {
	const bpm = 300
	times := steady(bpm, 24*4)
	_, following, play := followed(t)
	song := transport(times)
	var done atomic.Bool
	bad := make(chan mydi.Place, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for !done.Load() {
			p, ok := following.Place()
			// a torn read would pair one publication's pulse or time with another's interval
			if ok && (p.Interval < interval(bpm)*0.9 || p.Interval > interval(bpm)*1.1 || p.At == 0) {
				select {
				case bad <- p:
				default:
				}
			}
		}
	}()
	play(song, mydi.Now()+int64(50*time.Millisecond), func(int) {})
	done.Store(true)
	<-finished
	select {
	case p := <-bad:
		t.Fatalf("a torn or impossible place: %+v", p)
	default:
	}
	if n := testing.AllocsPerRun(100, func() { _, _ = following.Place() }); n != 0 {
		t.Fatalf("%v allocations a call", n)
	}
}

func TestTheFollowingFollowFromMadeGivesItsPlaceUntilItEnds(t *testing.T) {
	const bpm = 240
	times := steady(bpm, 24*4)
	f := &fake{}
	h := mydi.NewHub(f, only("synth", "daw"), nil, nil)
	defer h.Close()
	if _, ok := h.Following("daw"); ok {
		t.Fatal("a following before any port follows")
	}
	if err := h.FollowFrom("synth", "daw", mydi.FollowOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.Following("synth"); ok {
		t.Fatal("a following for the port that follows, not the source")
	}
	following, ok := h.Following("daw")
	if !ok {
		t.Fatal("no following for the source")
	}
	// the source plays on, with no Stop, so the place is there when the port is taken off
	song := transport(times)
	f.playInto(song[:len(song)-1], mydi.Now()+int64(50*time.Millisecond))
	if p, ok := following.Place(); !ok || p.Pulse != int64(len(times)-1) {
		t.Fatalf("%+v, %t", p, ok)
	}
	if !h.Unfollow("synth") {
		t.Fatal("not unfollowed")
	}
	if _, ok := h.Following("daw"); ok {
		t.Fatal("a following after its last port left")
	}
	if p, ok := following.Place(); ok {
		t.Fatalf("a place from a following that ended: %+v", p)
	}
}
