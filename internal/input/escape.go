package input

import (
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/event"
)

const esc = 0x1b

// maxSS3Digits is the maximum number of modifier digits allowed in an SS3 sequence.
const maxSS3Digits = 3

// Each parse function expects b to begin with the sequence prefix it handles.
// It returns the decoded message (or nil to ignore) and the number of bytes consumed (0 if more bytes are needed).
// When flush is true, no more bytes will follow, so ambiguous prefixes are resolved as key events.

// startsReply reports whether b is an ambiguous escape prefix that can also start a terminal reply.
func startsReply(b []byte) bool {
	switch len(b) {
	case 1:
		return b[0] == esc
	case 2:
		return b[0] == esc && (b[1] == '[' || b[1] == ']' || b[1] == 'P' || b[1] == '_')
	}
	return false
}

// ambiguous reports whether b is valid as a standalone key event and also as the prefix of a longer sequence.
func ambiguous(b []byte) bool {
	if len(b) == 0 || b[0] != esc {
		return false
	}
	switch len(b) {
	case 1:
		return true
	case 2:
		return strings.IndexByte("[O]P_\x1b", b[1]) >= 0
	}
	switch b[1] {
	case '[':
		return b[2] == '[' && len(b) == 3 || b[2] == 'M' && len(b) < 6
	case 'O':
		return len(b)-2 <= maxSS3Digits && allDigits(b[2:])
	case esc:
		return (b[2] == '[' || b[2] == 'O') && ambiguous(b[1:])
	}
	return false
}

func allDigits(b []byte) bool {
	for _, c := range b {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// altKey returns an Alt-modified key event for a 2-byte ESC+char pair that did not form an escape sequence.
func altKey(c byte) (any, int) {
	return char(rune(c), event.ModAlt), 2
}

// parseEscape parses an escape-prefixed sequence.
// A top-row CSI R reply is interpreted as a cursor position only when wantCursor is true.
func parseEscape(b []byte, flush, wantCursor bool) (any, int) {
	if len(b) == 1 {
		if flush {
			return key(event.KeyEscape, 0), 1
		}
		return nil, 0
	}
	switch b[1] {
	case '[', ']', 'P', '_':
		if len(b) == 2 {
			if flush {
				return altKey(b[1])
			}
			return nil, 0
		}
		switch b[1] {
		case '[':
			return parseCSI(b, flush, wantCursor)
		case ']':
			return parseOSC(b)
		}
		return parseString(b)
	case 'O':
		return parseSS3(b, flush)
	case esc:
		return parseTwoEscapes(b, flush)
	}
	msg, n := parseTyped(b[1:], event.ModAlt)
	if n == 0 {
		return nil, 0
	}
	return msg, 1 + n
}

// parseTwoEscapes parses a double-ESC prefix as either an Alt-modified escape sequence or a literal Escape key.
func parseTwoEscapes(b []byte, flush bool) (any, int) {
	if len(b) == 2 && !flush {
		return nil, 0
	}
	if len(b) > 2 && (b[2] == '[' || b[2] == 'O') {
		msg, n := parseEscape(b[1:], false, false)
		if n == 0 && !flush {
			return nil, 0
		}
		if k, ok := msg.(*event.KeyEvent); ok {
			k.Mod |= event.ModAlt
			return k, 1 + n
		}
	}
	return key(event.KeyEscape, 0), 1
}

func parseCSI(b []byte, flush, wantCursor bool) (any, int) {
	switch b[2] {
	case '[':
		// Linux console sends F1-F5 as CSI [ A through CSI [ E.
		if len(b) == 3 {
			if flush {
				return altKey('[')
			}
			return nil, 0
		}
		if b[3] >= 'A' && b[3] <= 'E' {
			return key(event.KeyF1+event.Key(b[3]-'A'), 0), 4
		}
	case 'M':
		if len(b) < 6 {
			if flush {
				return altKey('[')
			}
			return nil, 0
		}
		if b[3] >= 32 && b[4] > 32 && b[5] > 32 {
			return x10Mouse(int(b[3])-32, int(b[4])-33, int(b[5])-33), 6
		}
	}
	for i := 2; i < len(b); i++ {
		c := b[i]
		switch {
		case c >= 0x40 && c <= 0x7e:
			return parseControl(string(b[2:i]), c, wantCursor), i + 1
		case c < 0x20 || c >= 0x7f:
			if i == 2 {
				return altKey('[')
			}
			return nil, i
		case c == '$' && i > 2 && allDigits(b[2:i]):
			// rxvt terminates shifted keys with '$', which is outside the standard CSI final-byte range.
			return parseCSIKey(string(b[2:i]), '$'), i + 1
		case i > maxCSI:
			return overflow{skipCSI}, i
		}
	}
	return nil, 0
}

// parseControl decodes a CSI sequence from its parameter string and final byte.
func parseControl(params string, final byte, wantCursor bool) any {
	private, body := byte(0), params
	if params != "" && strings.IndexByte("<=>?", params[0]) >= 0 {
		private, body = params[0], params[1:]
	}
	switch private {
	case '<':
		if final == 'M' || final == 'm' {
			return parseSGRMouse(body, final == 'm')
		}
		return nil
	case '?':
		return parsePrivateReply(body, final)
	case 0:
	default:
		// Ignore private-prefix replies to queries this parser did not issue.
		return nil
	}
	switch final {
	case '~':
		if params == "200" {
			return pasteStart{}
		}
	case 'I', 'O':
		if params == "" {
			return WindowFocus{Focused: final == 'I'}
		}
	case 't':
		if size, ok := strings.CutPrefix(params, "6;"); ok {
			return parseCellSize(size)
		}
	case 'u':
		return parseKittyKey(params)
	case 'R':
		// Modified F3 uses modifier values 2-16, which collide with CSI 1;<col>R cursor reports on the top row.
		if pos, ok := parseCursor(params); ok && (pos.Y > 0 || pos.X == 0 || pos.X >= 16 || wantCursor) {
			return pos
		}
	}
	return parseCSIKey(params, final)
}

func parseSS3(b []byte, flush bool) (any, int) {
	i := 2
	for i < len(b) && b[i] >= '0' && b[i] <= '9' && i-2 < maxSS3Digits {
		i++
	}
	if i == len(b) && !flush {
		return nil, 0
	}
	if i == len(b) || b[i] < 0x20 || b[i] >= 0x7f || b[i] >= '0' && b[i] <= '9' {
		return altKey('O')
	}
	mod, _ := number(string(b[2:i]))
	if k := ss3Key(b[i], xtermMods(mod)); k != nil {
		return k, i + 1
	}
	return nil, i + 1
}

// number parses a decimal CSI parameter, defaulting an empty string to 0.
func number(s string) (int, bool) {
	if s == "" {
		return 0, true
	}
	v, err := strconv.Atoi(s)
	return v, err == nil
}

// numbers parses exactly n semicolon-separated decimal parameters from s.
func numbers(s string, n int) ([]int, bool) {
	parts := strings.Split(s, ";")
	if len(parts) != n {
		return nil, false
	}
	out := make([]int, n)
	for i, part := range parts {
		v, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		out[i] = v
	}
	return out, true
}
