// Package auth holds the typed password and checks it with PAM.
package auth

import "unicode/utf8"

// Password never reallocates, and its bytes past the length are always zero
// (Backspace zeroes what it drops): clearing the length wipes all ever typed.
type Password struct {
	buf []byte
}

// NewPassword fixes the capacity for good, in bytes.
func NewPassword(capacity int) *Password {
	return &Password{buf: make([]byte, 0, capacity)}
}

// Append refuses text that would not fit, rather than truncating mid-rune.
func (p *Password) Append(text []byte) bool {
	if len(p.buf)+len(text) > cap(p.buf) {
		return false
	}
	p.buf = append(p.buf, text...)
	return true
}

// Backspace removes one rune, not one byte, and zeroes its bytes.
func (p *Password) Backspace() bool {
	if len(p.buf) == 0 {
		return false
	}
	_, n := utf8.DecodeLastRune(p.buf)
	clear(p.buf[len(p.buf)-n:])
	p.buf = p.buf[:len(p.buf)-n]
	return true
}

// Clear zeroes every byte typed, not only the length.
func (p *Password) Clear() {
	clear(p.buf)
	p.buf = p.buf[:0]
}

// Take returns a copy the caller must zero, and clears p.
func (p *Password) Take() []byte {
	out := make([]byte, len(p.buf))
	copy(out, p.buf)
	p.Clear()
	return out
}

// Empty also holds after Take.
func (p *Password) Empty() bool { return len(p.buf) == 0 }

// Runes counts what Backspace removes one at a time.
func (p *Password) Runes() int { return utf8.RuneCount(p.buf) }
