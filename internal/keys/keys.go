// Package keys has the patterns that keys are written in, such as "ctrl+k", "shift+tab" or "?".
package keys

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Modifier keys, with the values that package event has for them.
const (
	Shift uint8 = 1 << iota
	Alt
	Ctrl
	Super
)

// Keys, with the values that package event has for them. Those between F1 and F24 follow each other.
const (
	Unknown uint16 = iota
	Rune
	Enter
	Tab
	BackTab
	Backspace
	Escape
	Space
	Up
	Down
	Left
	Right
	Home
	End
	PageUp
	PageDown
	Insert
	Delete
	Menu
	F1
	F24 = F1 + 23
)

// Key is a key as a terminal reports it. Its fields are those of a key event.
type Key struct {
	Code    uint16 // One of the keys above.
	Rune    rune   // Character of a Rune.
	Shifted rune   // Character it has with Shift, or 0.
	Base    rune   // Character it has in the standard layout, or 0.
	Text    string // Text it enters, or "".
	Mod     uint8  // Modifier keys that are held.
}

// Matches reports whether k is the key that pattern stands for.
func Matches(pattern string, k Key) bool {
	want, ok := parse(pattern)
	if !ok {
		return false
	}
	if k.chord() == want {
		return true
	}
	if k.Code != Rune {
		return false
	}
	if k.Mod&Shift != 0 {
		// Shift and another key can be told by either character of that key: ctrl+shift+/ is ctrl+? too.
		if want == (chord{mod: k.Mod, code: Rune, char: k.Rune}) {
			return true
		}
		if k.Shifted != 0 && want == (chord{mod: k.Mod &^ Shift, code: Rune, char: k.Shifted}) {
			return true
		}
	}
	if k.Base == 0 || k.Rune < utf8.RuneSelf {
		return false
	}
	// A layout without Latin letters has no key for ctrl+c other than the one in its place.
	return Key{Code: Rune, Rune: k.Base, Mod: k.Mod}.chord() == want
}

// Parse returns the key that pattern stands for, with the modifiers that it names and no more, or false if it is not a
// pattern. A letter that is typed with Shift comes in lower case with that modifier.
func Parse(pattern string) (Key, bool) {
	c, ok := parse(pattern)
	if !ok {
		return Key{}, false
	}
	return Key{Code: c.code, Rune: c.char, Mod: c.mod}, true
}

// Format returns the pattern that stands for k.
func Format(k Key) string {
	c := k.chord()
	var sb strings.Builder
	for _, m := range modifiers {
		if c.mod&m.mod != 0 {
			sb.WriteString(m.name)
			sb.WriteByte('+')
		}
	}
	name, ok := names[c.code]
	switch {
	case ok:
		sb.WriteString(name)
	case c.code == Rune && c.char != 0:
		sb.WriteRune(c.char)
	default:
		sb.WriteString("unknown")
	}
	return sb.String()
}

// chord is a key with modifiers in the one form that patterns are compared in: Shift goes with letters, always in lower
// case, and with keys that have no character, but not with a character that it takes Shift to type.
type chord struct {
	mod  uint8
	code uint16
	char rune // Of a Rune.
}

// chord returns what k is without regard to how the terminal reported it.
func (k Key) chord() chord {
	c := chord{mod: k.Mod, code: k.Code}
	switch {
	case k.Code == BackTab:
		c.code = Tab
		c.mod |= Shift
	case k.Code == Rune && k.Rune == ' ':
		c.code = Space
	case k.Code == Rune:
		c.char = k.char()
		switch {
		case isUpper(c.char):
			c.char = unicode.ToLower(c.char)
			c.mod |= Shift
		case c.mod == Shift && !unicode.IsLower(c.char):
			c.mod = 0
		}
	}
	return c
}

// char returns the character that k stands for. Without other modifiers that is the one it types.
func (k Key) char() rune {
	if k.Mod&^Shift != 0 {
		return k.Rune
	}
	if r, n := utf8.DecodeRuneInString(k.Text); n > 0 && n == len(k.Text) {
		return r
	}
	switch {
	case k.Mod&Shift == 0:
		return k.Rune
	case k.Shifted != 0:
		return k.Shifted
	}
	return unicode.ToUpper(k.Rune)
}

// isUpper reports whether r is the upper case of a letter that leads back to it.
func isUpper(r rune) bool {
	lower := unicode.ToLower(r)
	return lower != r && unicode.ToUpper(lower) == r
}

// modifiers are the modifier keys in the order that a pattern has them.
var modifiers = [...]struct {
	mod  uint8
	name string
}{
	{Ctrl, "ctrl"},
	{Alt, "alt"},
	{Super, "super"},
	{Shift, "shift"},
}

// names are the names of the keys that have no character.
var names = func() map[uint16]string {
	names := map[uint16]string{
		Enter:     "enter",
		Tab:       "tab",
		Backspace: "backspace",
		Escape:    "esc",
		Space:     "space",
		Up:        "up",
		Down:      "down",
		Left:      "left",
		Right:     "right",
		Home:      "home",
		End:       "end",
		PageUp:    "pgup",
		PageDown:  "pgdown",
		Insert:    "insert",
		Delete:    "delete",
		Menu:      "menu",
	}
	for code := F1; code <= F24; code++ {
		names[code] = "f" + strconv.Itoa(int(code-F1)+1)
	}
	return names
}()

// codes are the keys that a pattern can name, by all of their names.
var codes = func() map[string]uint16 {
	codes := map[string]uint16{
		"escape":   Escape,
		"return":   Enter,
		"pageup":   PageUp,
		"pgdn":     PageDown,
		"pagedown": PageDown,
		"del":      Delete,
		"ins":      Insert,
		"backtab":  BackTab,
	}
	for code, name := range names {
		codes[name] = code
	}
	return codes
}()

// parse reads a pattern. Case does not count, except that an upper case letter by itself is one typed with Shift.
func parse(pattern string) (chord, bool) {
	var c chord
	rest := pattern
	for {
		// A plus sign at the end is the key.
		name, after, found := strings.Cut(rest, "+")
		if !found || name == "" || after == "" {
			break
		}
		mod := parseModifier(strings.TrimSpace(name))
		if mod == 0 {
			return chord{}, false
		}
		c.mod |= mod
		rest = after
	}
	if rest == " " {
		c.code = Space
		return c, true
	}
	rest = strings.TrimSpace(rest)
	if r, n := utf8.DecodeRuneInString(rest); n > 0 && n == len(rest) {
		if isUpper(r) {
			r = unicode.ToLower(r)
			if c.mod == 0 {
				c.mod = Shift
			}
		}
		c.code, c.char = Rune, r
		return c, true
	}
	code, ok := codes[strings.ToLower(rest)]
	if code == BackTab {
		code = Tab
		c.mod |= Shift
	}
	c.code = code
	return c, ok
}

// parseModifier returns the modifier key with a name, or 0.
func parseModifier(name string) uint8 {
	for _, m := range modifiers {
		if strings.EqualFold(m.name, name) {
			return m.mod
		}
	}
	return 0
}
