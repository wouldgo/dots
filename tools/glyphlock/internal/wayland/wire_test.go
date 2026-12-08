package wayland

import (
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestEncodedRequestsDecodeToTheirArguments(t *testing.T) {
	// Every string length mod 4, so each padding case is covered
	strings := []string{"", "a", "ab", "abc", "abcd"}
	for _, s := range strings {
		msg, _ := encode(7, 3, []Arg{Uint(1), String(s), Int(-2)})
		msgs, rest, err := splitMessages(msg)
		if err != nil || len(rest) != 0 || len(msgs) != 1 {
			t.Fatalf("%q: %d messages, %d left over, err %v", s, len(msgs), len(rest), err)
		}
		m := msgs[0]
		if m.Object != 7 || m.Opcode != 3 {
			t.Fatalf("%q: header object %d opcode %d", s, m.Object, m.Opcode)
		}
		d := NewDecoder(m.Data)
		if u, got, i := d.NextUint(), d.NextString(), d.NextInt(); u != 1 || got != s || i != -2 || d.Short() {
			t.Fatalf("%q: decoded %d %q %d short=%v", s, u, got, i, d.Short())
		}
	}
}

func TestFDsTravelBesideTheBytes(t *testing.T) {
	msg, fds := encode(1, 0, []Arg{FD(42), Uint(9)})
	if len(fds) != 1 || fds[0] != 42 {
		t.Fatalf("fds %v", fds)
	}
	if len(msg) != headerSize+4 {
		t.Fatalf("an fd took space in the message: %d bytes", len(msg))
	}
}

func TestSplitMessagesKeepsAnIncompleteTail(t *testing.T) {
	a, _ := encode(2, 0, []Arg{Uint(5)})
	b, _ := encode(3, 1, []Arg{String("hello")})
	buf := append(append([]byte{}, a...), b[:len(b)-1]...)
	msgs, rest, err := splitMessages(buf)
	if err != nil || len(msgs) != 1 || msgs[0].Object != 2 || len(rest) != len(b)-1 {
		t.Fatalf("%d messages, %d left over, err %v", len(msgs), len(rest), err)
	}
}

func TestSplitMessagesRejectsASizeSmallerThanTheHeader(t *testing.T) {
	msg, _ := encode(2, 0, nil)
	msg[6], msg[7] = 4, 0 // size 4
	if _, _, err := splitMessages(msg); err == nil {
		t.Fatal("accepted a 4-byte message")
	}
}

func TestDecoderPastTheEndIsShort(t *testing.T) {
	d := NewDecoder([]byte{1, 0})
	if d.NextUint() != 0 || !d.Short() {
		t.Fatal("a truncated uint was not reported")
	}
	msg, _ := encode(1, 0, []Arg{String("abcdef")})
	d = NewDecoder(msg[headerSize : len(msg)-4])
	if d.NextString() != "" || !d.Short() {
		t.Fatal("a truncated string was not reported")
	}
}

// connPair is a Conn reading from the far end of a socket pair.
func connPair(t *testing.T) (*Conn, *net.UnixConn) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	ends := make([]*net.UnixConn, 2)
	for i, fd := range fds {
		f := os.NewFile(uintptr(fd), "pair")
		c, err := net.FileConn(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		ends[i] = c.(*net.UnixConn)
	}
	t.Cleanup(func() { closeEnds(t, ends) })
	return newConn(ends[0]), ends[1]
}

func closeEnds(t *testing.T, ends []*net.UnixConn) {
	for _, e := range ends {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	}
}

func nextEvent(t *testing.T, c *Conn) Message {
	t.Helper()
	select {
	case m := <-c.Events:
		return m
	case err := <-c.Err:
		t.Fatal(err)
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
	return Message{}
}

func TestMessagesSplitAcrossReadsArriveWhole(t *testing.T) {
	c, peer := connPair(t)
	msg, _ := encode(5, 2, []Arg{String("split me")})
	if _, err := peer.Write(msg[:5]); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := peer.Write(msg[5:]); err != nil {
		t.Fatal(err)
	}
	m := nextEvent(t, c)
	if got := NewDecoder(m.Data).NextString(); m.Object != 5 || got != "split me" {
		t.Fatalf("object %d, %q", m.Object, got)
	}
}

func TestFDGoesOnlyToEventZeroOfAnExpectingObject(t *testing.T) {
	c, peer := connPair(t)
	c.ExpectFD(9)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeFiles(t, r, w) })

	other, _ := encode(8, 0, nil)   // not expecting
	wrongOp, _ := encode(9, 1, nil) // expecting, but not event 0
	keymap, _ := encode(9, 0, nil)
	stream := append(append(other, wrongOp...), keymap...)
	if _, _, err := peer.WriteMsgUnix(stream, syscall.UnixRights(int(r.Fd())), nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		obj   uint32
		hasFD bool
	}{{8, false}, {9, false}, {9, true}} {
		m := nextEvent(t, c)
		if m.Object != want.obj || (m.FD >= 0) != want.hasFD {
			t.Fatalf("object %d opcode %d fd %d, want fd: %v", m.Object, m.Opcode, m.FD, want.hasFD)
		}
		if m.FD >= 0 {
			CloseFD(m.FD)
		}
	}
}

func TestNewIDReusesReleasedIDsFirst(t *testing.T) {
	c, _ := connPair(t)
	a, b := c.NewID(), c.NewID()
	c.Release(a)
	if got := c.NewID(); got != a {
		t.Fatalf("got %d, want released %d", got, a)
	}
	if got := c.NewID(); got != b+1 {
		t.Fatalf("got %d, want fresh %d", got, b+1)
	}
}

func TestSocketPath(t *testing.T) {
	cases := []struct {
		display, runtime, want string
		fails                  bool
	}{
		{"", "/run/user/1", "/run/user/1/wayland-0", false},
		{"wayland-2", "/run/user/1", "/run/user/1/wayland-2", false},
		{"/tmp/sock", "", "/tmp/sock", false},
		{"wayland-1", "", "", true},
	}
	for _, tc := range cases {
		got, err := socketPath(tc.display, tc.runtime)
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("socketPath(%q, %q) = %q, %v", tc.display, tc.runtime, got, err)
		}
	}
}

func closeFiles(t *testing.T, files ...*os.File) {
	for _, f := range files {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}
}
