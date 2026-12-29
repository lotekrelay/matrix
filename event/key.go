package event

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/keys"
)

// ModMask is a bitmask of keyboard modifier keys.
type ModMask uint8

// Modifier key flags.
const (
	ModShift ModMask = 1 << iota
	ModAlt           // Alt or Option.
	ModCtrl
	ModSuper // Super, Command, or Windows.
)

// Has reports whether m contains all modifiers in o.
func (m ModMask) Has(o ModMask) bool {
	return m&o == o
}

// Key identifies a logical keyboard key.
type Key uint16

// Logical key codes.
const (
	KeyUnknown Key = iota
	KeyRune        // Character key; see [KeyEvent.Rune].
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
	KeyMenu // Context menu key.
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

// KeyEvent represents a key press, repeat, or release.
type KeyEvent struct {
	Key         Key
	Rune        rune    // Character for a [KeyRune] event.
	ShiftedRune rune    // Shifted character, when reported by the terminal.
	BaseRune    rune    // Base-layout character, when reported by the terminal.
	Text        string  // Associated text produced by the key, when reported by the terminal.
	Mod         ModMask // Active modifier keys.
	Repeat      bool    // True for auto-repeated key presses.
	Release     bool    // True for key release events.
	Propagation
}

// KeyName formats a key pattern such as "ctrl+k" as a human-readable label
// (for example, "Ctrl K").
func KeyName(pattern string) string {
	var parts []string
	for rest := pattern; rest != ""; {
		// A leading '+' is the literal plus key, not a separator.
		i := strings.IndexByte(rest[1:], '+')
		if i < 0 {
			parts = append(parts, rest)
			break
		}
		parts, rest = append(parts, rest[:i+1]), rest[i+2:]
	}
	for i, part := range parts {
		first, size := utf8.DecodeRuneInString(part)
		parts[i] = string(unicode.ToUpper(first)) + part[size:]
	}
	return strings.Join(parts, " ")
}

// Matches reports whether k matches pattern, such as "ctrl+k", "shift+tab", or
// "?".
func (k *KeyEvent) Matches(pattern string) bool {
	return keys.Matches(pattern, keys.Key{
		Code: uint16(k.Key), Rune: k.Rune, Shifted: k.ShiftedRune, Base: k.BaseRune, Text: k.Text, Mod: uint8(k.Mod),
	})
}

// String formats k as a canonical key pattern.
func (k *KeyEvent) String() string {
	return keys.Format(keys.Key{
		Code: uint16(k.Key), Rune: k.Rune, Shifted: k.ShiftedRune, Text: k.Text, Mod: uint8(k.Mod),
	})
}
