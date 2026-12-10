// Package wayland is the client side of the Wayland wire protocol, limited to
// what a lock screen needs. Opcodes belong to the callers.
package wayland

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

// DisplayID is wl_display, the one object that exists before any request.
const DisplayID = 1

const (
	headerSize = 8
	// maxFDsPerRead bounds the SCM_RIGHTS buffer; libwayland sends at most 28.
	maxFDsPerRead = 28
	fdSize        = 4 // bytes of an fd in SCM_RIGHTS
	readChunk     = 1 << 16
	eventQueue    = 256 // events read ahead of the main loop
)

// Message is one event; FD is -1 unless the event carries one.
type Message struct {
	Object uint32
	Opcode uint16
	Data   []byte
	FD     int
}

// fdRouting hands received fds to the events that carry them. Only event 0
// of objects marked with expect carries an fd (wl_keyboard.keymap), so fds
// are consumed in arrival order by those events alone.
type fdRouting struct {
	mu     sync.Mutex
	withFD map[uint32]bool
	queue  []int
}

func newFDRouting() *fdRouting {
	return &fdRouting{withFD: map[uint32]bool{}}
}

func (r *fdRouting) expect(obj uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.withFD[obj] = true
}

func (r *fdRouting) forget(obj uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.withFD, obj)
}

func (r *fdRouting) push(fds []int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue = append(r.queue, fds...)
}

// take returns -1 when obj carries no fd or none has arrived.
func (r *fdRouting) take(obj uint32, opcode uint16) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if opcode != 0 || !r.withFD[obj] || len(r.queue) == 0 {
		return -1
	}
	fd := r.queue[0]
	r.queue = r.queue[1:]
	return fd
}

// Conn is the socket to the compositor. Send must be called from one
// goroutine; events arrive on Events from a reader goroutine of their own.
type Conn struct {
	sock   *net.UnixConn
	Events <-chan Message
	Err    <-chan error
	fds    *fdRouting
	next   uint32   // next never-used object id
	free   []uint32 // ids returned by wl_display.delete_id, reused first
}

// Dial connects to $WAYLAND_DISPLAY and starts the reader goroutine, which
// lives as long as the process.
func Dial() (*Conn, error) {
	path, err := socketPath(os.Getenv("WAYLAND_DISPLAY"), os.Getenv("XDG_RUNTIME_DIR"))
	if err != nil {
		return nil, err
	}
	sock, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	return newConn(sock), nil
}

func socketPath(display, runtimeDir string) (string, error) {
	if display == "" {
		display = "wayland-0"
	}
	if filepath.IsAbs(display) {
		return display, nil
	}
	if runtimeDir == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set")
	}
	return filepath.Join(runtimeDir, display), nil
}

func newConn(sock *net.UnixConn) *Conn {
	events := make(chan Message, eventQueue)
	errs := make(chan error, 1)
	fds := newFDRouting()
	go readLoop(sock, fds, events, errs)
	return &Conn{
		sock:   sock,
		Events: events,
		Err:    errs,
		fds:    fds,
		next:   DisplayID + 1,
		free:   nil,
	}
}

// NewID must only be followed by a request creating that object: the
// compositor rejects ids that skip ahead of the ones it has seen.
func (c *Conn) NewID() uint32 {
	if n := len(c.free); n > 0 {
		id := c.free[n-1]
		c.free = c.free[:n-1]
		return id
	}
	id := c.next
	c.next++
	return id
}

// Release is valid only after the compositor's delete_id for id.
func (c *Conn) Release(id uint32) {
	c.fds.forget(id)
	c.free = append(c.free, id)
}

// ExpectFD must run before the request that creates obj, or the reader may
// see its fd-carrying event first.
func (c *Conn) ExpectFD(obj uint32) {
	c.fds.expect(obj)
}

// Send panics on a write failure: once locked, dying keeps the session
// locked, and before locking Connect recovers it into an error.
func (c *Conn) Send(obj uint32, opcode uint16, args ...Arg) {
	msg, fds := encode(obj, opcode, args)
	var oob []byte
	if len(fds) > 0 {
		oob = syscall.UnixRights(fds...)
	}
	if _, _, err := c.sock.WriteMsgUnix(msg, oob, nil); err != nil {
		panic(fmt.Sprintf("wayland write: %v", err))
	}
}

