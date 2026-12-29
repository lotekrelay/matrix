package input

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/event"
)

// Text returns the text inserted by k in a text field, or "" if k produces no text.
func Text(k *event.KeyEvent) string {
	if k.Key != event.KeyRune && k.Key != event.KeySpace && k.Key != event.KeyUnknown {
		return ""
	}
	plain := k.Mod&^event.ModShift == 0
	if k.Text != "" {
		// Option and AltGr compose alternate characters, whereas Alt shortcuts leave the base character unchanged.
		composed := k.Mod&(event.ModAlt|event.ModSuper) == event.ModAlt &&
			!strings.EqualFold(k.Text, string(k.Rune)) && k.Text != string(k.ShiftedRune)
		if plain || composed {
			return k.Text
		}
		return ""
	}
	switch {
	case !plain:
	case k.Key == event.KeySpace:
		return " "
	case k.Key != event.KeyRune || k.Rune == 0 || unicode.IsControl(k.Rune):
	case !k.Mod.Has(event.ModShift):
		return string(k.Rune)
	case k.ShiftedRune != 0:
		return string(k.ShiftedRune)
	default:
		return string(unicode.ToUpper(k.Rune))
	}
	return ""
}

func key(k event.Key, mod event.ModMask) *event.KeyEvent {
	return &event.KeyEvent{Key: k, Mod: mod}
}

func char(r rune, mod event.ModMask) *event.KeyEvent {
	return &event.KeyEvent{Key: event.KeyRune, Rune: r, Mod: mod}
}

func space(mod event.ModMask) *event.KeyEvent {
	return &event.KeyEvent{Key: event.KeySpace, Rune: ' ', Mod: mod}
}

// parseTyped parses a single control byte or UTF-8 rune outside an escape sequence.
func parseTyped(b []byte, mod event.ModMask) (any, int) {
	c := b[0]
	switch {
	case c == '\n':
		return LineFeed{Key: char('j', mod|event.ModCtrl)}, 1
	case c < 0x20 || c == 0x7f:
		return controlKey(c, mod), 1
	case !utf8.FullRune(b):
		return nil, 0
	}
	r, n := utf8.DecodeRune(b)
	switch {
	case r == ' ':
		return space(mod), n
	case unicode.IsControl(r):
		return key(event.KeyUnknown, mod), n
	}
	return char(r, mod), n
}

// controlKey maps an ASCII control byte or DEL to its key event.
func controlKey(c byte, mod event.ModMask) *event.KeyEvent {
	switch c {
	case 0:
		return space(mod | event.ModCtrl)
	case '\r':
		return key(event.KeyEnter, mod)
	case '\t':
		return key(event.KeyTab, mod)
	case '\b', 0x7f:
		return key(event.KeyBackspace, mod)
	case esc:
		return key(event.KeyEscape, mod)
	case 0x1c, 0x1d, 0x1e, 0x1f:
		return char(rune(c)+0x40, mod|event.ModCtrl)
	}
	return char(rune(c)+0x60, mod|event.ModCtrl)
}

// finalKeys maps CSI and SS3 final bytes to key constants.
// 'E' is the keypad center (Begin) key, which maps to KeyUnknown.
var finalKeys = map[byte]event.Key{
	'A': event.KeyUp, 'B': event.KeyDown, 'C': event.KeyRight, 'D': event.KeyLeft,
	'H': event.KeyHome, 'F': event.KeyEnd,
	'P': event.KeyF1, 'Q': event.KeyF2, 'R': event.KeyF3, 'S': event.KeyF4,
	'E': event.KeyUnknown,
}

// finalKey decodes a CSI or SS3 final byte.
// rxvt sends lowercase 'a'-'d' for arrow keys with the lower modifier applied.
func finalKey(c byte, mod, lower event.ModMask) *event.KeyEvent {
	if c >= 'a' && c <= 'd' {
		c -= 'a' - 'A'
		mod |= lower
	}
	if k, ok := finalKeys[c]; ok {
		return key(k, mod)
	}
	return nil
}

