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
	"syscall"
	"time"

	"golang.org/x/image/font/sfnt"
	"golang.org/x/sys/unix"

	"glyphlock/internal/auth"
	"glyphlock/internal/figure"
	"glyphlock/internal/input"
	"glyphlock/internal/render"
	"glyphlock/internal/scene"
	"glyphlock/internal/theme"
	"glyphlock/internal/wayland"
)

const (
	maxPassword = 1024
	wrongShown  = 2 * time.Second
	// maxStep caps one physics step, so a figure resumes smoothly after
	// frames stopped (screens off) instead of jumping.
	maxStep = 0.05
	// Defaults until the compositor sends wl_keyboard.repeat_info.
	defaultRepeatRate  = 25
	defaultRepeatDelay = 600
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

// object is a protocol object that receives events.
type object interface {
	handle(l *Locker, m wayland.Message)
}

// inert receives no events worth reading; an fd sent to it is closed.
type inert struct{}

func (inert) handle(_ *Locker, m wayland.Message) {
	if m.FD >= 0 {
		wayland.CloseFD(m.FD)
	}
}

type registry struct{}

func (registry) handle(l *Locker, m wayland.Message) {
	d := wayland.NewDecoder(m.Data)
	switch m.Opcode {
	case registryEventGlobal:
		name, iface, version := d.NextUint(), d.NextString(), d.NextUint()
		l.global(name, iface, version)
	case registryEventGlobalRemove:
		l.removeOutput(d.NextUint())
	}
}

type callback struct{ done bool }

func (cb *callback) handle(_ *Locker, m wayland.Message) {
	if m.Opcode == callbackEventDone {
		cb.done = true
	}
}

type frameCallback struct{ o *output }

func (f frameCallback) handle(_ *Locker, m wayland.Message) {
	if m.Opcode == callbackEventDone {
		f.o.frameCB = 0
	}
}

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

type output struct {
	name        uint32 // registry name, the key of Locker.outputs
	id          uint32
	scale       int32
	done        bool
	surface     uint32
	lockSurface uint32
	width       int // logical size, from configure
	height      int
	bufScale    int32 // scale the buffers and canvas were made for
	bufs        [2]*buffer
	canvas      *render.Canvas
	frameCB     uint32 // pending frame callback, 0 for none
	dirty       bool
}

func (o *output) handle(l *Locker, m wayland.Message) {
	switch m.Opcode {
	case outputEventDone:
		o.done = true
		// An output plugged in after locking needs its lock surface too
		if l.lock != 0 && o.surface == 0 {
			l.addLockSurface(o)
		}
		o.dirty = true
	case outputEventScale:
		d := wayland.NewDecoder(m.Data)
		o.scale = max(1, d.NextInt())
	}
}

type lockSurface struct{ o *output }

func (s lockSurface) handle(l *Locker, m wayland.Message) {
	if m.Opcode != lockSurfaceEventConfigure {
		return
	}
	d := wayland.NewDecoder(m.Data)
	serial, w, h := d.NextUint(), int(d.NextUint()), int(d.NextUint())
	l.c.Send(s.o.lockSurface, lockSurfaceAckConfigure, wayland.Uint(serial))
	if w != s.o.width || h != s.o.height {
		s.o.width, s.o.height = w, h
		l.freeBuffers(s.o)
	}
	s.o.dirty = true
}

type sessionLock struct{}

func (sessionLock) handle(l *Locker, m wayland.Message) {
	switch m.Opcode {
	case lockEventLocked:
		l.locked = true
		l.signalReady()
	case lockEventFinished:
		if !l.locked {
			// Nothing locked yet: a plain error is safe
			log.Fatal("the compositor refused the lock: another lock screen running?")
		}
		panic("the compositor ended the lock")
	}
}

type seat struct{}

func (seat) handle(l *Locker, m wayland.Message) {
	if m.Opcode != seatEventCapabilities {
		return
	}
	hasKeyboard := wayland.NewDecoder(m.Data).NextUint()&seatCapKeyboard != 0
	switch {
	case hasKeyboard && l.keyboard == 0:
		id := l.c.NewID()
		l.objects[id] = keyboard{}
		l.c.ExpectFD(id)
		l.keyboard = id
		l.c.Send(l.seat, seatGetKeyboard, wayland.Uint(id))
	case !hasKeyboard && l.keyboard != 0:
		l.c.Send(l.keyboard, keyboardRelease)
		l.keyboard = 0
	}
}

type keyboard struct{}

func (keyboard) handle(l *Locker, m wayland.Message) {
	d := wayland.NewDecoder(m.Data)
	switch m.Opcode {
	case keyboardEventKeymap:
		format, size := d.NextUint(), d.NextUint()
		if m.FD < 0 {
			return
		}
		if format != keymapFormatXKBV1 {
			wayland.CloseFD(m.FD)
			return
		}
		if err := l.kb.SetKeymap(m.FD, int(size)); err != nil {
			panic(err)
		}
	case keyboardEventLeave:
		l.repeat.stop()
	case keyboardEventKey:
		d.NextUint() // serial
		d.NextUint() // time
		key, state := d.NextUint(), d.NextUint()
		if !l.kb.Ready() {
			return
		}
		if state == keyStatePressed {
			l.key(key)
			if l.kb.Repeats(key) {
				l.repeat.start(key)
			}
		} else if key == l.repeat.key {
			l.repeat.stop()
		}
	case keyboardEventModifiers:
		d.NextUint() // serial
		caps := l.kb.CapsLock()
		l.kb.UpdateMods(d.NextUint(), d.NextUint(), d.NextUint(), d.NextUint())
		if caps != l.kb.CapsLock() {
			l.markAllDirty()
		}
	case keyboardEventRepeatInfo:
		l.repeat.rate, l.repeat.delay = d.NextInt(), d.NextInt()
	}
}

// keyRepeat is client-side: below version 10 wl_keyboard sends one press.
type keyRepeat struct {
	rate  int32 // per second, 0 disables
	delay int32 // milliseconds
	key   uint32
	timer *time.Timer
	fire  <-chan time.Time // nil while no key repeats
}

func (r *keyRepeat) start(key uint32) {
	r.stop()
	if r.rate <= 0 {
		return
	}
	r.key = key
	r.timer = time.NewTimer(time.Duration(r.delay) * time.Millisecond)
	r.fire = r.timer.C
}

func (r *keyRepeat) stop() {
	if r.timer != nil {
		r.timer.Stop()
	}
	r.timer, r.fire, r.key = nil, nil, 0
}

type Locker struct {
	c       *wayland.Conn
	objects map[uint32]object

	registry, compositor, shm, seat, keyboard, lockMgr, lock uint32
	outputs                                                  map[uint32]*output

	kb     *input.Keyboard
	repeat keyRepeat

	cfg    Config
	glyphs map[int32]*render.Glyphs // by output scale

	events []figure.Event
	moving bool
	last   time.Time // of the last physics step

	password   *auth.Password
	verifying  bool
	wrongUntil time.Time
	wrongOver  <-chan time.Time
	auth       chan bool

	locked bool
}

// Connect binds the globals; an error means nothing is locked.
func Connect(c *wayland.Conn, cfg Config) (l *Locker, err error) {
	l = &Locker{
		c:        c,
		objects:  map[uint32]object{},
		outputs:  map[uint32]*output{},
		kb:       input.NewKeyboard(),
		repeat:   keyRepeat{rate: defaultRepeatRate, delay: defaultRepeatDelay},
		cfg:      cfg,
		glyphs:   map[int32]*render.Glyphs{},
		password: auth.NewPassword(maxPassword),
		auth:     make(chan bool, 1),
		last:     time.Now(),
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
	if o.lockSurface != 0 {
		l.c.Send(o.lockSurface, lockSurfaceDestroy)
	}
	l.freeBuffers(o)
	if o.surface != 0 {
		l.c.Send(o.surface, surfaceDestroy)
	}
	l.c.Send(o.id, outputRelease)
}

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
	if l.verifying {
		return
	}
	sym := l.kb.Sym(key)
	switch {
	case sym == input.KeyReturn || sym == input.KeyKPEnter:
		if l.password.Empty() {
			return
		}
		l.verifying = true
		l.event(figure.Submitted)
		go verify(l.cfg.PAMService, l.cfg.User, l.password.Take(), l.auth)
	case sym == input.KeyEscape || (l.kb.Ctrl() && (sym == 'u' || sym == input.KeyBackSpace)):
		if !l.password.Empty() {
			l.password.Clear()
			l.event(figure.Cleared)
		}
	case sym == input.KeyBackSpace:
		if l.password.Backspace() {
			l.event(figure.Deleted)
		}
	default:
		text := l.kb.Text(key)
		if len(text) > 0 && l.password.Append(text) {
			l.event(figure.Typed)
		}
		clear(text)
	}
}

// verify zeroes password when done; it runs off the main loop because PAM
// sleeps after a wrong password.
func verify(service, user string, password []byte, result chan<- bool) {
	ok := auth.Check(service, user, password)
	clear(password)
	result <- ok
}

func (l *Locker) event(e figure.Event) {
	l.events = append(l.events, e)
	if !l.moving {
		l.last = time.Now() // a figure at rest has no time to catch up on
	}
	l.moving = true
	l.markAllDirty()
}

// Lock requests the lock and a lock surface on every output already known.
func (l *Locker) Lock() {
	l.lock = l.newObject(sessionLock{})
	l.c.Send(l.lockMgr, lockManagerLock, wayland.Uint(l.lock))
	for _, o := range l.outputs {
		if o.done {
			l.addLockSurface(o)
		}
	}
}

func (l *Locker) addLockSurface(o *output) {
	o.surface = l.newObject(inert{})
	l.c.Send(l.compositor, compositorCreateSurface, wayland.Uint(o.surface))
	o.lockSurface = l.newObject(lockSurface{o: o})
	l.c.Send(l.lock, lockGetLockSurface, wayland.Uint(o.lockSurface), wayland.Uint(o.surface), wayland.Uint(o.id))
}

func (l *Locker) freeBuffers(o *output) {
	for i, b := range o.bufs {
		if b == nil {
			continue
		}
		// Destroying a busy buffer is allowed: the compositor keeps its copy
		l.c.Send(b.id, bufferDestroy)
		if err := syscall.Munmap(b.data); err != nil {
			log.Printf("munmap: %v", err)
		}
		o.bufs[i] = nil
	}
	o.canvas = nil
}

func (l *Locker) newBuffer(w, h int) *buffer {
	stride := w * 4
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
	b := &buffer{data: data, frame: render.NewFrame(data, w, h)}
	b.id = l.newObject(b)
	l.c.Send(pool, shmPoolCreateBuffer, wayland.Uint(b.id), wayland.Int(0), wayland.Int(int32(w)), wayland.Int(int32(h)),
		wayland.Int(int32(stride)), wayland.Uint(shmXRGB8888))
	// The buffer keeps the pool's memory alive
	l.c.Send(pool, shmPoolDestroy)
	return b
}

func (l *Locker) glyphsFor(scale int32) *render.Glyphs {
	g, ok := l.glyphs[scale]
	if !ok {
		g = render.NewGlyphs(l.cfg.Font, l.cfg.Size*float64(scale))
		l.glyphs[scale] = g
	}
	return g
}

func (l *Locker) markAllDirty() {
	for _, o := range l.outputs {
		o.dirty = true
	}
}

// advance runs once per rendered frame: with several outputs the steps are
// shorter, the motion the same.
func (l *Locker) advance() {
	now := time.Now()
	dt := min(now.Sub(l.last).Seconds(), maxStep)
	l.last = now
	if !l.moving && len(l.events) == 0 {
		return
	}
	l.moving = l.cfg.Figure.Update(dt, l.events)
	l.events = l.events[:0]
}

func (l *Locker) status() scene.Status {
	return scene.Status{
		Typed:     l.password.Runes(),
		Verifying: l.verifying,
		Wrong:     time.Now().Before(l.wrongUntil),
		CapsLock:  l.kb.CapsLock(),
	}
}

// render draws at most one frame per frame callback, and only into a buffer
// the compositor has released.
func (l *Locker) render(o *output) {
	if o.lockSurface == 0 || o.width == 0 || o.frameCB != 0 || (!o.dirty && !l.moving) {
		return
	}
	scale := o.scale
	if o.bufScale != scale {
		l.freeBuffers(o)
	}
	w, h := o.width*int(scale), o.height*int(scale)
	var buf *buffer
	for i := range o.bufs {
		if o.bufs[i] == nil {
			o.bufs[i] = l.newBuffer(w, h)
		}
		if !o.bufs[i].busy {
			buf = o.bufs[i]
			break
		}
	}
	if buf == nil {
		return // a release event brings us back
	}
	g := l.glyphsFor(scale)
	if o.canvas == nil {
		o.canvas = render.NewCanvas(w, h, g.CellW, g.CellH, l.cfg.Theme)
	}
	l.advance()
	scene.Draw(o.canvas, l.cfg.Figure, l.status())
	damage := buf.frame.Paint(o.canvas, g)

	if o.bufScale != scale {
		l.c.Send(o.surface, surfaceSetBufferScale, wayland.Int(scale))
		o.bufScale = scale
	}
	l.c.Send(o.surface, surfaceAttach, wayland.Uint(buf.id), wayland.Int(0), wayland.Int(0))
	if !damage.Empty() {
		l.c.Send(o.surface, surfaceDamageBuffer, wayland.Int(int32(damage.Min.X)), wayland.Int(int32(damage.Min.Y)),
			wayland.Int(int32(damage.Dx())), wayland.Int(int32(damage.Dy())))
	}
	o.frameCB = l.newObject(frameCallback{o: o})
	l.c.Send(o.surface, surfaceFrame, wayland.Uint(o.frameCB))
	l.c.Send(o.surface, surfaceCommit)
	buf.busy = true
	o.dirty = false
}

// Run returns only after a correct password, with the session unlocked.
func (l *Locker) Run() {
	for {
		for _, o := range l.outputs {
			l.render(o)
		}
		select {
		case m := <-l.c.Events:
			l.dispatch(m)
		case err := <-l.c.Err:
			panic(err)
		case <-l.repeat.fire:
			l.repeat.timer.Reset(time.Second / time.Duration(l.repeat.rate))
			l.key(l.repeat.key)
		case <-l.wrongOver:
			l.wrongOver = nil
			l.markAllDirty()
		case ok := <-l.auth:
			l.verifying = false
			if ok {
				l.c.Send(l.lock, lockUnlockAndDestroy)
				l.roundtrip()
				return
			}
			l.wrongUntil = time.Now().Add(wrongShown)
			l.wrongOver = time.After(wrongShown)
			l.event(figure.Wrong)
		}
	}
}
