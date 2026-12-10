// Package lock is the session lock (ext-session-lock-v1): a lock surface per
// output, the figure redrawn while it moves, the password checked by PAM.
//
// Once locked, any failure is a panic: the process dies and the compositor
// keeps the session locked, never the other way round.
package lock

import (
	"fmt"
	"log"
	"os"

	"golang.org/x/image/font/sfnt"

	"glyphlock/internal/figure"
	"glyphlock/internal/input"

	"glyphlock/internal/scene"
	"glyphlock/internal/theme"
	"glyphlock/internal/wayland"
)

// Config is everything checked before locking.
type Config struct {
	Font       *sfnt.Font
	Size       float64 // pixels at scale 1
	Theme      *theme.Theme
	Figure     figure.Figure
	PAMService string
	User       string // whose password unlocks
	// Ready, when set, gets one byte once locked and is closed (-f).
	Ready *os.File
}

// Locker belongs to one goroutine: handlers, rendering and Run share its
// fields without locks.
type Locker struct {
	c       *wayland.Conn
	objects map[uint32]object

	registry, compositor, shm, seat, keyboard, lockMgr uint32
	layerShell                                         uint32 // 0 where unsupported: no unlock animation
	lock                                               uint32 // 0 unless locked or locking
	outputs                                            map[uint32]*output

	kb      *input.Keyboard
	repeat  keyRepeat
	motion  motion
	attempt attempt

	cfg    Config
	glyphs map[int32]scene.Glyphs // by output scale

	locked bool
}

// Connect binds the globals; an error means nothing is locked.
func Connect(c *wayland.Conn, cfg Config) (l *Locker, err error) {
	kb, err := input.NewKeyboard()
	if err != nil {
		return nil, err
	}
	l = &Locker{
		c:       c,
		objects: map[uint32]object{},
		outputs: map[uint32]*output{},
		kb:      kb,
		repeat:  newKeyRepeat(),
		motion:  newMotion(cfg.Figure),
		attempt: newAttempt(),
		cfg:     cfg,
		glyphs:  map[int32]scene.Glyphs{},
	}
	defer func() {
		if r := recover(); r != nil {
			l, err = nil, fmt.Errorf("%v", r)
		}
	}()
	l.registry = l.newObject(registry{})
	l.c.Send(wayland.DisplayID, displayGetRegistry, wayland.Uint(l.registry))
	l.roundtrip() // globals
	l.roundtrip() // output scales and seat capabilities
	switch {
	case l.lockMgr == 0:
		return nil, fmt.Errorf("the compositor has no ext-session-lock-v1")
	case l.compositor == 0 || l.shm == 0:
		return nil, fmt.Errorf("the compositor has no wl_compositor v%d or wl_shm", compositorVersion)
	case len(l.outputs) == 0:
		return nil, fmt.Errorf("no outputs")
	}
	return l, nil
}

func (l *Locker) newObject(o object) uint32 {
	id := l.c.NewID()
	l.objects[id] = o
	return id
}

func (l *Locker) dispatch(m wayland.Message) {
	if m.Object != wayland.DisplayID {
		obj, ok := l.objects[m.Object]
		if !ok {
			obj = inert{} // destroyed already: drop, but close any fd
		}
		obj.handle(l, m)
		return
	}
	d := wayland.NewDecoder(m.Data)
	switch m.Opcode {
	case displayEventError:
		obj, code, msg := d.NextUint(), d.NextUint(), d.NextString()
		panic(fmt.Sprintf("wayland error on object %d, code %d: %s", obj, code, msg))
	case displayEventDeleteID:
		id := d.NextUint()
		delete(l.objects, id)
		l.c.Release(id)
	}
}

// roundtrip returns once the compositor has handled every request sent
// before it, dispatching events meanwhile.
func (l *Locker) roundtrip() {
	cb := &callback{}
	id := l.newObject(cb)
	l.c.Send(wayland.DisplayID, displaySync, wayland.Uint(id))
	for !cb.done {
		select {
		case m := <-l.c.Events:
			l.dispatch(m)
		case err := <-l.c.Err:
			panic(err)
		}
	}
}

func (l *Locker) bind(name uint32, iface string, version uint32, obj object) uint32 {
	id := l.newObject(obj)
	l.c.Send(l.registry, registryBind, wayland.Uint(name), wayland.String(iface), wayland.Uint(version), wayland.Uint(id))
	return id
}

