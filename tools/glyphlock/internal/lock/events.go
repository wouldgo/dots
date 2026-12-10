package lock

import (
	"log"

	"glyphlock/internal/wayland"
)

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

type frameCallback struct{ s *surface }

func (f frameCallback) handle(_ *Locker, m wayland.Message) {
	if m.Opcode == callbackEventDone {
		f.s.frameCB = 0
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
	s.o.resize(l.c, w, h)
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
		rate, delay := d.NextInt(), d.NextInt()
		l.repeat.configure(rate, delay)
	}
}
