package lock

import "time"

// Defaults until the compositor sends wl_keyboard.repeat_info.
const (
	defaultRepeatRate  = 25
	defaultRepeatDelay = 600
)

// keyRepeat is client-side: below version 10 wl_keyboard sends one press.
// While fire is set, rate is positive and key is held down.
type keyRepeat struct {
	rate  int32 // per second, 0 disables
	delay int32 // milliseconds
	key   uint32
	timer *time.Timer
	fire  <-chan time.Time // nil while no key repeats
}

func newKeyRepeat() keyRepeat {
	return keyRepeat{rate: defaultRepeatRate, delay: defaultRepeatDelay, key: 0, timer: nil, fire: nil}
}

// configure stops a repeat in progress when rate disables repeating.
func (r *keyRepeat) configure(rate, delay int32) {
	r.rate, r.delay = rate, delay
	if rate <= 0 {
		r.stop()
	}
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

// next must only follow a receive from fire.
func (r *keyRepeat) next() {
	r.timer.Reset(time.Second / time.Duration(r.rate))
}

func (r *keyRepeat) stop() {
	if r.timer != nil {
		r.timer.Stop()
	}
	r.timer, r.fire, r.key = nil, nil, 0
}
