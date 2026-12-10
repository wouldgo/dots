package lock

import (
	"log"
	"time"

	"glyphlock/internal/shatter"
	"glyphlock/internal/wayland"
)

const (
	// coverWait bounds how long the overlays can delay the unlock.
	coverWait = 300 * time.Millisecond
	// shatterSlack is how long past its end an animation may stay, for an
	// output that asks for no frames, such as one that is off.
	shatterSlack = time.Second
)

// overlay continues the lock screen over the unlocked session: a lock surface
// can never show what is behind it. It takes no input.
type overlay struct {
	surface       surface
	layerSurface  uint32
	width, height int // logical size, that of the lock surface
	scale         int32
	ready         bool // configured with that size
	closed        bool // by the compositor, or done
	shatter       *shatter.Shatter
	buffers       map[*buffer]*shatter.Buffer
}

func (v *overlay) handle(l *Locker, m wayland.Message) {
	switch m.Opcode {
	case layerSurfaceEventConfigure:
		d := wayland.NewDecoder(m.Data)
		serial, w, h := d.NextUint(), int(d.NextUint()), int(d.NextUint())
		if v.closed {
			return
		}
		l.c.Send(v.layerSurface, layerSurfaceAckConfigure, wayland.Uint(serial))
		v.ready = w == v.width && h == v.height
		if !v.ready {
			v.close(l.c) // the pieces would not match the screen
		}
	case layerSurfaceEventClosed:
		v.close(l.c)
	}
}

// newOverlay requires o to have been drawn.
func (l *Locker) newOverlay(o *output) *overlay {
	v := &overlay{
		surface:      l.newSurface(shmARGB8888),
		layerSurface: 0,
		width:        o.width,
		height:       o.height,
		scale:        o.surface.scale,
		ready:        false,
		closed:       false,
		shatter:      shatter.New(o.screen),
		buffers:      map[*buffer]*shatter.Buffer{},
	}
	region := l.newObject(inert{})
	l.c.Send(l.compositor, compositorCreateRegion, wayland.Uint(region))
	l.c.Send(v.surface.id, surfaceSetInputRegion, wayland.Uint(region))
	l.c.Send(region, regionDestroy)

	v.layerSurface = l.newObject(v)
	l.c.Send(l.layerShell, layerShellGetLayerSurface, wayland.Uint(v.layerSurface), wayland.Uint(v.surface.id),
		wayland.Uint(o.id), wayland.Uint(layerOverlay), wayland.String("glyphlock"))
	l.c.Send(v.layerSurface, layerSurfaceSetAnchor, wayland.Uint(anchorAllEdges))
	l.c.Send(v.layerSurface, layerSurfaceSetExclusiveZone, wayland.Int(ignoreExclusiveZones))
	l.c.Send(v.surface.id, surfaceCommit)
	return v
}

func (v *overlay) close(c *wayland.Conn) {
	if v.closed {
		return
	}
	v.closed = true
	c.Send(v.layerSurface, layerSurfaceDestroy)
	v.surface.destroy(c)
}

// render draws at most one frame per frame callback, as output.render.
func (v *overlay) render(l *Locker, t float64) {
	if v.closed || v.surface.frameCB != 0 {
		return
	}
	buf := v.surface.released(l, v.width*int(v.scale), v.height*int(v.scale))
	if buf == nil {
		return // a release event brings us back
	}
	first := len(v.buffers) == 0
	b, ok := v.buffers[buf]
	if !ok {
		b = v.shatter.NewBuffer(buf.frame)
		v.buffers[buf] = b
	}
	damage := v.shatter.Paint(b, t)
	if first {
		damage = buf.frame.Bounds()
	}
	v.surface.commit(l, buf, v.scale, damage)
}

// cover puts the lock screen, as shown now, on an overlay of every output.
// Outputs whose overlay is not ready in time get none.
func (l *Locker) cover() []*overlay {
	if l.layerShell == 0 {
		return nil
	}
	var overlays []*overlay
	for _, o := range l.outputs {
		if o.screen != nil {
			overlays = append(overlays, l.newOverlay(o))
		}
	}
	timeout := time.After(coverWait)
	for waiting(overlays) {
		select {
		case m := <-l.c.Events:
			l.dispatch(m)
		case err := <-l.c.Err:
			panic(err)
		case <-timeout:
			for _, v := range overlays {
				if !v.ready {
					v.close(l.c)
				}
			}
		}
	}
	for _, v := range overlays {
		v.render(l, 0)
	}
	return overlays
}

func waiting(overlays []*overlay) bool {
	for _, v := range overlays {
		if !v.ready && !v.closed {
			return true
		}
	}
	return false
}

// shatter requires the session to be unlocked already, so it only logs its
// failures.
func (l *Locker) shatter(overlays []*overlay) {
	start := time.Now()
	var longest float64
	for _, v := range overlays {
		longest = max(longest, v.shatter.Duration())
	}
	timeout := time.After(time.Duration(longest*float64(time.Second)) + shatterSlack)
	for {
		t := time.Since(start).Seconds()
		open := false
		for _, v := range overlays {
			if t >= v.shatter.Duration() {
				v.close(l.c)
			}
			v.render(l, t)
			open = open || !v.closed
		}
		if !open {
			return
		}
		select {
		case m := <-l.c.Events:
			l.dispatch(m)
		case err := <-l.c.Err:
			log.Printf("unlock animation: %v", err)
			return
		case <-timeout:
			return
		}
	}
}
