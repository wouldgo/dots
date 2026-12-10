package lock

import "testing"

func TestAKeyStopsRepeatingWhenTheCompositorDisablesRepeats(t *testing.T) {
	r := newKeyRepeat()
	r.start(30)
	if r.fire == nil {
		t.Fatal("a held key does not repeat")
	}
	r.configure(0, defaultRepeatDelay)
	if r.fire != nil {
		t.Fatal("still repeating at rate 0")
	}
	r.start(30)
	if r.fire != nil {
		t.Fatal("a new key repeats at rate 0")
	}
}
