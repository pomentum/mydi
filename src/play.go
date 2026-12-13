package src

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

// songWindow is how far ahead a playing queues its song, and songRefill how often it looks: short, so Stop takes effect at once and
// nothing but a second of a song waits on the time thread.
const (
	songWindow = time.Second
	songRefill = 250 * time.Millisecond
)

// errClosedSong is a playing cut off by its hub closing.
var errClosedSong = fmt.Errorf("the hub was closed before the song ended: %w", ErrNoPort)

// Playing is a song being played on a port (ADR-0012).
type Playing struct {
	h     *Hub
	owner Owner
	id    string
	song  *Song
	start int64
	next  int
	// left is set once what the song holds down is queued to be let go at its end
	left bool
	// why is why end stopped it, set before stop is closed
	why error

	stop chan struct{}
	done chan struct{}
	once sync.Once
	mu   sync.Mutex
	err  error
}

// PlaySong plays a song on a port, its beginning at start on the hub's timeline, the time Now gives: a little ahead of now, at most a
// second behind. Each message goes at start plus its time in the song, queued a second ahead with SendTimed, which counts what is
// already past (Timing.PastDue). The playing sends as owner, which should be its own: Stop releases it. A message mydi does not send
// is left out (SongMessage.Event). When the song ends or is stopped, the sustain and sostenuto pedals it pressed are let go and the
// pitch it bent is centred. The song must not be changed while it plays.
func (h *Hub) PlaySong(owner Owner, id string, song *Song, start int64) (*Playing, error) {
	if start < Now()-int64(time.Second) {
		return nil, errors.New("a song's start is at most a second behind now")
	}
	// the port is asked for at once, so a port not allowed or gone is said here, however late the song's first message is
	if _, err := h.output(id); err != nil {
		return nil, err
	}
	p := &Playing{h: h, owner: owner, id: id, song: song, start: start, stop: make(chan struct{}), done: make(chan struct{})}
	if err := p.queue(); err != nil {
		h.Release(owner)
		return nil, err
	}
	h.mu.Lock()
	h.playings[p] = true
	h.mu.Unlock()
	go p.run()
	return p, nil
}

// queue sends the song's messages that fall within the window from now.
func (p *Playing) queue() error {
	until := Now() + int64(songWindow)
	var events []Timed
	for ; p.next < len(p.song.Messages); p.next++ {
		m := p.song.Messages[p.next]
		at := p.start + int64(m.At)
		if at >= until {
			break
		}
		if e, ok := m.Event(); ok {
			events = append(events, Timed{At: at, Event: e})
		}
	}
	// at the song's end, behind its last messages, so a song queued to follow is not undone
	if end := p.start + int64(p.song.Length); !p.left && p.next == len(p.song.Messages) && end < until {
		p.left = true
		for _, message := range p.held(math.MaxInt64) {
			if e, ok := Decode(message); ok {
				events = append(events, Timed{At: end, Event: e})
			}
		}
	}
	if len(events) == 0 {
		return nil
	}
	return p.h.SendTimed(p.owner, p.id, events)
}

// held are the messages that let go what the song's messages up to a time on the timeline, of those queued, pressed or bent: the
// sustain (64) and sostenuto (66) pedals, and the pitch bend. Letting go what is already let go does nothing.
func (p *Playing) held(until int64) [][]byte {
	var sustain, sostenuto, bent [16]bool
	for _, m := range p.song.Messages[:p.next] {
		if m.sysex != nil || p.start+int64(m.At) > until {
			continue
		}
		status, a, b, channel := m.short[0]&0xF0, m.short[1], m.short[2], m.short[0]&0x0F
		switch {
		case status == 0xB0 && a == 64 && b >= 64:
			sustain[channel] = true
		case status == 0xB0 && a == 66 && b >= 64:
			sostenuto[channel] = true
		case status == 0xE0 && (a != 0 || b != 0x40):
			bent[channel] = true
		}
	}
	var out [][]byte
	for c := byte(0); c < 16; c++ {
		if sustain[c] {
			out = append(out, []byte{0xB0 | c, 64, 0})
		}
		if sostenuto[c] {
			out = append(out, []byte{0xB0 | c, 66, 0})
		}
		if bent[c] {
			out = append(out, []byte{0xE0 | c, 0, 0x40})
		}
	}
	return out
}

// quit cancels what is queued, ends the notes held and lets go what the part of the song already played holds.
func (p *Playing) quit() {
	p.h.Release(p.owner)
	// a writer lands a write up to a millisecond early, so what is due within two is taken as played
	p.h.writeNow(p.id, p.owner, p.held(Now()+int64(2*time.Millisecond)))
}

func (p *Playing) fail(err error) {
	p.mu.Lock()
	p.err = err
	p.mu.Unlock()
}

func (p *Playing) run() {
	defer close(p.done)
	defer func() {
		p.h.mu.Lock()
		delete(p.h.playings, p)
		p.h.mu.Unlock()
	}()
	tick := time.NewTicker(songRefill)
	defer tick.Stop()
	for p.next < len(p.song.Messages) || Now() < p.start+int64(p.song.Length) {
		select {
		case <-p.stop:
			p.quit()
			if p.why != nil {
				p.fail(p.why)
			}
			return
		case <-p.h.stopped:
			p.fail(errClosedSong)
			return
		case <-tick.C:
		}
		if err := p.queue(); err != nil {
			p.fail(err)
			p.quit()
			return
		}
	}
}

// Stop ends the playing: nothing more is queued, what was queued is cancelled, the notes it holds are ended, and the pedals and the
// bend of what was played are let go. It returns once that is done; after the song has played out it does nothing.
func (p *Playing) Stop() { p.end(nil) }

// end stops the playing, for this reason when it was not asked for.
func (p *Playing) end(why error) {
	p.once.Do(func() {
		p.why = why
		close(p.stop)
	})
	<-p.done
}

// Done is closed when the song has played out, was stopped, or could not go on (Err).
func (p *Playing) Done() <-chan struct{} { return p.done }

// Err is why the playing could not go on, nil for one that plays, played out or was stopped.
func (p *Playing) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}
