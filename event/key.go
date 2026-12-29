package event

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/keys"
)

// ModMask is a set of modifier keys.
type ModMask uint8

// Modifier keys.
const (
	ModShift ModMask = 1 << iota
	ModAlt           // Alt, or Option.
	ModCtrl
	ModSuper // Super, Command, or Windows.
)

// Has reports whether m includes every key in o.
func (m ModMask) Has(o ModMask) bool {
	return m&o == o
}

// Key is a key by what it does.
type Key uint16

// Keys.
const (
	KeyUnknown Key = iota
	KeyRune        // A key for a character, which is in KeyEvent.Rune.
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
	KeyMenu // The key for a context menu.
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

// KeyEvent is a key going down, repeating or coming up.
type KeyEvent struct {
	Key         Key     // The key.
	Rune        rune    // Character of a [KeyRune].
	ShiftedRune rune    // Character it has with Shift, where the terminal tells.
	BaseRune    rune    // Character it has in the standard layout, where the terminal tells.
	Text        string  // Text it enters, where the terminal tells.
	Mod         ModMask // Modifier keys that are held.
	Repeat      bool    // Whether it repeats because it is held.
	Release     bool    // Whether it came up.
	Propagation
}

// KeyName returns the pattern of a key, such as "ctrl+k", as the key is written on a keyboard: Ctrl K. That is how a
// key is shown to the user.
func KeyName(pattern string) string {
	var parts []string
	for rest := pattern; rest != ""; {
		// A plus at the start is the key itself.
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

// Matches reports whether k is the key that pattern stands for, such as "ctrl+k", "shift+tab" or "?".
func (k *KeyEvent) Matches(pattern string) bool {
	return keys.Matches(pattern, keys.Key{
		Code: uint16(k.Key), Rune: k.Rune, Shifted: k.ShiftedRune, Base: k.BaseRune, Text: k.Text, Mod: uint8(k.Mod),
	})
}

// String returns the pattern that stands for k.
func (k *KeyEvent) String() string {
	return keys.Format(keys.Key{
		Code: uint16(k.Key), Rune: k.Rune, Shifted: k.ShiftedRune, Text: k.Text, Mod: uint8(k.Mod),
	})
}
