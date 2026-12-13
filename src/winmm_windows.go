package src

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// System is the machine's MIDI on Windows: Winmm.dll's multimedia MIDI through Go's system calls, no CGo (ADR-0002 part E). A port is a
// device by its name; a system exclusive goes and comes as WinMM's long message, in a buffer the driver holds (ADR-0013).
type System struct{}

var (
	winmm                 = windows.NewLazySystemDLL("winmm.dll")
	procMidiOutGetNumDevs = winmm.NewProc("midiOutGetNumDevs")
	procMidiOutGetDevCaps = winmm.NewProc("midiOutGetDevCapsW")
	procMidiOutOpen       = winmm.NewProc("midiOutOpen")
	procMidiOutShortMsg   = winmm.NewProc("midiOutShortMsg")
	procMidiOutReset      = winmm.NewProc("midiOutReset")
	procMidiOutClose      = winmm.NewProc("midiOutClose")
	procMidiOutPrepare    = winmm.NewProc("midiOutPrepareHeader")
	procMidiOutLongMsg    = winmm.NewProc("midiOutLongMsg")
	procMidiOutUnprepare  = winmm.NewProc("midiOutUnprepareHeader")
	procMidiInGetNumDevs  = winmm.NewProc("midiInGetNumDevs")
	procMidiInGetDevCaps  = winmm.NewProc("midiInGetDevCapsW")
	procMidiInOpen        = winmm.NewProc("midiInOpen")
	procMidiInStart       = winmm.NewProc("midiInStart")
	procMidiInStop        = winmm.NewProc("midiInStop")
	procMidiInClose       = winmm.NewProc("midiInClose")
	procMidiInPrepare     = winmm.NewProc("midiInPrepareHeader")
	procMidiInAddBuffer   = winmm.NewProc("midiInAddBuffer")
	procMidiInReset       = winmm.NewProc("midiInReset")
	procMidiInUnprepare   = winmm.NewProc("midiInUnprepareHeader")
)

const (
	callbackFunction = 0x00030000
	mimData          = 0x3C3
	mimLongData      = 0x3C4
	mimLongError     = 0x3C6
	mhdrDone         = 1
	notSupported     = 8 // MMSYSERR_NOTSUPPORTED
	// inBuffers is how many buffers an input has for system exclusive, each the longest message mydi carries
	inBuffers = 4
)

// MIDIHDR, as far as mydi reads it: the fields up to the flags lie the same whether Windows packs what follows them or not, and the
// size given is at least Windows's own.
type midiHeader struct {
	Data          uintptr
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	_             uint32
	Next, Extra   uintptr
	Offset        uint32
	_             uint32
	Reserved      [8]uintptr
}

// A long message's header and buffer, which the driver holds between the calls: pinned, so they stay where it was told.
type winLong struct {
	pin    runtime.Pinner
	header *midiHeader
	data   []byte
}

func newLong() *winLong {
	l := &winLong{header: &midiHeader{}, data: make([]byte, maxSysex+2)}
	l.pin.Pin(l.header)
	l.pin.Pin(&l.data[0])
	return l
}

// reset readies the header for the driver to be told of n bytes of the buffer.
func (l *winLong) reset(n int, user uintptr) {
	*l.header = midiHeader{Data: uintptr(unsafe.Pointer(&l.data[0])), BufferLength: uint32(n), User: user}
}

// call makes a long message's driver call, which all take a handle, the header and its size.
func (l *winLong) call(proc *windows.LazyProc, handle uintptr) uintptr {
	r, _, _ := syscall.SyscallN(proc.Addr(), handle, uintptr(unsafe.Pointer(l.header)), unsafe.Sizeof(*l.header))
	return r
}

// kept holds the buffers a driver would not give back: never freed, so it may still write to them.
var (
	keptMu sync.Mutex
	kept   []*winLong
)

// MIDIOUTCAPSW and MIDIINCAPSW: the name sits after the manufacturer, product and driver version.
type outCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Name          [32]uint16
	Technology    uint16
	Voices        uint16
	Notes         uint16
	ChannelMask   uint16
	Support       uint32
}

type inCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Name          [32]uint16
	Support       uint32
}

type winPort struct {
	PortInfo
	in, out int // device numbers, -1 when the port has no such direction
}

