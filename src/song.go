package src

import (
	"container/heap"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"time"
)

// Song is a Standard MIDI File (.mid) as read (ADR-0012): the messages of every track in one list in time order, each with its time
// from the song's start through the file's tempos.
type Song struct {
	// Format is the file's, 0 (one track) or 1 (tracks played together).
	Format int
	// PPQ is the ticks a quarter note, 0 for a file timed in SMPTE frames.
	PPQ int
	// Tracks are the tracks' names, "" for one the file does not name; a message's Track indexes it.
	Tracks []string
	// Messages are the MIDI messages in time order. At one tick the note offs that end notes begun before it come first, so a note
	// struck again is not ended by the one before it; a note on with velocity 0 is a note off; every note begun is ended.
	Messages []SongMessage
	// Tempos and Meters are the file's tempo and time signature changes in time order; none is 120 BPM and 4/4.
	Tempos []SongTempo
	Meters []SongMeter
	// Length is from the start to the last thing in the file.
	Length time.Duration
	// Problems is what could not be read and was left out or mended, none for a sound file; the first 32.
	Problems []string
}

// SongMessage is one MIDI message of a song: a channel message or a whole system exclusive.
type SongMessage struct {
	Tick  int64
	At    time.Duration
	Track int
	short [3]byte
	size  uint8
	sysex []byte
}

// Bytes is the message as it goes on a wire, its status byte included whatever the file left to running status.
func (m SongMessage) Bytes() []byte {
	if m.sysex != nil {
		return append([]byte(nil), m.sysex...)
	}
	return append([]byte(nil), m.short[:m.size]...)
}

// Event is the message as an event; ok is false for one mydi does not send, a system exclusive with no data or with more than 1,024
// bytes of it.
func (m SongMessage) Event() (e Event, ok bool) {
	if m.sysex != nil {
		if len(m.sysex) < 3 || len(m.sysex) > maxSysex+2 {
			return Event{}, false
		}
		return Decode(m.sysex)
	}
	return Decode(m.short[:m.size])
}

// SongTempo is a change of tempo, in beats (quarter notes) a minute.
type SongTempo struct {
	Tick int64
	At   time.Duration
	BPM  float64
}

// SongMeter is a change of time signature, Beats of the note Unit a bar: 6 and 8 for 6/8.
type SongMeter struct {
	Tick        int64
	At          time.Duration
	Beats, Unit int
}

// longestSong bounds a song, so a damaged file's times stay in range; maxProblems bounds what is said of one.
const (
	longestSong = 24 * time.Hour
	maxProblems = 32
)

// ErrNotSong is data that is not a Standard MIDI File mydi reads: no header, no track, or independent sequences (format 2).
var ErrNotSong = errors.New("not a Standard MIDI File that can be read")

// ReadSong reads a Standard MIDI File, format 0 or 1. It reads what it can of a damaged file: a track that goes wrong ends there, the
// rest is kept and Problems says what happened, so a program that takes only sound files refuses one with any. The error is ErrNotSong,
// wrapped, when there is nothing to read. data is not kept.
func ReadSong(data []byte) (*Song, error) {
	if len(data) < 14 || string(data[:4]) != "MThd" {
		return nil, fmt.Errorf("%w: no MThd header", ErrNotSong)
	}
	headerLength := int(binary.BigEndian.Uint32(data[4:]))
	if headerLength < 6 || headerLength > len(data)-8 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrNotSong, headerLength)
	}
	format, declared := int(binary.BigEndian.Uint16(data[8:])), int(binary.BigEndian.Uint16(data[10:]))
	if format > 2 {
		return nil, fmt.Errorf("%w: format %d", ErrNotSong, format)
	}
	r := &songReader{song: &Song{Format: format, Messages: make([]SongMessage, 0, min(len(data)/3, 1<<16))}, tempo: 500000}
	if err := r.division(binary.BigEndian.Uint16(data[12:])); err != nil {
		return nil, err
	}
	for pos := 8 + headerLength; pos+8 <= len(data); {
		id, length := string(data[pos:pos+4]), int(binary.BigEndian.Uint32(data[pos+4:]))
		pos += 8
		if length < 0 || length > len(data)-pos {
			r.problem("a chunk says %d bytes and %d are left", length, len(data)-pos)
			length = len(data) - pos
		}
		if id == "MTrk" {
			r.cursors = append(r.cursors, &songCursor{data: data[pos : pos+length], track: len(r.song.Tracks)})
			r.song.Tracks = append(r.song.Tracks, "")
		}
		pos += length
	}
	switch n := len(r.song.Tracks); {
	case n == 0:
		return nil, fmt.Errorf("%w: no track", ErrNotSong)
	case format == 2 && n > 1:
		return nil, fmt.Errorf("%w: format 2, sequences of their own", ErrNotSong)
	case n != declared:
		r.problem("the header says %d tracks and there are %d", declared, n)
	}
	r.read()
	return r.song, nil
}