// ss3Key decodes an SS3 final byte, covering keypad keys in addition to finalKey.
func ss3Key(c byte, mod event.ModMask) *event.KeyEvent {
	switch {
	case c == 'M':
		return key(event.KeyEnter, mod)
	case c == 'I':
		return key(event.KeyTab, mod)
	case c == 'X':
		return char('=', mod)
	case c >= 'j' && c <= 'y':
		return char(rune("*+,-./0123456789"[c-'j']), mod)
	}
	return finalKey(c, mod, event.ModCtrl)
}

// xtermMods decodes an xterm modifier parameter (1 + modifier bitmask).
func xtermMods(param int) event.ModMask {
	if param <= 1 {
		return 0
	}
	var mod event.ModMask
	for i, m := range [...]event.ModMask{event.ModShift, event.ModAlt, event.ModCtrl, event.ModSuper} {
		if (param-1)&(1<<i) != 0 {
			mod |= m
		}
	}
	return mod
}

// keyState holds the decoded "modifiers:event" sub-parameters of a key sequence.
type keyState struct {
	mod             event.ModMask
	repeat, release bool
}

func parseKeyState(param string) (s keyState, ok bool) {
	mods, rest, _ := strings.Cut(param, ":")
	kind, _, _ := strings.Cut(rest, ":")
	m, ok1 := number(mods)
	k, ok2 := number(kind)
	return keyState{mod: xtermMods(m), repeat: k == 2, release: k == 3}, ok1 && ok2
}

// parseCSIKey decodes a CSI key sequence, returning nil if unrecognized.
func parseCSIKey(params string, final byte) any {
	parts := strings.Split(params, ";")
	var nums [3]int
	for i, part := range parts[:min(len(parts), len(nums))] {
		first, _, _ := strings.Cut(part, ":")
		v, ok := number(first)
		if !ok {
			return nil
		}
		nums[i] = v
	}
	var state keyState
	if len(parts) > 1 {
		var ok bool
		if state, ok = parseKeyState(parts[1]); !ok {
			return nil
		}
	}

	var k *event.KeyEvent
	switch {
	case final == 'Z':
		k = key(event.KeyBackTab, state.mod|event.ModShift)
	case final == '~' && nums[0] == 27 && len(parts) == 3:
		k = codeKey(nums[2], state.mod) // xterm modifyOtherKeys format.
	case strings.IndexByte("~^$@", final) >= 0:
		k = tildeKey(nums[0], state.mod|rxvtMods[final])
	case final == 'R' && nums[0] > 1:
		// Invalid cursor position report; ignore instead of misreading as F3.
	default:
		k = finalKey(final, state.mod, event.ModShift)
	}
	if k == nil {
		return nil
	}
	k.Repeat, k.Release = state.repeat, state.release
	return k
}

// rxvtMods maps rxvt's non-tilde terminator bytes to modifier masks.
var rxvtMods = map[byte]event.ModMask{
	'^': event.ModCtrl,
	'$': event.ModShift,
	'@': event.ModCtrl | event.ModShift,
}

// tildeKeys maps numeric CSI tilde parameters to key constants.
var tildeKeys = map[int]event.Key{
	1: event.KeyHome, 2: event.KeyInsert, 3: event.KeyDelete, 4: event.KeyEnd,
	5: event.KeyPageUp, 6: event.KeyPageDown, 7: event.KeyHome, 8: event.KeyEnd,
	11: event.KeyF1, 12: event.KeyF2, 13: event.KeyF3, 14: event.KeyF4, 15: event.KeyF5,
	17: event.KeyF6, 18: event.KeyF7, 19: event.KeyF8, 20: event.KeyF9, 21: event.KeyF10,
	23: event.KeyF11, 24: event.KeyF12, 25: event.KeyF13, 26: event.KeyF14, 28: event.KeyF15,
	29: event.KeyMenu, // VT220 F16; PC keyboards use this code for Menu.
	31: event.KeyF17, 32: event.KeyF18, 33: event.KeyF19, 34: event.KeyF20,
	kittyKeypadBegin: event.KeyUnknown,
}

func tildeKey(n int, mod event.ModMask) *event.KeyEvent {
	if k, ok := tildeKeys[n]; ok {
		return key(k, mod)
	}
	return nil
}