func (System) ports() []winPort {
	byName := map[string]*winPort{}
	var order []string
	add := func(name string) *winPort {
		if p, ok := byName[name]; ok {
			return p
		}
		p := &winPort{PortInfo: PortInfo{ID: IDOf(name), Name: name}, in: -1, out: -1}
		byName[name] = p
		order = append(order, name)
		return p
	}
	n, _, _ := procMidiOutGetNumDevs.Call()
	for i := 0; i < int(n); i++ {
		var caps outCaps
		if r, _, _ := procMidiOutGetDevCaps.Call(uintptr(i), uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r == 0 {
			p := add(windows.UTF16ToString(caps.Name[:]))
			p.out, p.Out = i, true
		}
	}
	n, _, _ = procMidiInGetNumDevs.Call()
	for i := 0; i < int(n); i++ {
		var caps inCaps
		if r, _, _ := procMidiInGetDevCaps.Call(uintptr(i), uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r == 0 {
			p := add(windows.UTF16ToString(caps.Name[:]))
			p.in, p.In = i, true
		}
	}
	ports := make([]winPort, 0, len(order))
	for _, name := range order {
		ports = append(ports, *byName[name])
	}
	return ports
}

// Ports lists the devices, a name with an input and an output being one port.
func (s System) Ports() ([]PortInfo, error) {
	ports := s.ports()
	out := make([]PortInfo, 0, len(ports))
	for _, p := range ports {
		out = append(out, p.PortInfo)
	}
	return out, nil
}

func (s System) find(id string) (winPort, error) {
	for _, p := range s.ports() {
		if p.ID == id {
			return p, nil
		}
	}
	return winPort{}, ErrNoPort
}

type winOut struct {
	mu     sync.Mutex
	handle uintptr
	long   *winLong // made at the port's first system exclusive
}

func (o *winOut) Write(message []byte) error {
	if len(message) > 0 && message[0] == 0xF0 {
		return o.writeLong(message)
	}
	if len(message) == 0 || len(message) > 3 {
		return fmt.Errorf("%w: %d bytes are not one message", ErrCannotSend, len(message))
	}
	var packed uint32
	for i, b := range message {
		packed |= uint32(b) << (8 * i)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	// by its address, so the time thread's write allocates nothing (ADR-0003; `LazyProc.Call` boxes its arguments)
	if r, _, _ := syscall.SyscallN(procMidiOutShortMsg.Addr(), o.handle, uintptr(packed)); r != 0 {
		return fmt.Errorf("midiOutShortMsg failed (%d)", r)
	}
	return nil
}

// writeLong sends a system exclusive and waits for the driver to give the buffer back, so nothing is written into the middle of it:
// the port's writer waits, and no other port or the time thread does (ADR-0013 part A). A driver that never gives it back is a stuck
// port (ADR-0006 part D).
func (o *winOut) writeLong(message []byte) error {
	if len(message) > maxSysex+2 {
		return fmt.Errorf("%w: a system exclusive is at most %d bytes", ErrCannotSend, maxSysex+2)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.long == nil {
		o.long = newLong()
	}
	l := o.long
	copy(l.data, message)
	l.reset(len(message), 0)
	if r := l.call(procMidiOutPrepare, o.handle); r != 0 {
		return refused("midiOutPrepareHeader", r)
	}
	if r := l.call(procMidiOutLongMsg, o.handle); r != 0 {
		l.call(procMidiOutUnprepare, o.handle)
		return refused("midiOutLongMsg", r)
	}
	for atomic.LoadUint32(&l.header.Flags)&mhdrDone == 0 {
		time.Sleep(time.Millisecond)
	}
	if r := l.call(procMidiOutUnprepare, o.handle); r != 0 {
		return fmt.Errorf("midiOutUnprepareHeader failed (%d)", r)
	}
	return nil
}

// refused is a long message's failed call: a device that does not take them refuses the message and is otherwise sound.
func refused(call string, r uintptr) error {
	if r == notSupported {
		return fmt.Errorf("%w: %s", ErrCannotSend, call)
	}
	return fmt.Errorf("%s failed (%d)", call, r)
}

func (o *winOut) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	procMidiOutReset.Call(o.handle)
	if o.long != nil {
		o.long.pin.Unpin()
		o.long = nil
	}
	if r, _, _ := procMidiOutClose.Call(o.handle); r != 0 {
		return fmt.Errorf("midiOutClose failed (%d)", r)
	}
	return nil
}

// OpenOut opens a device's output.
func (s System) OpenOut(id string) (Output, error) {
	p, err := s.find(id)
	if err != nil || p.out < 0 {
		return nil, ErrNoPort
	}
	var handle uintptr
	if r, _, _ := procMidiOutOpen.Call(uintptr(unsafe.Pointer(&handle)), uintptr(p.out), 0, 0, 0); r != 0 {
		return nil, fmt.Errorf("midiOutOpen failed (%d)", r)
	}
	return &winOut{handle: handle}, nil
}

// An input as its callback finds it: where its messages go, and the timeline's time when WinMM started counting its stamps from zero.
type winInput struct {
	deliver func(Stamped)
	start   atomic.Int64
	// the system exclusive buffers, gathered by sysex into whole messages; back takes a buffer the driver has filled, to be given
	// to it again outside the callback; closing, set before the buffers are taken back, ends the delivering
	long    []*winLong
	sysex   Parser
	back    chan int
	closing atomic.Bool
}

// received takes a filled buffer in the callback: its bytes gathered, whole messages handed on with the stamp of the buffer that
// ended them, and the buffer sent back to be given to the driver again. One returned empty, as a reset returns them, is not.
func (in *winInput) received(header uintptr, sound bool, param2 uintptr, received int64) {
	for i, l := range in.long {
		if uintptr(unsafe.Pointer(l.header)) != header {
			continue
		}
		n := min(int(l.header.BytesRecorded), len(l.data))
		if n == 0 || in.closing.Load() {
			return
		}
		if sound {
			in.sysex.Feed(l.data[:n], func(message []byte) {
				in.deliver(Stamped{Message: message, Driver: in.start.Load() + int64(param2)*1e6, Received: received})
			})
		} else {
			in.sysex = Parser{}
		}
		select {
		case in.back <- i:
		default:
		}
		return
	}
}

// The inputs' callbacks: one function for every input, which finds its port by the instance number it was opened with. Windows calls
// it on a thread of its own, so it only hands the bytes on, with WinMM's stamp (param2, milliseconds since midiInStart) mapped onto the
// timeline and the time the callback was entered (ADR-0004 part B).
var (
	inputsMu sync.Mutex
	inputs   = map[uintptr]*winInput{}
	nextIn   uintptr
	inProc   = syscall.NewCallback(func(handle, msg, instance, param1, param2 uintptr) uintptr {
		if msg == mimLongData || msg == mimLongError {
			received := Now()
			inputsMu.Lock()
			in := inputs[instance]
			inputsMu.Unlock()
			if in != nil {
				in.received(param1, msg == mimLongData, param2, received)
			}
		}
		if msg == mimData {
			received := Now()
			inputsMu.Lock()
			in := inputs[instance]
			inputsMu.Unlock()
			if in != nil {
				status := byte(param1)
				message := []byte{status, byte(param1 >> 8), byte(param1 >> 16)}
				switch {
				case status >= 0xF8:
					message = message[:1]
				case status&0xF0 == 0xC0, status&0xF0 == 0xD0:
					message = message[:2]
				}
				in.deliver(Stamped{Message: message, Driver: in.start.Load() + int64(param2)*1e6, Received: received})
			}
		}
		return 0
	})
)

type winIn struct {
	handle   uintptr
	instance uintptr
	in       *winInput
	stop     chan struct{}
	stopped  chan struct{}
}

// listen gives the input its buffers for system exclusive; a device that takes none still hears short messages (ADR-0013 part C).
func (i *winIn) listen() {
	for n := 0; n < inBuffers; n++ {
		l := newLong()
		l.reset(len(l.data), uintptr(n))
		if l.call(procMidiInPrepare, i.handle) != 0 {
			l.pin.Unpin()
			break
		}
		i.in.long = append(i.in.long, l)
	}
	for _, l := range i.in.long {
		l.call(procMidiInAddBuffer, i.handle)
	}
}

// refill gives each filled buffer back to the driver, which the callback may not do itself (part B).
func (i *winIn) refill() {
	defer close(i.stopped)
	for {
		select {
		case <-i.stop:
			return
		case n := <-i.in.back:
			i.in.long[n].call(procMidiInAddBuffer, i.handle)
		}
	}
}

func (i *winIn) Close() error {
	if i.in.closing.Swap(true) {
		return nil
	}
	close(i.stop)
	<-i.stopped // no buffer is given back from here on
	procMidiInStop.Call(i.handle)
	procMidiInReset.Call(i.handle) // the driver returns the buffers it holds
	for _, l := range i.in.long {
		if l.call(procMidiInUnprepare, i.handle) != 0 {
			keptMu.Lock()
			kept = append(kept, l)
			keptMu.Unlock()
			continue
		}
		l.pin.Unpin()
	}
	procMidiInClose.Call(i.handle)
	inputsMu.Lock()
	delete(inputs, i.instance)
	inputsMu.Unlock()
	return nil
}

// OpenIn opens a device's input and starts it; each message is handed on whole.
func (s System) OpenIn(id string, deliver func([]byte)) (Input, error) {
	return s.OpenInStamped(id, func(m Stamped) { deliver(m.Message) })
}

// OpenInStamped opens a device's input and starts it; each message is handed on with its stamps.
func (s System) OpenInStamped(id string, deliver func(Stamped)) (Input, error) {
	p, err := s.find(id)
	if err != nil || p.in < 0 {
		return nil, ErrNoPort
	}
	in := &winInput{deliver: deliver, back: make(chan int, inBuffers)}
	inputsMu.Lock()
	nextIn++
	instance := nextIn
	inputs[instance] = in
	inputsMu.Unlock()
	var handle uintptr
	if r, _, _ := procMidiInOpen.Call(uintptr(unsafe.Pointer(&handle)), uintptr(p.in), inProc, instance, callbackFunction); r != 0 {
		inputsMu.Lock()
		delete(inputs, instance)
		inputsMu.Unlock()
		return nil, fmt.Errorf("midiInOpen failed (%d)", r)
	}
	i := &winIn{handle: handle, instance: instance, in: in, stop: make(chan struct{}), stopped: make(chan struct{})}
	i.listen()
	go i.refill()
	// WinMM's stamps count from midiInStart: its moment on the timeline, the middle of the call, within the call's own length
	before := Now()
	in.start.Store(before)
	r, _, _ := procMidiInStart.Call(handle)
	in.start.Store(before + (Now()-before)/2)
	if r != 0 {
		_ = i.Close()
		return nil, fmt.Errorf("midiInStart failed (%d)", r)
	}
	return i, nil
}

// CardID has no meaning on Windows, which names a port by its device's name.
func CardID(string) string { return "" }
