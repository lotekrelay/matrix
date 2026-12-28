package input

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/event"
)

// Text returns the text that k enters in a text field, or "" if it enters none.
func Text(k *event.KeyEvent) string {
	if k.Key != event.KeyRune && k.Key != event.KeySpace && k.Key != event.KeyUnknown {
		return ""
	}
	plain := k.Mod&^event.ModShift == 0
	if k.Text != "" {
		// Option and AltGr reach further characters of a key. The Alt of a shortcut leaves its text as it is.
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

// parseTyped parses a byte or a character that is no part of a sequence.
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

// controlKey returns the key that sends the control character c.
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

// finalKeys are the keys told by the final byte of an SS3 or a CSI sequence. E is the middle key of the keypad, which
// has no name of its own.
var finalKeys = map[byte]event.Key{
	'A': event.KeyUp, 'B': event.KeyDown, 'C': event.KeyRight, 'D': event.KeyLeft,
	'H': event.KeyHome, 'F': event.KeyEnd,
	'P': event.KeyF1, 'Q': event.KeyF2, 'R': event.KeyF3, 'S': event.KeyF4,
	'E': event.KeyUnknown,
}

// finalKey returns the key told by the final byte c, or nil. rxvt sends arrows in lower case where they have the
// modifier lower.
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

// ss3Key returns the key told by the final byte of an SS3 sequence, or nil. Beside those of finalKey these are the keys
// of the keypad.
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

// xtermMods returns the modifiers of a parameter, which is one more than the sum of their bits.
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

// keyState is the "modifiers:event" parameter of a key.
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

// parseCSIKey returns the key that a control sequence stands for, or nil.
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
		k = codeKey(nums[2], state.mod) // The form of modifyOtherKeys.
	case strings.IndexByte("~^$@", final) >= 0:
		k = tildeKey(nums[0], state.mod|rxvtMods[final])
	case final == 'R' && nums[0] > 1:
		// A cursor position that is not valid.
	default:
		k = finalKey(final, state.mod, event.ModShift)
	}
	if k == nil {
		return nil
	}
	k.Repeat, k.Release = state.repeat, state.release
	return k
}

// rxvtMods are the modifiers that rxvt tells by what a key ends with in place of a tilde.
var rxvtMods = map[byte]event.ModMask{
	'^': event.ModCtrl,
	'$': event.ModShift,
	'@': event.ModCtrl | event.ModShift,
}

// tildeKeys are the keys told by a number ahead of a tilde.
var tildeKeys = map[int]event.Key{
	1: event.KeyHome, 2: event.KeyInsert, 3: event.KeyDelete, 4: event.KeyEnd,
	5: event.KeyPageUp, 6: event.KeyPageDown, 7: event.KeyHome, 8: event.KeyEnd,
	11: event.KeyF1, 12: event.KeyF2, 13: event.KeyF3, 14: event.KeyF4, 15: event.KeyF5,
	17: event.KeyF6, 18: event.KeyF7, 19: event.KeyF8, 20: event.KeyF9, 21: event.KeyF10,
	23: event.KeyF11, 24: event.KeyF12, 25: event.KeyF13, 26: event.KeyF14, 28: event.KeyF15,
	29: event.KeyMenu, // F16 on a VT220, but keyboards of today have the menu key.
	31: event.KeyF17, 32: event.KeyF18, 33: event.KeyF19, 34: event.KeyF20,
	kittyKeypadBegin: event.KeyUnknown,
}

func tildeKey(n int, mod event.ModMask) *event.KeyEvent {
	if k, ok := tildeKeys[n]; ok {
		return key(k, mod)
	}
	return nil
}

// parseKittyKey parses the parameters of a key in the Kitty keyboard protocol, which are
// "code:shifted:base;modifiers:event;text".
func parseKittyKey(params string) any {
	parts := strings.Split(params, ";")
	codes := strings.Split(parts[0], ":")
	// A code that is too large for an int becomes the largest one, which is no character either.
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

// parseRune reads a character from its number. It is 0 if there is none.
func parseRune(s string) rune {
	v, err := strconv.ParseInt(s, 10, 32)
	if err != nil || v < 0 || !utf8.ValidRune(rune(v)) {
		return 0
	}
	return rune(v)
}

// Numbers that the Kitty keyboard protocol has for keys without a character.
const (
	kittyEscape      = 57344
	kittyMenu        = 57363
	kittyF1          = 57364
	kittyF24         = 57387
	kittyKeypad0     = 57399
	kittyKeypadBegin = 57427
)

// kittyKeys are the keys from kittyEscape on.
var kittyKeys = [...]event.Key{
	event.KeyEscape, event.KeyEnter, event.KeyTab, event.KeyBackspace, event.KeyInsert, event.KeyDelete,
	event.KeyLeft, event.KeyRight, event.KeyUp, event.KeyDown,
	event.KeyPageUp, event.KeyPageDown, event.KeyHome, event.KeyEnd,
}

// kittyKeypadChars are the keys of the keypad with a character, from kittyKeypad0 on. A blank is Enter.
const kittyKeypadChars = "0123456789./*-+ =,"

// kittyKeypadKeys are the keys of the keypad behind those.
var kittyKeypadKeys = [...]event.Key{
	event.KeyLeft, event.KeyRight, event.KeyUp, event.KeyDown,
	event.KeyPageUp, event.KeyPageDown, event.KeyHome, event.KeyEnd,
	event.KeyInsert, event.KeyDelete, event.KeyUnknown,
}

// codeKey returns the key with the given number, which is that of its character if it has one.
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