// songCursor is where one track is being read: the tick of its next event and the running status.
type songCursor struct {
	data   []byte
	pos    int
	tick   int64
	track  int
	status byte
	// cancelled: a meta event or a system exclusive came since the status, which the format says ends running status; mended: said so
	cancelled, mended bool
}

// songCursors are the tracks by their next event's tick, then their order in the file.
type songCursors []*songCursor

func (c songCursors) Len() int { return len(c) }
func (c songCursors) Less(i, j int) bool {
	if c[i].tick != c[j].tick {
		return c[i].tick < c[j].tick
	}
	return c[i].track < c[j].track
}
func (c songCursors) Swap(i, j int) { c[i], c[j] = c[j], c[i] }
func (c *songCursors) Push(x any)   { *c = append(*c, x.(*songCursor)) }
func (c *songCursors) Pop() any {
	old := *c
	last := old[len(old)-1]
	*c = old[:len(old)-1]
	return last
}

// songReader reads a song's tracks together, in one pass in time order.
type songReader struct {
	song    *Song
	cursors songCursors
	// the file's time: tempo in microseconds a quarter note, lastTick the tick elapsed stands at, elapsed in nanoseconds × PPQ (kept
	// whole, so a long song does not drift); for SMPTE, ticks a second as a fraction
	tempo     int64
	lastTick  int64
	elapsed   int64
	perSecond struct{ ticks, seconds uint64 }
	// group are the messages of the tick being read; open counts the notes begun and not ended
	group []SongMessage
	moved []bool
	open  [16][128]int32
}

func (r *songReader) problem(format string, a ...any) {
	if len(r.song.Problems) < maxProblems {
		r.song.Problems = append(r.song.Problems, fmt.Sprintf(format, a...))
	}
}

// division reads the header's time division: ticks a quarter note, or SMPTE frames a second and ticks a frame.
func (r *songReader) division(d uint16) error {
	if d&0x8000 == 0 {
		if d == 0 {
			return fmt.Errorf("%w: no ticks a quarter note", ErrNotSong)
		}
		r.song.PPQ = int(d)
		return nil
	}
	frames, ticks := -int(int8(d>>8)), uint64(d&0xFF)
	if (frames != 24 && frames != 25 && frames != 29 && frames != 30) || ticks == 0 {
		return fmt.Errorf("%w: a time division of %#04x", ErrNotSong, d)
	}
	r.perSecond.ticks, r.perSecond.seconds = uint64(frames)*ticks, 1
	if frames == 29 { // 30 drop-frame: 30000 frames every 1001 seconds
		r.perSecond.ticks, r.perSecond.seconds = 30000*ticks, 1001
	}
	return nil
}