func (l *Locker) global(name uint32, iface string, version uint32) {
	switch iface {
	case "wl_compositor":
		if version >= compositorVersion {
			l.compositor = l.bind(name, iface, compositorVersion, inert{})
		}
	case "wl_shm":
		l.shm = l.bind(name, iface, 1, inert{})
	case "wl_seat":
		// global: the first seat's keyboard is the one that unlocks
		if l.seat == 0 {
			l.seat = l.bind(name, iface, min(version, seatMaxVersion), seat{})
		}
	case "ext_session_lock_manager_v1":
		l.lockMgr = l.bind(name, iface, 1, inert{})
	case "zwlr_layer_shell_v1":
		l.layerShell = l.bind(name, iface, 1, inert{})
	case "wl_output":
		if version < outputMinVersion {
			return
		}
		o := &output{name: name, scale: 1}
		o.id = l.bind(name, iface, min(version, outputMaxVersion), o)
		l.outputs[name] = o
	}
}

func (l *Locker) removeOutput(name uint32) {
	o, ok := l.outputs[name]
	if !ok {
		return
	}
	delete(l.outputs, name)
	o.destroy(l.c)
}

// signalReady only logs a failure: the session is locked already.
func (l *Locker) signalReady() {
	if l.cfg.Ready == nil {
		return
	}
	if _, err := l.cfg.Ready.Write([]byte{1}); err != nil {
		log.Printf("telling the parent of -f: %v", err)
	}
	if err := l.cfg.Ready.Close(); err != nil {
		log.Printf("telling the parent of -f: %v", err)
	}
}

func (l *Locker) key(key uint32) {
	if l.attempt.verifying {
		return
	}
	password := l.attempt.password
	sym := l.kb.Sym(key)
	switch {
	case sym == input.KeyReturn || sym == input.KeyKPEnter:
		if password.Empty() {
			return
		}
		l.event(figure.Submitted)
		l.attempt.submit(l.cfg.PAMService, l.cfg.User)
	case sym == input.KeyEscape || (l.kb.Ctrl() && (sym == 'u' || sym == input.KeyBackSpace)):
		if !password.Empty() {
			password.Clear()
			l.event(figure.Cleared)
		}
	case sym == input.KeyBackSpace:
		if password.Backspace() {
			l.event(figure.Deleted)
		}
	default:
		text := l.kb.Text(key)
		if len(text) > 0 && password.Append(text) {
			l.event(figure.Typed)
		}
		clear(text)
	}
}

func (l *Locker) event(e figure.Event) {
	l.motion.add(e)
	l.markAllDirty()
}

// Lock requests the lock and a lock surface on every output already known.
func (l *Locker) Lock() {
	l.lock = l.newObject(sessionLock{})
	l.c.Send(l.lockMgr, lockManagerLock, wayland.Uint(l.lock))
	for _, o := range l.outputs {
		if o.done {
			o.addLockSurface(l)
		}
	}
}

func (l *Locker) glyphsFor(scale int32) scene.Glyphs {
	g, ok := l.glyphs[scale]
	if !ok {
		g = scene.NewGlyphs(l.cfg.Font, l.cfg.Size*float64(scale))
		l.glyphs[scale] = g
	}
	return g
}

func (l *Locker) markAllDirty() {
	for _, o := range l.outputs {
		o.dirty = true
	}
}

func (l *Locker) status() scene.Status {
	return scene.Status{
		Typed:     l.attempt.password.Runes(),
		Verifying: l.attempt.verifying,
		Wrong:     l.attempt.wrong(),
		CapsLock:  l.kb.CapsLock(),
	}
}

// unlock returns at the end of the animation, long after the session is usable.
func (l *Locker) unlock() {
	overlays := l.cover()
	l.c.Send(l.lock, lockUnlockAndDestroy)
	l.lock = 0
	for _, o := range l.outputs {
		o.removeLockSurface(l.c)
	}
	l.roundtrip()
	l.shatter(overlays)
}

// Run returns only after a correct password, with the session unlocked.
func (l *Locker) Run() {
	for {
		for _, o := range l.outputs {
			o.render(l)
		}
		select {
		case m := <-l.c.Events:
			l.dispatch(m)
		case err := <-l.c.Err:
			panic(err)
		case <-l.repeat.fire:
			l.repeat.next()
			l.key(l.repeat.key)
		case <-l.motion.tick:
			l.motion.tick = nil
			l.markAllDirty()
		case <-l.attempt.wrongOver:
			l.attempt.wrongOver = nil
			l.markAllDirty()
		case ok := <-l.attempt.result:
			if ok {
				l.unlock()
				return
			}
			l.attempt.reject()
			l.event(figure.Wrong)
		}
	}
}
