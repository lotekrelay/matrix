// Package ansi reads and writes the escape sequences in text that programs write to a terminal: colors, attributes and
// links as a [style.Ink], and everything else only to tell it from what is shown.
package ansi

import (
	"strings"
	"unicode/utf8"
)

// Kind is what a [Token] is.
type Kind uint8

// Kinds of tokens.
const (
	Text    Kind = iota // A run of valid UTF-8 without control characters.
	Invalid             // One byte that is not UTF-8.
	Control             // One C0 or C1 control character, or DEL.
	SGR                 // An escape sequence that sets colors and attributes.
	Link                // An escape sequence that starts or ends a hyperlink.
	Other               // Any other escape sequence, or one cut short.
)

// Token is one piece of a text with escape sequences.
type Token struct {
	Kind   Kind
	Raw    string // The bytes of it.
	Arg    string // The parameters of an SGR, or the URL of a Link, which is empty for the end of one.
	Params string // The key=value parameters of a Link.
}

// IsEscape reports whether t is an escape sequence or a C1 control character.
func (t Token) IsEscape() bool {
	return t.Kind >= SGR || (t.Kind == Control && t.Raw[0] >= utf8.RuneSelf)
}

// Next returns the first token of s, which must not be empty, and what follows it.
func Next(s string) (tok Token, rest string) {
	n := textRun(s)
	if n == 0 {
		tok, n = scanControl(s)
	}
	tok.Raw = s[:n]
	return tok, s[n:]
}

// HasEscape reports whether s has any escape sequence or C1 control character.
func HasEscape(s string) bool {
	for s = s[textRun(s):]; s != ""; s = s[textRun(s):] {
		var tok Token
		tok, s = Next(s)
		if tok.IsEscape() {
			return true
		}
	}
	return false
}

// IsClean reports whether s is valid UTF-8 without control characters other than those in keep.
func IsClean(s, keep string) bool {
	for {
		s = s[textRun(s):]
		if s == "" {
			return true
		}
		if strings.IndexByte(keep, s[0]) < 0 {
			return false
		}
		s = s[1:]
	}
}

// Strip returns s without escape sequences and control characters other than line breaks (\n) and tabs. It is s itself
// if there are none.
func Strip(s string) string {
	if IsClean(s, "\n\t") {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for s != "" {
		var tok Token
		if tok, s = Next(s); tok.isShown() {
			sb.WriteString(tok.Raw)
		}
	}
	return sb.String()
}

// StripLines is [Strip] for each line of s on its own, so that a sequence without an end hides no other line.
func StripLines(s string) string {
	if IsClean(s, "\n\t") {
		return s
	}
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = Strip(lines[i])
	}
	return strings.Join(lines, "\n")
}

// Scrub returns s fit to be put inside of an escape sequence: without escape sequences, control characters, invalid
// UTF-8, and every occurrence of drop. Line breaks and tabs become spaces.
func Scrub(s, drop string) string {
	if IsClean(s, "") && (drop == "" || !strings.Contains(s, drop)) {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for s != "" {
		var tok Token
		tok, s = Next(s)
		switch {
		case tok.Kind == Text && drop != "":
			sb.WriteString(strings.ReplaceAll(tok.Raw, drop, ""))
		case tok.Kind == Text:
			sb.WriteString(tok.Raw)
		case tok.isShown() && tok.Kind == Control:
			sb.WriteByte(' ')
		}
	}
	return sb.String()
}

// isShown reports whether t is part of the text that s is without its escape sequences.
func (t Token) isShown() bool {
	return t.Kind <= Invalid || t.Kind == Control && (t.Raw == "\n" || t.Raw == "\t")
}

// decodeC1 returns the C1 control character that s starts with, encoded as UTF-8 or as a single byte.
func decodeC1(s string) (c1 byte, size int, ok bool) {
	b := s[0]
	if b == 0xc2 && len(s) > 1 && s[1] >= 0x80 && s[1] <= 0x9f {
		return s[1], 2, true
	}
	return b, 1, b >= 0x80 && b <= 0x9f
}

// textRun returns the length of the valid UTF-8 without control characters that s starts with.
func textRun(s string) int {
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if b < 0x20 || b == 0x7f {
				return i
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r <= 0x9f || (r == utf8.RuneError && size == 1) {
			return i
		}
		i += size
	}
	return len(s)
}

// scanControl returns the control character, escape sequence or invalid byte at the start of s, and where it ends.
func scanControl(s string) (Token, int) {
	c, i, kind := s[0], 1, Control
	switch {
	case c == 0x1b:
		kind = Other
		i = skipRange(s, 1, 0x20, 0x2f)
		if i < len(s) && s[i] >= 0x30 && s[i] <= 0x7e {
			if i == 1 {
				c = s[i] + 0x40 // ESC with a byte from @ to _ stands for a C1 control.
			}
			i++
		}
	case c >= utf8.RuneSelf:
		var ok bool
		if c, i, ok = decodeC1(s); !ok {
			kind = Invalid
		}
	}
	switch c {
	case 0x9b:
		return scanCSI(s, i)
	case 0x9d:
		return scanString(s, i, true)
	case 0x90, 0x98, 0x9e, 0x9f:
		return scanString(s, i, false)
	}
	return Token{Kind: kind}, i
}

// skipRange returns the index of the first byte of s from i on that is not in lo to hi.
func skipRange(s string, i int, lo, hi byte) int {
	for i < len(s) && s[i] >= lo && s[i] <= hi {
		i++
	}
	return i
}

func scanCSI(s string, start int) (Token, int) {
	params := skipRange(s, start, 0x30, 0x3f)
	end := skipRange(s, params, 0x20, 0x2f)
	if end == len(s) || s[end] < 0x40 || s[end] > 0x7e {
		return Token{Kind: Other}, end
	}
	if s[end] == 'm' && end == params && !strings.ContainsAny(s[start:end], "<=>?") {
		return Token{Kind: SGR, Arg: s[start:end]}, end + 1
	}
	return Token{Kind: Other}, end + 1
}

// scanString scans the rest of an OSC, or of a DCS, SOS, PM or APC, whose payload begins at start.
func scanString(s string, start int, osc bool) (Token, int) {
	for i := start; i < len(s); {
		b := s[i]
		size := 1
		done := false
		switch {
		case b == 0x07:
			done = osc
		case b == 0x1b:
			if !strings.HasPrefix(s[i:], "\x1b\\") {
				return Token{Kind: Other}, i
			}
			size, done = 2, true
		case b >= utf8.RuneSelf:
			c1, n, ok := decodeC1(s[i:])
			if !ok {
				_, n = utf8.DecodeRuneInString(s[i:])
			}
			size, done = n, ok && c1 == 0x9c
		}
		if done {
			if link, ok := strings.CutPrefix(s[start:i], "8;"); ok && osc {
				params, url, ok := strings.Cut(link, ";")
				if ok && IsClean(link, "") {
					return Token{Kind: Link, Arg: url, Params: params}, i + size
				}
			}
			return Token{Kind: Other}, i + size
		}
		i += size
	}
	return Token{Kind: Other}, len(s)
}
