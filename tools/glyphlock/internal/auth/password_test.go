package auth

import (
	"bytes"
	"testing"
)

func TestBackspaceRemovesOneWholeRune(t *testing.T) {
	p := NewPassword(16)
	p.Append([]byte("aè"))
	if !p.Backspace() || p.Runes() != 1 || string(p.buf) != "a" {
		t.Fatalf("left %q", p.buf)
	}
	if !bytes.Equal(p.buf[:cap(p.buf)][1:3], []byte{0, 0}) {
		t.Fatalf("removed bytes not zeroed: %v", p.buf[:3])
	}
}

func TestBackspaceOnEmptyReportsNothingRemoved(t *testing.T) {
	if NewPassword(4).Backspace() {
		t.Fatal("removed from an empty password")
	}
}

func TestAppendRefusesTextThatWouldNotFit(t *testing.T) {
	p := NewPassword(3)
	if !p.Append([]byte("ab")) || p.Append([]byte("è")) || string(p.buf) != "ab" {
		t.Fatalf("got %q", p.buf)
	}
}

func TestClearWipesTheWholeBackingArray(t *testing.T) {
	p := NewPassword(8)
	p.Append([]byte("secret"))
	p.Backspace()
	p.Clear()
	if !p.Empty() || !bytes.Equal(p.buf[:cap(p.buf)], make([]byte, 8)) {
		t.Fatalf("left %v", p.buf[:cap(p.buf)])
	}
}

func TestTakeReturnsACopyAndClears(t *testing.T) {
	p := NewPassword(8)
	p.Append([]byte("pw"))
	got := p.Take()
	if string(got) != "pw" || !p.Empty() || !bytes.Equal(p.buf[:cap(p.buf)], make([]byte, 8)) {
		t.Fatalf("took %q, left %v", got, p.buf[:cap(p.buf)])
	}
	clear(got)
	p.Append([]byte("x"))
	if string(p.buf) != "x" {
		t.Fatal("the taken copy aliases the password")
	}
}
