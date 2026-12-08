// Package input turns wl_keyboard key codes into keysyms and text with
// libxkbcommon.
package input

/*
#cgo pkg-config: xkbcommon
#include <stdlib.h>
#include <xkbcommon/xkbcommon.h>

static const char *mod_ctrl(void) { return XKB_MOD_NAME_CTRL; }
static const char *mod_caps(void) { return XKB_MOD_NAME_CAPS; }
*/
import "C"

import (
	"errors"
	"fmt"
	"log"
	"syscall"
	"unsafe"
)

// Keysyms from xkbcommon-keysyms.h.
const (
	KeyReturn    = 0xff0d
	KeyKPEnter   = 0xff8d
	KeyBackSpace = 0xff08
	KeyEscape    = 0xff1b
)

type Keyboard struct {
	ctx    *C.struct_xkb_context
	keymap *C.struct_xkb_keymap
	state  *C.struct_xkb_state
}

func NewKeyboard() *Keyboard {
	return &Keyboard{ctx: C.xkb_context_new(C.XKB_CONTEXT_NO_FLAGS)}
}

// SetKeymap takes ownership of fd, the one wl_keyboard.keymap carries; size
// counts the trailing NUL.
func (k *Keyboard) SetKeymap(fd int, size int) error {
	defer closeFD(fd)
	data, err := syscall.Mmap(fd, 0, size, syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return fmt.Errorf("keymap mmap: %w", err)
	}
	defer unmap(data)
	str := C.CBytes(data)
	defer C.free(str)
	km := C.xkb_keymap_new_from_buffer(k.ctx, (*C.char)(str), C.size_t(len(data)-1),
		C.XKB_KEYMAP_FORMAT_TEXT_V1, C.XKB_KEYMAP_COMPILE_NO_FLAGS)
	if km == nil {
		return errors.New("xkb: cannot compile the keymap")
	}
	if k.state != nil {
		C.xkb_state_unref(k.state)
		C.xkb_keymap_unref(k.keymap)
	}
	k.keymap = km
	k.state = C.xkb_state_new(km)
	return nil
}

func (k *Keyboard) Ready() bool { return k.state != nil }

func (k *Keyboard) UpdateMods(depressed, latched, locked, group uint32) {
	if k.state == nil {
		return
	}
	C.xkb_state_update_mask(k.state, C.xkb_mod_mask_t(depressed), C.xkb_mod_mask_t(latched),
		C.xkb_mod_mask_t(locked), 0, 0, C.xkb_layout_index_t(group))
}

// Sym takes an evdev code as Wayland sends it; xkb codes are 8 higher.
func (k *Keyboard) Sym(key uint32) uint32 {
	return uint32(C.xkb_state_key_get_one_sym(k.state, C.xkb_keycode_t(key+8)))
}

// Text is nil for keys that type nothing or only a control character; the
// caller must zero what it gets, it may be part of a password.
func (k *Keyboard) Text(key uint32) []byte {
	var buf [64]C.char
	n := C.xkb_state_key_get_utf8(k.state, C.xkb_keycode_t(key+8), &buf[0], C.size_t(len(buf)))
	if n <= 0 || int(n) >= len(buf) {
		return nil
	}
	b := C.GoBytes(unsafe.Pointer(&buf[0]), C.int(n))
	if len(b) == 1 && (b[0] < 0x20 || b[0] == 0x7f) {
		return nil // control characters
	}
	return b
}

func (k *Keyboard) Repeats(key uint32) bool {
	return C.xkb_keymap_key_repeats(k.keymap, C.xkb_keycode_t(key+8)) == 1
}

func (k *Keyboard) Ctrl() bool { return k.modActive(C.mod_ctrl(), C.XKB_STATE_MODS_EFFECTIVE) }

func (k *Keyboard) CapsLock() bool {
	return k.state != nil && k.modActive(C.mod_caps(), C.XKB_STATE_MODS_LOCKED)
}

func (k *Keyboard) modActive(name *C.char, kind C.enum_xkb_state_component) bool {
	return C.xkb_state_mod_name_is_active(k.state, name, kind) == 1
}

func unmap(data []byte) {
	if err := syscall.Munmap(data); err != nil {
		log.Printf("keymap munmap: %v", err)
	}
}

func closeFD(fd int) {
	if err := syscall.Close(fd); err != nil {
		log.Printf("keymap fd: %v", err)
	}
}
