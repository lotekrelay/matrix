package sim

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind is what a piece of terminal output is.
type Kind uint8

const (
	Broken  Kind = iota // An escape sequence that was broken off.
	Text                // Characters to print.
	Control             // A single control character.
	Escape              // ESC, any intermediate bytes, and a final byte.
	CSI                 // ESC [, parameters, and a final byte.
	String              // OSC, DCS, APC, PM or SOS, up to its terminator.
)

// TabWidth is the number of cells from one tab stop of a terminal to the next.
const TabWidth = 8

// Sequence is the smallest piece of output that a terminal acts on.
type Sequence struct {
	Kind  Kind
	Final byte   // The final byte, or the one after ESC that tells the kind of a String.
	Body  string // What is between the introducer and the end, or the text itself.
}

// Next returns the first sequence of s and its length. The length is 0 if s ends before the sequence does.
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

// controlLen returns the length of the control character that s starts with, or 0.
func controlLen(s string) int {
	switch {
	case s[0] < ' ', s[0] == 0x7f:
		return 1
	case s[0] == 0xc2 && len(s) > 1 && s[1] >= 0x80 && s[1] < 0xa0: // U+0080 to U+009F.
		return 2
	}
	return 0
}

// nextEscape is [Next] for an s that starts with ESC.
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

// nextString is [Next] for an s that starts with the introducer of a String.
func nextString(s string) (Sequence, int) {
	seq := Sequence{Kind: String, Final: s[1]}
	wrapped := strings.HasPrefix(s, "\x1bPtmux;") // Every ESC in it is doubled.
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

// TitleOf returns the title that the OSC sequence body sets, if it sets one.
func TitleOf(body string) (title string, ok bool) {
	code, title, ok := strings.Cut(body, ";")
	return title, ok && (code == "0" || code == "2")
}

// maxParam is the largest parameter of a control sequence.
const maxParam = 65535

// Params are the numbers of a control sequence. One that is left out is -1.
type Params []int

func ParamsOf(params string) Params {
	var args Params
	for param := range strings.SplitSeq(params, ";") {
		args = append(args, Number(param, -1))
	}
	return args
}

// At returns parameter i, or def if it is left out.
func (p Params) At(i, def int) int {
	if i >= len(p) || p[i] < 0 {
		return def
	}
	return p[i]
}

// Number reads a parameter, which is def if it is left out or not a number.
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
