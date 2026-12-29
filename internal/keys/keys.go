// Package keys parses, formats, and matches key binding patterns such as "ctrl+k", "shift+tab", and "?".
package keys

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Modifier bit flags matching event.ModMask values.
const (
	Shift uint8 = 1 << iota
	Alt
	Ctrl
	Super
)

// Key codes matching event.Key values. Function keys F1 through F24 are contiguous.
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

// Key represents a terminal key press with the same fields as event.KeyEvent.
type Key struct {
	Code    uint16 // Key code constant.
	Rune    rune   // Unshifted character when Code is Rune.
	Shifted rune   // Shifted character, or 0 if unknown.
	Base    rune   // Standard US-layout character for non-Latin layouts, or 0.
	Text    string // Committed text entered by the key, or "".
	Mod     uint8  // Bitmask of held modifier keys.
}

// Matches reports whether k matches the key pattern.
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
		// Accept shifted punctuation with or without explicit Shift (e.g. "ctrl+shift+/" and "ctrl+?").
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
	// Fall back to the base Latin key on non-Latin keyboard layouts (e.g. for ctrl+c).
	return Key{Code: Rune, Rune: k.Base, Mod: k.Mod}.chord() == want
}

// Parse parses a key pattern into a normalized [Key].
// It returns false if pattern is invalid. Uppercase letters normalize to lowercase with [Shift].
func Parse(pattern string) (Key, bool) {
	c, ok := parse(pattern)
	if !ok {
		return Key{}, false
	}
	return Key{Code: c.code, Rune: c.char, Mod: c.mod}, true
}

// Format returns the canonical pattern string for k.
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

// chord is the canonical form used to compare key presses and patterns:
// letters are lowercase with Shift explicit, non-character keys keep Shift,
// and shifted non-letter symbols fold Shift into char.
type chord struct {
	mod  uint8
	code uint16
	char rune // Character value when code is Rune.
}

// chord normalizes k into its canonical comparison form.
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

// char resolves the effective character for a Rune key, preferring Text or Shifted
// when no non-Shift modifier is held.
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

// isUpper reports whether r is an uppercase letter that round-trips through lowercase.
func isUpper(r rune) bool {
	lower := unicode.ToLower(r)
	return lower != r && unicode.ToUpper(lower) == r
}

// modifiers lists modifier flags in canonical formatting order.
var modifiers = [...]struct {
	mod  uint8
	name string
}{
	{Ctrl, "ctrl"},
	{Alt, "alt"},
	{Super, "super"},
	{Shift, "shift"},
}

// names maps non-character key codes to their canonical pattern names.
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

// codes maps all accepted key names and aliases to their key codes.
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

// parse parses pattern into a canonical chord. Names are case-insensitive, except
// that a bare uppercase letter implies Shift.
func parse(pattern string) (chord, bool) {
	var c chord
	rest := pattern
	for {
		// A trailing "+" is the key itself rather than a modifier separator.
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

func parseModifier(name string) uint8 {
	for _, m := range modifiers {
		if strings.EqualFold(m.name, name) {
			return m.mod
		}
	}
	return 0
}
