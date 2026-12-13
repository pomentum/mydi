package mydi_test

import (
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/pomentum/mydi"
)

// smf is a Standard MIDI File of these tracks, each the bytes of its events, at this format and time division.
func smf(format, division int, tracks ...[]byte) []byte {
	b := []byte("MThd\x00\x00\x00\x06")
	b = binary.BigEndian.AppendUint16(b, uint16(format))
	b = binary.BigEndian.AppendUint16(b, uint16(len(tracks)))
	b = binary.BigEndian.AppendUint16(b, uint16(division))
	for _, t := range tracks {
		b = append(b, "MTrk"...)
		b = binary.BigEndian.AppendUint32(b, uint32(len(t)))
		b = append(b, t...)
	}
	return b
}

// ev is one event of a track: its delta time, then its bytes.
func ev(delta int, bytes ...byte) []byte {
	v := []byte{byte(delta & 0x7F)}
	for delta >>= 7; delta > 0; delta >>= 7 {
		v = append([]byte{byte(delta&0x7F) | 0x80}, v...)
	}
	return append(v, bytes...)
}

// track is its events and an end of track.
func track(events ...[]byte) []byte {
	var t []byte
	for _, e := range events {
		t = append(t, e...)
	}
	return append(t, 0x00, 0xFF, 0x2F, 0x00)
}

