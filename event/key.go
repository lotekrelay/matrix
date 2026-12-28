package event

// KeyPhase selects which keyboard dispatch phase a listener subscribes to.
type KeyPhase uint8

// Keyboard listener phases.
const (
	KeyPhaseBubble  KeyPhase = iota // Key presses not stopped by the focused subtree.
	KeyPhaseCapture                 // Key presses intercepted before the focused element.
	KeyPhaseRelease                 // Key release events not stopped by the focused subtree.
)

// ModMask is a bitmask of active keyboard or mouse modifier keys.
type ModMask uint8

// Modifier key flags.
const (
	ModNone  ModMask = 0
	ModShift ModMask = 1 << iota // Shift key.
	ModAlt                       // Alt or Option key.
	ModCtrl                      // Control key.
	ModSuper                     // Super, Command, or Windows key.
)

// Has reports whether every modifier bit in flag is set in m.
func (m ModMask) Has(flag ModMask) bool {
	panic("not implemented")
}

// Key identifies a logical keyboard key.
type Key uint16

// Logical key constants.
const (
	KeyUnknown Key = iota
	KeyRune
	KeyEnter
	KeyTab
	KeyBackTab
	KeyBackspace
	KeyEscape
	KeySpace
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyF13
	KeyF14
	KeyF15
	KeyF16
	KeyF17
	KeyF18
	KeyF19
	KeyF20
	KeyF21
	KeyF22
	KeyF23
	KeyF24
)

// KeyEvent reports a keyboard press, repeat, or release.
type KeyEvent struct {
	Key         Key     // Logical key constant.
	Rune        rune    // Printable character when Key is KeyRune.
	ShiftedRune rune    // Shifted alternate character when reported by the terminal.
	BaseRune    rune    // Unshifted base-layout character when reported by the terminal.
	Text        string  // Associated UTF-8 text when reported by the terminal.
	Mod         ModMask // Active modifier flags.
	Repeat      bool    // True for key auto-repeat events.
	Release     bool    // True for key release events.
	Propagation
}

// String formats k in canonical "+"-joined shortcut form such as "ctrl+shift+k".
func (k KeyEvent) String() string {
	panic("not implemented")
}

// Matches reports whether k matches the canonical shortcut pattern.
func (k KeyEvent) Matches(pattern string) bool {
	panic("not implemented")
}

func (KeyEvent) isInputEvent() {}
