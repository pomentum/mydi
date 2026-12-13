package mydi_test

import (
	"errors"
	"testing"
	"time"

	"github.com/pomentum/mydi"
)

func TestAClosedHubOpensNoPortAgain(t *testing.T) {
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	if err := h.Send("a", "synth", []mydi.Event{noteOn(1, 60)}); err != nil {
		t.Fatal(err)
	}
	h.Close()
	h.Close()
	opened := f.opens()
	if err := h.SendTimed("a", "synth", []mydi.Timed{{At: mydi.Now(), Event: noteOn(1, 61)}}); !errors.Is(err, mydi.ErrNoPort) {
		t.Fatalf("SendTimed: %v", err)
	}
	if err := h.Send("a", "synth", []mydi.Event{noteOn(1, 61)}); !errors.Is(err, mydi.ErrNoPort) {
		t.Fatalf("Send: %v", err)
	}
	if _, err := h.PlaySong("a", "synth", &mydi.Song{}, mydi.Now()); !errors.Is(err, mydi.ErrNoPort) {
		t.Fatalf("PlaySong: %v", err)
	}
	if f.opens() != opened {
		t.Fatalf("opened %d times after Close", f.opens()-opened)
	}
}

func TestClosingTheHubEndsASongAndSaysSo(t *testing.T) {
	// the pedal down and the pitch bent, a note held, and nothing lets them go for twenty seconds
	song := readSound(t, smf(0, 96, track(ev(0, 0xB1, 64, 127), ev(0, 0xE1, 0, 0x60), ev(0, 0x91, 60, 100),
		ev(3840, 0x81, 60, 0), ev(0, 0xB1, 64, 0), ev(0, 0xE1, 0, 0x40))))
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	playing, err := h.PlaySong("song", "synth", song, mydi.Now())
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.has([]byte{0x91, 60, 100}) })
	h.Close()
	select {
	case <-playing.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("never done")
	}
	if !errors.Is(playing.Err(), mydi.ErrNoPort) {
		t.Fatalf("Err: %v", playing.Err())
	}
	for _, m := range [][]byte{{0x81, 60, 0}, {0xB1, 64, 0}, {0xE1, 0, 0x40}} {
		if !f.has(m) {
			t.Fatalf("% X not written", m)
		}
	}
}

func TestAClosedHubHasNoPlaceForASource(t *testing.T) {
	f := &fake{}
	h := mydi.NewHub(f, only("synth", "daw"), nil, nil)
	following, err := h.Follow("daw", []string{"synth"}, mydi.RemakeConfig{}, mydi.DefaultFollow)
	if err != nil {
		t.Fatal(err)
	}
	f.playInto(transport(steady(240, 24*3))[:24*2], mydi.Now()+int64(50*time.Millisecond))
	if _, ok := following.Place(); !ok {
		t.Fatal("no place while the source plays")
	}
	h.Close()
	if p, ok := following.Place(); ok {
		t.Fatalf("a place after Close: %+v", p)
	}
	if _, ok := h.Following("daw"); ok {
		t.Fatal("still followed after Close")
	}
}
