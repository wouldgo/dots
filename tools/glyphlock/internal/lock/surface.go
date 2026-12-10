package lock

import (
	"fmt"
	"image"
	"log"
	"syscall"

	"golang.org/x/sys/unix"

	"glyphlock/internal/render"
	"glyphlock/internal/wayland"
)

type buffer struct {
	id    uint32
	data  []byte // shared mapping: the compositor reads it while busy
	frame *render.Frame
	busy  bool
}

func (b *buffer) handle(_ *Locker, m wayland.Message) {
	if m.Opcode == bufferEventRelease {
		b.busy = false
	}
}

func (l *Locker) newBuffer(w, h int, format uint32) *buffer {
	stride := w * render.BytesPerPixel
	size := stride * h
	fd, err := unix.MemfdCreate("glyphlock", unix.MFD_CLOEXEC)
	if err != nil {
		panic(fmt.Sprintf("memfd_create: %v", err))
	}
	// The compositor gets its own fd with create_pool
	defer wayland.CloseFD(fd)
	if err := syscall.Ftruncate(fd, int64(size)); err != nil {
		panic(fmt.Sprintf("ftruncate: %v", err))
	}
	data, err := syscall.Mmap(fd, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		panic(fmt.Sprintf("mmap: %v", err))
	}
	pool := l.newObject(inert{})
	l.c.Send(l.shm, shmCreatePool, wayland.Uint(pool), wayland.FD(fd), wayland.Int(int32(size)))
	b := &buffer{id: 0, data: data, frame: render.NewFrame(data, w, h), busy: false}
	b.id = l.newObject(b)
	l.c.Send(pool, shmPoolCreateBuffer, wayland.Uint(b.id), wayland.Int(0), wayland.Int(int32(w)), wayland.Int(int32(h)),
		wayland.Int(int32(stride)), wayland.Uint(format))
	// The buffer keeps the pool's memory alive
	l.c.Send(pool, shmPoolDestroy)
	return b
}

// surface is a wl_surface and the two buffers it alternates. The zero surface
// does not exist for the compositor yet.
type surface struct {
	id      uint32
	format  uint32 // of wl_shm
	scale   int32  // the buffer scale last sent, 0 for none
	bufs    [2]*buffer
	frameCB uint32 // pending frame callback, 0 for none
}

func (l *Locker) newSurface(format uint32) surface {
	s := surface{id: l.newObject(inert{}), format: format, scale: 0, bufs: [2]*buffer{}, frameCB: 0}
	l.c.Send(l.compositor, compositorCreateSurface, wayland.Uint(s.id))
	return s
}

// released is nil while the compositor holds every buffer: a release event
// follows. w and h must not change without freeBuffers.
func (s *surface) released(l *Locker, w, h int) *buffer {
	for i := range s.bufs {
		if s.bufs[i] == nil {
			s.bufs[i] = l.newBuffer(w, h, s.format)
		}
		if !s.bufs[i].busy {
			return s.bufs[i]
		}
	}
	return nil
}

// commit shows buf; damage is against the buffer shown before it, not
// against what buf held.
func (s *surface) commit(l *Locker, buf *buffer, scale int32, damage image.Rectangle) {
	if s.scale != scale {
		l.c.Send(s.id, surfaceSetBufferScale, wayland.Int(scale))
		s.scale = scale
	}
	l.c.Send(s.id, surfaceAttach, wayland.Uint(buf.id), wayland.Int(0), wayland.Int(0))
	if !damage.Empty() {
		l.c.Send(s.id, surfaceDamageBuffer, wayland.Int(int32(damage.Min.X)), wayland.Int(int32(damage.Min.Y)),
			wayland.Int(int32(damage.Dx())), wayland.Int(int32(damage.Dy())))
	}
	s.frameCB = l.newObject(frameCallback{s: s})
	l.c.Send(s.id, surfaceFrame, wayland.Uint(s.frameCB))
	l.c.Send(s.id, surfaceCommit)
	buf.busy = true
}

func (s *surface) freeBuffers(c *wayland.Conn) {
	for i, b := range s.bufs {
		if b == nil {
			continue
		}
		// Destroying a busy buffer is allowed: the compositor keeps its copy
		c.Send(b.id, bufferDestroy)
		if err := syscall.Munmap(b.data); err != nil {
			log.Printf("munmap: %v", err)
		}
		s.bufs[i] = nil
	}
}

// destroy requires the role object of s to be destroyed first.
func (s *surface) destroy(c *wayland.Conn) {
	s.freeBuffers(c)
	if s.id != 0 {
		c.Send(s.id, surfaceDestroy)
		s.id = 0
	}
}