// timeAt is when the tick falls, never before the last asked; false past the longest song.
func (r *songReader) timeAt(tick int64) (time.Duration, bool) {
	if r.song.PPQ == 0 {
		hi, lo := bits.Mul64(uint64(tick), r.perSecond.seconds*uint64(time.Second))
		if hi >= r.perSecond.ticks {
			return 0, false
		}
		at, _ := bits.Div64(hi, lo, r.perSecond.ticks)
		return time.Duration(at), at <= uint64(longestSong)
	}
	limit, per := int64(longestSong)*int64(r.song.PPQ), r.tempo*1000
	if d := tick - r.lastTick; d > (limit-r.elapsed)/per {
		return 0, false
	} else {
		r.elapsed += d * per
	}
	r.lastTick = tick
	return time.Duration(r.elapsed / int64(r.song.PPQ)), true
}

// number reads a variable-length quantity, at most four bytes.
func (c *songCursor) number() (int64, bool) {
	v := int64(0)
	for i := 0; i < 4 && c.pos < len(c.data); i++ {
		b := c.data[c.pos]
		c.pos++
		v = v<<7 | int64(b&0x7F)
		if b&0x80 == 0 {
			return v, true
		}
	}
	return 0, false
}

// bytes reads a length and that many bytes.
func (c *songCursor) bytes() ([]byte, bool) {
	n, ok := c.number()
	if !ok || n > int64(len(c.data)-c.pos) {
		return nil, false
	}
	b := c.data[c.pos : c.pos+int(n)]
	c.pos += int(n)
	return b, true
}

// advance reads the delta time before the track's next event; false when the track has no more.
func (r *songReader) advance(c *songCursor) bool {
	if c.pos >= len(c.data) {
		r.problem("track %d ends with no end of track", c.track+1)
		return false
	}
	delta, ok := c.number()
	if !ok && c.pos < len(c.data) {
		r.problem("track %d: a delta time of more than four bytes", c.track+1)
		return false
	}
	if !ok || c.pos >= len(c.data) {
		r.problem("track %d is cut off", c.track+1)
		return false
	}
	c.tick += delta
	return true
}

func (r *songReader) read() {
	all := r.cursors
	r.cursors = r.cursors[:0:0]
	for _, c := range all {
		if r.advance(c) {
			r.cursors = append(r.cursors, c)
		}
	}
	heap.Init(&r.cursors)
	tick, at := int64(0), time.Duration(0)
	for len(r.cursors) > 0 {
		c := r.cursors[0]
		if c.tick != tick {
			t, ok := r.timeAt(c.tick)
			if !ok {
				r.problem("the song runs past %v: the rest is left out", longestSong)
				break
			}
			r.flush()
			tick, at = c.tick, t
		}
		if r.event(c, at) && r.advance(c) {
			heap.Fix(&r.cursors, 0)
		} else {
			heap.Pop(&r.cursors)
		}
	}
	r.flush()
	r.song.Length = at
	unended := 0
	for channel := range r.open {
		for note, n := range r.open[channel] {
			for ; n > 0; n-- {
				unended++
				r.song.Messages = append(r.song.Messages,
					SongMessage{Tick: tick, At: at, short: [3]byte{0x80 | byte(channel), byte(note), 0}, size: 3})
			}
		}
	}
	if unended > 0 {
		r.problem("%d notes never ended, ended at the end", unended)
	}
}

