package src

import (
	"errors"
	"sync"
	"time"
)

// songWindow is how far ahead a playing queues its song, and songRefill how often it looks: short, so Stop takes effect at once and
// nothing but a second of a song waits on the time thread.
const (
	songWindow = time.Second
	songRefill = 250 * time.Millisecond
)

// Playing is a song being played on a port (ADR-0012).
type Playing struct {
	h     *Hub
	owner Owner
	id    string
	song  *Song
	start int64
	next  int

	stop chan struct{}
	done chan struct{}
	once sync.Once
	mu   sync.Mutex
	err  error
}

// PlaySong plays a song on a port, its beginning at start on the hub's timeline, the time Now gives: a little ahead of now, at most a
// second behind. Each message goes at start plus its time in the song, queued a second ahead with SendTimed, which counts what is
// already past (Timing.PastDue). The playing sends as owner, which should be its own: Stop releases it. A message mydi does not send
// is left out (SongMessage.Event).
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
	if len(events) == 0 {
		return nil
	}
	return p.h.SendTimed(p.owner, p.id, events)
}

func (p *Playing) run() {
	defer close(p.done)
	tick := time.NewTicker(songRefill)
	defer tick.Stop()
	for p.next < len(p.song.Messages) || Now() < p.start+int64(p.song.Length) {
		select {
		case <-p.stop:
			p.h.Release(p.owner)
			return
		case <-p.h.stopped:
			return
		case <-tick.C:
		}
		if err := p.queue(); err != nil {
			p.mu.Lock()
			p.err = err
			p.mu.Unlock()
			p.h.Release(p.owner)
			return
		}
	}
}

// Stop ends the playing: nothing more is queued, what was queued is cancelled and the notes it holds are ended. It returns once that
// is done; after the song has played out it does nothing.
func (p *Playing) Stop() {
	p.once.Do(func() { close(p.stop) })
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