func readLoop(sock *net.UnixConn, fds *fdRouting, events chan<- Message, errs chan<- error) {
	var buf []byte
	chunk := make([]byte, readChunk)
	oob := make([]byte, syscall.CmsgSpace(maxFDsPerRead*fdSize))
	for {
		n, oobn, _, _, err := sock.ReadMsgUnix(chunk, oob)
		if err != nil {
			errs <- fmt.Errorf("wayland socket: %w", err)
			return
		}
		if n == 0 {
			errs <- errors.New("wayland socket closed by the compositor")
			return
		}
		received, err := parseRights(oob[:oobn])
		if err != nil {
			errs <- err
			return
		}
		fds.push(received)
		buf = append(buf, chunk[:n]...)
		msgs, rest, err := splitMessages(buf)
		if err != nil {
			errs <- err
			return
		}
		for _, m := range msgs {
			m.FD = fds.take(m.Object, m.Opcode)
			events <- m
		}
		buf = append(buf[:0], rest...)
	}
}

func parseRights(oob []byte) ([]int, error) {
	if len(oob) == 0 {
		return nil, nil
	}
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, fmt.Errorf("wayland control message: %w", err)
	}
	var fds []int
	for _, m := range msgs {
		got, err := syscall.ParseUnixRights(&m)
		if err != nil {
			return nil, fmt.Errorf("wayland fds: %w", err)
		}
		fds = append(fds, got...)
	}
	return fds, nil
}

// splitMessages returns the complete messages at the front of buf and the
// incomplete tail, which aliases buf. Message data is copied out of buf.
func splitMessages(buf []byte) ([]Message, []byte, error) {
	var msgs []Message
	for len(buf) >= headerSize {
		word := binary.LittleEndian.Uint32(buf[4:])
		size := int(word >> 16)
		if size < headerSize {
			return nil, nil, fmt.Errorf("wayland: bad message size %d", size)
		}
		if len(buf) < size {
			break
		}
		msgs = append(msgs, Message{
			Object: binary.LittleEndian.Uint32(buf),
			Opcode: uint16(word),
			Data:   append([]byte(nil), buf[headerSize:size]...),
			FD:     -1,
		})
		buf = buf[size:]
	}
	return msgs, buf, nil
}

type argKind int

const (
	argUint argKind = iota
	argString
	argFD
)

// Arg is one request argument; int, object and new_id travel as argUint.
type Arg struct {
	kind argKind
	u    uint32
	s    string
	fd   int
}

// Uint also carries object and new_id arguments.
func Uint(v uint32) Arg { return Arg{kind: argUint, u: v} }

// Int travels as its two's complement.
func Int(v int32) Arg { return Arg{kind: argUint, u: uint32(v)} }

// String must not contain NUL, which ends it for the compositor.
func String(s string) Arg { return Arg{kind: argString, s: s} }

// FD stays owned by the caller: the compositor receives a duplicate.
func FD(fd int) Arg { return Arg{kind: argFD, fd: fd} }

// encode lays out one request; fds travel beside the bytes, not in them.
func encode(obj uint32, opcode uint16, args []Arg) ([]byte, []int) {
	msg := make([]byte, headerSize)
	var fds []int
	for _, a := range args {
		switch a.kind {
		case argUint:
			msg = binary.LittleEndian.AppendUint32(msg, a.u)
		case argString:
			// The length counts the NUL; the padding to 4 bytes does not.
			msg = binary.LittleEndian.AppendUint32(msg, uint32(len(a.s)+1))
			msg = append(msg, a.s...)
			msg = append(msg, 0)
			for len(msg)%4 != 0 {
				msg = append(msg, 0)
			}
		case argFD:
			fds = append(fds, a.fd)
		}
	}
	binary.LittleEndian.PutUint32(msg, obj)
	binary.LittleEndian.PutUint32(msg[4:], uint32(len(msg))<<16|uint32(opcode))
	return msg, fds
}

// Decoder reads event arguments in order; past the end it yields zero values
// and Short reports true.
type Decoder struct {
	data  []byte
	short bool
}

// NewDecoder reads data in place, without changing it.
func NewDecoder(data []byte) *Decoder { return &Decoder{data: data} }

// Short tells a missing argument from one that is really zero.
func (d *Decoder) Short() bool { return d.short }

// NextUint also reads object and new_id arguments.
func (d *Decoder) NextUint() uint32 {
	if len(d.data) < 4 {
		d.short = true
		return 0
	}
	v := binary.LittleEndian.Uint32(d.data)
	d.data = d.data[4:]
	return v
}

// NextInt reads a signed argument.
func (d *Decoder) NextInt() int32 { return int32(d.NextUint()) }

// NextString drops the trailing NUL; a null string reads as "".
func (d *Decoder) NextString() string {
	n := int(d.NextUint())
	padded := (n + 3) &^ 3
	if n == 0 || len(d.data) < padded {
		d.short = d.short || n != 0
		d.data = nil
		return ""
	}
	s := string(d.data[:n-1])
	d.data = d.data[padded:]
	return s
}

// CloseFD logs instead of returning: no caller can act on a failed close.
func CloseFD(fd int) {
	if err := syscall.Close(fd); err != nil {
		log.Printf("close fd %d: %v", fd, err)
	}
}