func readSound(t *testing.T, data []byte) *mydi.Song {
	t.Helper()
	song, err := mydi.ReadSong(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(song.Problems) != 0 {
		t.Fatalf("problems in a sound file: %q", song.Problems)
	}
	return song
}

// played are a song's messages as tick and bytes.
func played(song *mydi.Song) []string {
	var out []string
	for _, m := range song.Messages {
		out = append(out, fmt.Sprintf("%d:%X", m.Tick, m.Bytes()))
	}
	return out
}

func TestASongsMessagesAreReadInTimeOrderThroughItsTempos(t *testing.T) {
	// format 1: a track of tempos and meter, a track of notes; 96 ticks a quarter, 120 BPM for two quarters, then 60
	song := readSound(t, smf(1, 96,
		track(
			ev(0, 0xFF, 0x03, 4, 't', 'i', 'm', 'e'),
			ev(0, 0xFF, 0x51, 3, 0x07, 0xA1, 0x20),   // 500000 µs a quarter
			ev(0, 0xFF, 0x58, 4, 6, 3, 24, 8),        // 6/8
			ev(192, 0xFF, 0x51, 3, 0x0F, 0x42, 0x40), // 1000000 µs
		),
		track(
			ev(0, 0xFF, 0x03, 4, 'b', 'a', 's', 's'),
			ev(0, 0x90, 36, 100),
			ev(96, 36, 0), // running status, velocity 0: a note off
			ev(96, 38, 90),
			ev(96, 0x80, 38, 0),
		),
	))
	want := []string{"0:902464", "96:802400", "192:90265A", "288:802600"}
	if got := played(song); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	for i, at := range []time.Duration{0, 500 * time.Millisecond, time.Second, 2 * time.Second} {
		if m := song.Messages[i]; m.At != at || m.Track != 1 {
			t.Fatalf("message %d at %v, track %d", i, m.At, m.Track)
		}
	}
	if song.Format != 1 || song.PPQ != 96 || song.Length != 2*time.Second || !reflect.DeepEqual(song.Tracks, []string{"time", "bass"}) {
		t.Fatalf("%d %d %v %q", song.Format, song.PPQ, song.Length, song.Tracks)
	}
	if len(song.Tempos) != 2 || song.Tempos[0].BPM != 120 || song.Tempos[1].BPM != 60 || song.Tempos[1].At != time.Second {
		t.Fatalf("%+v", song.Tempos)
	}
	if len(song.Meters) != 1 || song.Meters[0].Beats != 6 || song.Meters[0].Unit != 8 {
		t.Fatalf("%+v", song.Meters)
	}
	if e, ok := song.Messages[0].Event(); !ok || e.Type != "noteOn" || e.Channel != 1 || *e.Note != 36 || *e.Velocity != 100 {
		t.Fatalf("%+v %t", e, ok)
	}
}

func TestASongsTimesDoNotDrift(t *testing.T) {
	// 100 BPM is 600000 µs a quarter: at 96 ticks a quarter a tick is 6250000 ns, and at 7 ticks a quarter no whole number of them
	var events [][]byte
	for i := 0; i < 7000; i++ {
		events = append(events, ev(1, 0xB0, 1, byte(i%128)))
	}
	song := readSound(t, smf(0, 7, track(append([][]byte{ev(0, 0xFF, 0x51, 3, 0x09, 0x27, 0xC0)}, events...)...)))
	if last := song.Messages[len(song.Messages)-1].At; last != 600*time.Second {
		t.Fatalf("%v", last)
	}
}

func TestASongInSMPTETimeKeepsItsFrames(t *testing.T) {
	// 25 frames a second, 40 ticks a frame: a millisecond a tick, whatever the tempo says
	song := readSound(t, smf(0, 0xE728, track(ev(0, 0xFF, 0x51, 3, 1, 0, 0), ev(1500, 0x90, 60, 1), ev(1, 0x80, 60, 0))))
	if song.PPQ != 0 || song.Messages[0].At != 1500*time.Millisecond {
		t.Fatalf("%d %v", song.PPQ, song.Messages[0].At)
	}
}

func TestANoteStruckAgainAtOneTickIsEndedBeforeItIsBegun(t *testing.T) {
	song := readSound(t, smf(1, 96,
		track(ev(0, 0x90, 60, 100), ev(96, 0x80, 60, 0), ev(0, 0x90, 62, 100), ev(0, 0x80, 62, 0)),
		// the second track strikes 60 again in the tick the first ends it, and comes later in the file
		track(ev(96, 0x90, 60, 90), ev(96, 0x80, 60, 0)),
	))
	// the note off first; the note of no length on then off, as it came
	want := []string{"0:903C64", "96:803C00", "96:903E64", "96:803E00", "96:903C5A", "192:803C00"}
	if got := played(song); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	// the same when the new note comes first in the file
	song = readSound(t, smf(0, 96, track(ev(0, 0x90, 60, 100), ev(96, 0x90, 60, 90), ev(0, 0x80, 60, 0), ev(96, 0x80, 60, 0))))
	want = []string{"0:903C64", "96:803C00", "96:903C5A", "192:803C00"}
	if got := played(song); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestADamagedSongGivesWhatItCanAndSaysWhatItCouldNot(t *testing.T) {
	cases := map[string]struct {
		data []byte
		want []string
	}{
		"a track cut off":            {smf(0, 96, []byte{0, 0x90, 60, 1, 96, 0x90}), []string{"0:903C01", "96:803C00"}},
		"no end of track":            {smf(0, 96, []byte{0, 0x90, 60, 1, 96, 0x80, 60, 0}), []string{"0:903C01", "96:803C00"}},
		"a data byte with no status": {smf(0, 96, []byte{0, 60, 1}), nil},
		"a status with no place":     {smf(0, 96, []byte{0, 0xF8, 0, 0xFF, 0x2F, 0}), nil},
		"running status after meta": {smf(0, 96, track(ev(0, 0x90, 60, 1), ev(0, 0xFF, 0x06, 0), ev(96, 60, 0))),
			[]string{"0:903C01", "96:803C00"}},
		"a note never ended":    {smf(0, 96, track(ev(0, 0x91, 40, 1), ev(96, 0xC1, 5))), []string{"0:912801", "96:C105", "96:812800"}},
		"a track count wrong":   {append(smf(0, 96, track(ev(0, 0xC0, 1))), "MTrk\x00\x00\x00\x04\x00\xff\x2f\x00"...), []string{"0:C001"}},
		"a chunk too long":      {append(smf(0, 96), "MTrk\x00\x00\x10\x00\x00\xc0\x07"...), []string{"0:C007"}},
		"a delta of five bytes": {smf(0, 96, []byte{0x81, 0x81, 0x81, 0x81, 0x01, 0xC0, 1}), nil},
		"a split system exclusive": {smf(0, 96, track(ev(0, 0xF0, 2, 0x7E, 0x01), ev(1, 0xF7, 1, 0xF7), ev(1, 0xC0, 2))),
			[]string{"2:C002"}},
		"past a day": {smf(0, 1, track(ev(0, 0xC0, 1), ev(0x0FFFFFFF, 0xC0, 2))), []string{"0:C001"}},
	}
	for name, c := range cases {
		song, err := mydi.ReadSong(c.data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := played(song); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%s: %v, %q", name, got, song.Problems)
		}
		if len(song.Problems) == 0 {
			t.Fatalf("%s: nothing said", name)
		}
	}
}

func TestWhatIsNotASongIsRefused(t *testing.T) {
	for name, data := range map[string][]byte{
		"empty":        nil,
		"not a file":   []byte("RIFF this is something else"),
		"no track":     smf(0, 96),
		"format 2":     smf(2, 96, track(), track()),
		"format 3":     smf(3, 96, track()),
		"no division":  smf(0, 0, track()),
		"a frame rate": smf(0, 0x9001, track()),
	} {
		if _, err := mydi.ReadSong(data); !errors.Is(err, mydi.ErrNotSong) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestASongsSystemExclusiveIsAnEventUpToWhatMydiSends(t *testing.T) {
	long := append(make([]byte, 1100), 0xF7)
	song := readSound(t, smf(0, 96, track(
		ev(0, 0xF0, 3, 0x7E, 0x09, 0xF7),
		ev(1, append([]byte{0xF0, 0x88, 0x4D}, long...)...),
	)))
	if e, ok := song.Messages[0].Event(); !ok || e.Type != "sysex" || !reflect.DeepEqual(e.Data, []int{0x7E, 0x09}) {
		t.Fatalf("%+v %t", e, ok)
	}
	if _, ok := song.Messages[1].Event(); ok || len(song.Messages[1].Bytes()) != 1102 {
		t.Fatalf("%t, %d bytes", ok, len(song.Messages[1].Bytes()))
	}
}

func TestASongPlaysOnAPortAtItsTimes(t *testing.T) {
	// 120 BPM, 96 ticks a quarter: a note a quarter beat, each a sixteenth long, for longer than the window a playing queues
	var events [][]byte
	for i := 0; i < 16; i++ {
		events = append(events, ev(0, 0x90, byte(60+i), 100), ev(24, 0x80, byte(60+i), 0))
	}
	song := readSound(t, smf(0, 96, track(events...)))
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	start := mydi.Now() + int64(50*time.Millisecond)
	playing, err := h.PlaySong("song", "synth", song, start)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-playing.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("never played out")
	}
	playing.Stop() // nothing left to do
	waitFor(t, func() bool { return len(f.messages()) == 32 })
	messages, times := f.writtenAt()
	for i, m := range messages {
		want := song.Messages[i]
		if string(m) != string(want.Bytes()) {
			t.Fatalf("write %d is % X, not % X", i, m, want.Bytes())
		}
		if early := start + int64(want.At) - times[i]; early > int64(time.Millisecond) || early < -int64(200*time.Millisecond) {
			t.Fatalf("write %d at %v from its time", i, time.Duration(-early))
		}
	}
	if playing.Err() != nil || h.Timing().PastDue != 0 {
		t.Fatalf("%v, %d past due", playing.Err(), h.Timing().PastDue)
	}
}

func TestStoppingASongEndsItsNotesAndPlaysNoMore(t *testing.T) {
	// a long note begun at once, another due after ten seconds
	song := readSound(t, smf(0, 96, track(ev(0, 0x90, 60, 100), ev(1920, 0x90, 61, 100), ev(96, 0x80, 61, 0), ev(0, 0x80, 60, 0))))
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	playing, err := h.PlaySong("song", "synth", song, mydi.Now()+int64(20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.has([]byte{0x90, 60, 100}) })
	playing.Stop()
	playing.Stop()
	waitFor(t, func() bool { return f.has([]byte{0x80, 60, 0}) })
	if f.has([]byte{0x90, 61, 100}) {
		t.Fatal("played on after Stop")
	}
	if _, err := h.PlaySong("song", "synth", song, mydi.Now()-int64(2*time.Second)); err == nil {
		t.Fatal("a start long past was taken")
	}
	if _, err := h.PlaySong("song", "other", song, mydi.Now()); !errors.Is(err, mydi.ErrNotAllowed) {
		t.Fatalf("%v", err)
	}
}

func TestAnEmptySystemExclusiveIsLeftOutOfAPlaying(t *testing.T) {
	song := readSound(t, smf(0, 96, track(ev(0, 0x90, 60, 100), ev(1, 0xF0, 1, 0xF7), ev(1, 0x80, 60, 0))))
	if _, ok := song.Messages[1].Event(); ok || len(song.Messages[1].Bytes()) != 2 {
		t.Fatalf("an empty system exclusive: %t, % X", ok, song.Messages[1].Bytes())
	}
	f := &fake{}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	playing, err := h.PlaySong("song", "synth", song, mydi.Now())
	if err != nil {
		t.Fatal(err)
	}
	<-playing.Done()
	if playing.Err() != nil {
		t.Fatal(playing.Err())
	}
	waitFor(t, func() bool { return f.has([]byte{0x80, 60, 0}) })
}

func TestAMessageTheDriverCannotSendDoesNotFailThePort(t *testing.T) {
	// a song that begins with a General MIDI reset, on a port that sends no system exclusive, beside its clock
	song := readSound(t, smf(0, 96, track(ev(0, 0xF0, 5, 0x7E, 0x7F, 0x09, 0x01, 0xF7), ev(1, 0x90, 60, 100), ev(48, 0x80, 60, 0))))
	f := &fake{shortOnly: true}
	h := mydi.NewHub(f, only("synth"), nil, nil)
	defer h.Close()
	if err := h.Clock("synth", 240, true); err != nil {
		t.Fatal(err)
	}
	opened := f.opens()
	if err := h.Send("a", "synth", []mydi.Event{{Type: "sysex", Data: []int{1}}}); err == nil || errors.Is(err, mydi.ErrNoPort) {
		t.Fatalf("Send: %v", err)
	}
	playing, err := h.PlaySong("song", "synth", song, mydi.Now())
	if err != nil {
		t.Fatal(err)
	}
	<-playing.Done()
	waitFor(t, func() bool { return f.has([]byte{0x80, 60, 0}) })
	before := h.Timing().Pulses
	waitFor(t, func() bool { return h.Timing().Pulses > before+24 })
	if !f.has([]byte{0x90, 60, 100}) || playing.Err() != nil || f.opens() != opened {
		t.Fatalf("% X, %v, opened %d times more", f.messages(), playing.Err(), f.opens()-opened)
	}
}

func TestAPlayingLetsGoThePedalsAndTheBendItSet(t *testing.T) {
	// sustain on channel 1, sostenuto on 2, a bend on 3; their ends twenty seconds on, or never
	down := [][]byte{ev(0, 0xB0, 64, 127), ev(0, 0xB1, 66, 127), ev(0, 0xE2, 0, 0x60), ev(0, 0x90, 60, 100), ev(1, 0x80, 60, 0)}
	up := [][]byte{{0xB0, 64, 0}, {0xB1, 66, 0}, {0xE2, 0, 0x40}}
	stopped := readSound(t, smf(0, 96, track(append(append([][]byte(nil), down...),
		ev(3840, 0xB0, 64, 0), ev(0, 0xB1, 66, 0), ev(0, 0xE2, 0, 0x40))...)))
	neverLetGo := readSound(t, smf(0, 96, track(down...)))
	for name, song := range map[string]*mydi.Song{"stopped": stopped, "never let go": neverLetGo} {
		f := &fake{}
		h := mydi.NewHub(f, only("synth"), nil, nil)
		playing, err := h.PlaySong("song", "synth", song, mydi.Now())
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return f.has([]byte{0x80, 60, 0}) })
		if name == "stopped" {
			playing.Stop()
		}
		<-playing.Done()
		for _, m := range up {
			waitFor(t, func() bool { return f.has(m) })
		}
		h.Close()
		// each let go once, and nothing on a channel the song set nothing on
		if n := len(f.messages()); n != 8 {
			t.Fatalf("%s: %d writes: % X", name, n, f.messages())
		}
	}
}

// bigSong is a sound file of about this many messages on four tracks.
func bigSong(messages int) []byte {
	var tracks [][]byte
	for c := 0; c < 4; c++ {
		var events [][]byte
		for i := 0; i < messages/8; i++ {
			events = append(events, ev(0, 0x90|byte(c), byte(36+i%48), 100), ev(24, byte(36+i%48), 0))
		}
		tracks = append(tracks, track(events...))
	}
	return smf(1, 96, tracks...)
}

func BenchmarkReadSong(b *testing.B) {
	data := bigSong(20000)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := mydi.ReadSong(data); err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzReadSong(f *testing.F) {
	f.Add(bigSong(32))
	f.Add(smf(1, 96, track(ev(0, 0xFF, 0x51, 3, 7, 161, 32), ev(0, 0xF0, 2, 1, 0xF7)), track(ev(1, 0x90, 1, 1))))
	f.Add(smf(0, 0xE728, []byte{0, 0x90, 60}))
	f.Fuzz(func(t *testing.T, data []byte) {
		song, err := mydi.ReadSong(data)
		if err != nil {
			return
		}
		// whatever the file: times in order and in range, every message one mydi reads, every note begun ended
		var last time.Duration
		var open [16][128]int
		for _, m := range song.Messages {
			if m.At < last || m.At > song.Length || song.Length > 24*time.Hour {
				t.Fatalf("a time out of order: %v after %v, length %v", m.At, last, song.Length)
			}
			last = m.At
			b := m.Bytes()
			e, ok := m.Event()
			if !ok && len(b) != 2 && len(b) <= 1026 {
				t.Fatalf("a message that is no event: % X", b)
			}
			if _, err := mydi.Encode(e); ok && err != nil {
				t.Fatalf("an event mydi cannot send: % X: %v", b, err)
			}
			switch b[0] & 0xF0 {
			case 0x90:
				open[b[0]&0x0F][b[1]]++
			case 0x80:
				if open[b[0]&0x0F][b[1]] > 0 {
					open[b[0]&0x0F][b[1]]--
				}
			}
		}
		for channel := range open {
			for note, n := range open[channel] {
				if n != 0 {
					t.Fatalf("channel %d note %d begun and never ended", channel+1, note)
				}
			}
		}
	})
}