// parseKittyKey decodes Kitty keyboard protocol parameters ("code:shifted:base;modifiers:event;text").
func parseKittyKey(params string) any {
	parts := strings.Split(params, ";")
	codes := strings.Split(parts[0], ":")
	// strconv.Atoi clamps out-of-range values to math.MaxInt, which codeKey maps to KeyUnknown.
	code, err := strconv.Atoi(codes[0])
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return nil
	}
	var state keyState
	if len(parts) > 1 {
		var ok bool
		if state, ok = parseKeyState(parts[1]); !ok {
			return nil
		}
	}
	k := codeKey(code, state.mod)
	k.Repeat, k.Release = state.repeat, state.release
	if len(codes) > 1 {
		k.ShiftedRune = parseRune(codes[1])
	}
	if len(codes) > 2 {
		k.BaseRune = parseRune(codes[2])
	}
	if len(parts) > 2 {
		var text strings.Builder
		for code := range strings.SplitSeq(parts[2], ":") {
			if r := parseRune(code); !unicode.IsControl(r) {
				text.WriteRune(r)
			}
		}
		k.Text = text.String()
	}
	return k
}

// parseRune parses a decimal Unicode code point, returning 0 if empty or invalid.
func parseRune(s string) rune {
	v, err := strconv.ParseInt(s, 10, 32)
	if err != nil || v < 0 || !utf8.ValidRune(rune(v)) {
		return 0
	}
	return rune(v)
}

// Kitty keyboard protocol functional key code points (Unicode Private Use Area).
const (
	kittyEscape      = 57344
	kittyMenu        = 57363
	kittyF1          = 57364
	kittyF24         = 57387
	kittyKeypad0     = 57399
	kittyKeypadBegin = 57427
)

// kittyKeys maps consecutive Kitty functional key codes starting at kittyEscape.
var kittyKeys = [...]event.Key{
	event.KeyEscape, event.KeyEnter, event.KeyTab, event.KeyBackspace, event.KeyInsert, event.KeyDelete,
	event.KeyLeft, event.KeyRight, event.KeyUp, event.KeyDown,
	event.KeyPageUp, event.KeyPageDown, event.KeyHome, event.KeyEnd,
}

// kittyKeypadChars maps consecutive Kitty keypad codes starting at kittyKeypad0; space represents Enter.
const kittyKeypadChars = "0123456789./*-+ =,"

// kittyKeypadKeys maps Kitty keypad navigation keys immediately following kittyKeypadChars.
var kittyKeypadKeys = [...]event.Key{
	event.KeyLeft, event.KeyRight, event.KeyUp, event.KeyDown,
	event.KeyPageUp, event.KeyPageDown, event.KeyHome, event.KeyEnd,
	event.KeyInsert, event.KeyDelete, event.KeyUnknown,
}

// codeKey converts a Unicode or Kitty functional key code point into a KeyEvent.
func codeKey(code int, mod event.ModMask) *event.KeyEvent {
	switch {
	case code == '\t', code == kittyEscape+2:
		if mod.Has(event.ModShift) {
			return key(event.KeyBackTab, mod)
		}
		return key(event.KeyTab, mod)
	case code == '\r':
		return key(event.KeyEnter, mod)
	case code == esc:
		return key(event.KeyEscape, mod)
	case code == ' ':
		return space(mod)
	case code == 0x7f, code == '\b':
		return key(event.KeyBackspace, mod)
	case code >= kittyEscape && code < kittyEscape+len(kittyKeys):
		return key(kittyKeys[code-kittyEscape], mod)
	case code == kittyMenu:
		return key(event.KeyMenu, mod)
	case code >= kittyF1 && code <= kittyF24:
		return key(event.KeyF1+event.Key(code-kittyF1), mod)
	case code >= kittyKeypad0 && code <= kittyKeypadBegin:
		i := code - kittyKeypad0
		if i >= len(kittyKeypadChars) {
			return key(kittyKeypadKeys[i-len(kittyKeypadChars)], mod)
		}
		if kittyKeypadChars[i] == ' ' {
			return key(event.KeyEnter, mod)
		}
		return char(rune(kittyKeypadChars[i]), mod)
	case code < 0 || code > utf8.MaxRune || !utf8.ValidRune(rune(code)):
		return key(event.KeyUnknown, mod)
	case unicode.IsControl(rune(code)) || code >= 0xe000 && code <= 0xf8ff:
		return key(event.KeyUnknown, mod)
	}
	return char(rune(code), mod)
}
