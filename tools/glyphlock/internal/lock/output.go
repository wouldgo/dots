package lock

import (
	"image"

	"glyphlock/internal/render"
	"glyphlock/internal/scene"
	"glyphlock/internal/wayland"
)

// output has a lock surface only from addLockSurface on, and a size only from
// the first configure on: nothing is drawn before both.
type output struct {
	name        uint32 // registry name, the key of Locker.outputs
	id          uint32
	scale       int32
	done        bool
	surface     surface
	lockSurface uint32
	width       int // logical size, from configure
	height      int
	canvas      *render.Canvas  // nil until drawn at the current size and scale
	lastPaint   image.Rectangle // damage of the last frame
	dirty       bool
}

func (o *output) handle(l *Locker, m wayland.Message) {
	switch m.Opcode {
	case outputEventDone:
		o.done = true
		// An output plugged in after locking needs its lock surface too
		if l.lock != 0 && o.lockSurface == 0 {
			o.addLockSurface(l)
		}
		o.dirty = true
	case outputEventScale:
		d := wayland.NewDecoder(m.Data)
		o.scale = max(1, d.NextInt())
	}
}

func (o *output) addLockSurface(l *Locker) {
	o.surface = l.newSurface(shmXRGB8888)
	o.lockSurface = l.newObject(lockSurface{o: o})
	l.c.Send(l.lock, lockGetLockSurface, wayland.Uint(o.lockSurface), wayland.Uint(o.surface.id), wayland.Uint(o.id))
}

// removeLockSurface leaves a solid color on o unless the session is unlocked.
func (o *output) removeLockSurface(c *wayland.Conn) {
	if o.lockSurface != 0 {
		c.Send(o.lockSurface, lockSurfaceDestroy)
		o.lockSurface = 0
	}
	o.surface.destroy(c)
	o.canvas = nil
}

// resize drops the buffers of another size.
func (o *output) resize(c *wayland.Conn, w, h int) {
	if w != o.width || h != o.height {
		o.width, o.height = w, h
		o.dropCanvas(c)
	}
	o.dirty = true
}

func (o *output) dropCanvas(c *wayland.Conn) {
	o.surface.freeBuffers(c)
	o.canvas = nil
}

// destroy ends every object of o; o must not be rendered again.
func (o *output) destroy(c *wayland.Conn) {
	o.removeLockSurface(c)
	c.Send(o.id, outputRelease)
}

// render draws at most one frame per frame callback, and only into a buffer
// the compositor has released.
func (o *output) render(l *Locker) {
	if o.lockSurface == 0 || o.width == 0 || o.surface.frameCB != 0 || (!o.dirty && !l.motion.moving) {
		return
	}
	if o.surface.scale != o.scale {
		o.dropCanvas(l.c)
	}
	w, h := o.width*int(o.scale), o.height*int(o.scale)
	buf := o.surface.released(l, w, h)
	if buf == nil {
		return // a release event brings us back
	}
	g := l.glyphsFor(o.scale)
	if o.canvas == nil {
		o.canvas = render.NewCanvas(w, h, g.CellW, g.CellH, l.cfg.Theme)
	}
	l.motion.advance()
	scene.Draw(o.canvas, l.motion.figure, l.status())
	paint := buf.frame.Paint(o.canvas, g)
	// The frame on screen is in the other buffer: what it drew goes away too
	o.surface.commit(l, buf, o.scale, paint.Union(o.lastPaint))
	o.lastPaint = paint
	o.dirty = false
}