// event reads the track's event at this time; false when the track ends with it.
func (r *songReader) event(c *songCursor, at time.Duration) bool {
	status := c.data[c.pos]
	switch {
	case status == 0xFF:
		c.pos++
		c.cancelled = true
		if c.pos >= len(c.data) {
			r.problem("track %d is cut off", c.track+1)
			return false
		}
		kind := c.data[c.pos]
		c.pos++
		data, ok := c.bytes()
		if !ok {
			r.problem("track %d is cut off", c.track+1)
			return false
		}
		return r.meta(c, at, kind, data)
	case status == 0xF0 || status == 0xF7:
		c.pos++
		c.cancelled = true
		data, ok := c.bytes()
		if !ok {
			r.problem("track %d is cut off", c.track+1)
			return false
		}
		if status == 0xF7 || !wholeSysex(data) {
			r.problem("track %d: a system exclusive in packets or not whole is left out", c.track+1)
			return true
		}
		r.group = append(r.group, SongMessage{Tick: c.tick, At: at, Track: c.track, sysex: append([]byte{0xF0}, data...)})
		return true
	case status >= 0xF1:
		r.problem("track %d: status %#02x has no place in a file", c.track+1, status)
		return false
	case status >= 0x80:
		c.status, c.cancelled = status, false
		c.pos++
	case c.status == 0:
		r.problem("track %d: a data byte with no status", c.track+1)
		return false
	case c.cancelled && !c.mended:
		// many files go on in running status past one; nothing else can be meant, so the status before it is kept
		c.mended = true
		r.problem("track %d: running status past a meta event or a system exclusive, kept", c.track+1)
	}
	m := SongMessage{Tick: c.tick, At: at, Track: c.track, short: [3]byte{c.status}, size: uint8(1 + dataLength(c.status))}
	for i := 1; i < int(m.size); i++ {
		if c.pos >= len(c.data) || c.data[c.pos] >= 0x80 {
			r.problem("track %d: a message of status %#02x is not whole", c.track+1, c.status)
			return false
		}
		m.short[i] = c.data[c.pos]
		c.pos++
	}
	if m.short[0]&0xF0 == 0x90 && m.short[2] == 0 {
		m.short[0] = 0x80 | m.short[0]&0x0F
	}
	r.group = append(r.group, m)
	return true
}

// wholeSysex says whether a file's F0 event is a whole system exclusive: data bytes, then F7.
func wholeSysex(data []byte) bool {
	if len(data) == 0 || data[len(data)-1] != 0xF7 {
		return false
	}
	for _, b := range data[:len(data)-1] {
		if b >= 0x80 {
			return false
		}
	}
	return true
}

// meta takes a meta event the song keeps; false for the end of the track.
func (r *songReader) meta(c *songCursor, at time.Duration, kind byte, data []byte) bool {
	switch {
	case kind == 0x2F:
		return false
	case kind == 0x03 && r.song.Tracks[c.track] == "":
		r.song.Tracks[c.track] = string(data)
	case kind == 0x51:
		if len(data) != 3 || r.song.PPQ == 0 {
			// a file in SMPTE time keeps its time whatever its tempo says
			if len(data) != 3 {
				r.problem("track %d: a tempo of %d bytes", c.track+1, len(data))
			}
			return true
		}
		us := int64(data[0])<<16 | int64(data[1])<<8 | int64(data[2])
		if us == 0 {
			r.problem("track %d: a tempo of 0", c.track+1)
			return true
		}
		// the time up to this tick is already counted at the tempo before it (read)
		r.tempo = us
		r.song.Tempos = append(r.song.Tempos, SongTempo{Tick: c.tick, At: at, BPM: 60e6 / float64(us)})
	case kind == 0x58:
		if len(data) < 2 || data[0] == 0 || data[1] > 7 {
			r.problem("track %d: a time signature that does not read", c.track+1)
			return true
		}
		r.song.Meters = append(r.song.Meters, SongMeter{Tick: c.tick, At: at, Beats: int(data[0]), Unit: 1 << data[1]})
	}
	return true
}

// flush puts the tick's messages in the song: first the note offs that end notes begun before it, then the rest as they came.
func (r *songReader) flush() {
	if len(r.group) == 0 {
		return
	}
	r.moved = append(r.moved[:0], make([]bool, len(r.group))...)
	for i, m := range r.group {
		if m.sysex == nil && m.short[0]&0xF0 == 0x80 {
			if open := &r.open[m.short[0]&0x0F][m.short[1]]; *open > 0 {
				*open--
				r.moved[i] = true
				r.song.Messages = append(r.song.Messages, m)
			}
		}
	}
	for i, m := range r.group {
		if r.moved[i] {
			continue
		}
		if m.sysex == nil {
			open := &r.open[m.short[0]&0x0F][m.short[1]]
			switch {
			case m.short[0]&0xF0 == 0x90:
				*open++
			case m.short[0]&0xF0 == 0x80 && *open > 0:
				*open--
			}
		}
		r.song.Messages = append(r.song.Messages, m)
	}
	r.group = r.group[:0]
}
