package sim

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind identifies the token type of a terminal output [Sequence].
type Kind uint8

// Sequence kinds produced by [Next].
const (
	Broken  Kind = iota // malformed or truncated escape sequence
	Text                // printable UTF-8 text
	Control             // single C0 or C1 control character
	Escape              // ESC, optional intermediate bytes, and a final byte
	CSI                 // ESC [, parameter/intermediate bytes, and a final byte
	String              // OSC, DCS, APC, PM, or SOS string through its terminator
)

// TabWidth is the default terminal tab-stop width in cells.
const TabWidth = 8

// Sequence is a single parsed token from terminal output.
type Sequence struct {
	Kind  Kind
	Final byte   // final byte for Escape/CSI, or introducer byte after ESC for String
	Body  string // payload between introducer and terminator, or raw text/control bytes
}

// Next parses the leading [Sequence] from s and returns its byte length.
// It returns length 0 when s is empty or contains an incomplete sequence.
func Next(s string) (Sequence, int) {
	if s == "" {
		return Sequence{}, 0
	}
	if s[0] == 0x1b {
		return nextEscape(s)
	}
	if n := controlLen(s); n > 0 {
		return Sequence{Kind: Control, Body: s[:n]}, n
	}
	end := 0
	for end < len(s) && s[end] != 0x1b && controlLen(s[end:]) == 0 {
		if !utf8.FullRuneInString(s[end:]) {
			break
		}
		_, size := utf8.DecodeRuneInString(s[end:])
		end += size
	}
	return Sequence{Kind: Text, Body: s[:end]}, end
}

// controlLen returns the byte length of a leading C0/C1 control character in s, or 0.
func controlLen(s string) int {
	switch {
	case s[0] < ' ', s[0] == 0x7f:
		return 1
	case s[0] == 0xc2 && len(s) > 1 && s[1] >= 0x80 && s[1] < 0xa0: // UTF-8 C1 controls U+0080..U+009F
		return 2
	}
	return 0
}

// nextEscape parses a sequence beginning with ESC (0x1b).
func nextEscape(s string) (Sequence, int) {
	if len(s) < 2 {
		return Sequence{}, 0
	}
	switch s[1] {
	case '[':
		i := 2
		for i < len(s) && s[i] >= 0x20 && s[i] < 0x40 {
			i++
		}
		switch {
		case i == len(s):
			return Sequence{}, 0
		case s[i] < 0x40 || s[i] > 0x7e:
			return Sequence{}, i
		}
		return Sequence{Kind: CSI, Final: s[i], Body: s[2:i]}, i + 1
	case ']', 'P', '_', '^', 'X':
		return nextString(s)
	}
	i := 1
	for i < len(s) && s[i] >= 0x20 && s[i] < 0x30 {
		i++
	}
	switch {
	case i == len(s):
		return Sequence{}, 0
	case s[i] < 0x30 || s[i] > 0x7e:
		return Sequence{}, i
	}
	return Sequence{Kind: Escape, Final: s[i], Body: s[1:i]}, i + 1
}

// nextString parses a control string (OSC, DCS, APC, PM, or SOS) starting at s.
func nextString(s string) (Sequence, int) {
	seq := Sequence{Kind: String, Final: s[1]}
	wrapped := strings.HasPrefix(s, "\x1bPtmux;") // tmux passthrough doubles embedded ESC bytes
	for i := 2; i < len(s); i++ {
		switch {
		case s[i] == 0x07 && s[1] == ']':
			seq.Body = s[2:i]
			return seq, i + 1
		case s[i] != 0x1b:
		case i+1 == len(s):
			return Sequence{}, 0
		case s[i+1] == '\\':
			seq.Body = s[2:i]
			return seq, i + 2
		case wrapped && s[i+1] == 0x1b:
			i++
		default:
			return Sequence{}, i
		}
	}
	return Sequence{}, 0
}

// TitleOf extracts the window title from an OSC 0 or OSC 2 payload.
func TitleOf(body string) (title string, ok bool) {
	code, title, ok := strings.Cut(body, ";")
	return title, ok && (code == "0" || code == "2")
}

// maxParam is the upper bound for parsed CSI numeric parameters.
const maxParam = 65535

// Params holds semicolon-separated CSI numeric parameters, with omitted parameters represented as -1.
type Params []int

// ParamsOf parses a semicolon-separated CSI parameter string into [Params].
func ParamsOf(params string) Params {
	var args Params
	for param := range strings.SplitSeq(params, ";") {
		args = append(args, Number(param, -1))
	}
	return args
}

// At returns parameter i, or def if i is out of range or omitted.
func (p Params) At(i, def int) int {
	if i >= len(p) || p[i] < 0 {
		return def
	}
	return p[i]
}

// Number parses a non-negative decimal CSI parameter clamped to maxParam, returning def if empty or non-numeric.
func Number(param string, def int) int {
	if param == "" || strings.Trim(param, "0123456789") != "" {
		return def
	}
	n, err := strconv.Atoi(param)
	if err != nil {
		return maxParam
	}
	return min(n, maxParam)
}
