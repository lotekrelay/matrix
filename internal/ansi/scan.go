// Package ansi scans, strips, and emits ANSI terminal escape sequences.
// It decodes SGR styling and OSC 8 hyperlinks into [style.Ink] values and
// recognizes other escape sequences so callers can separate them from visible text.
package ansi

import (
	"strings"
	"unicode/utf8"
)

// Kind classifies a [Token] returned by [Next].
type Kind uint8

// Token kinds produced by [Next].
const (
	Text    Kind = iota // Valid UTF-8 run without control characters.
	Invalid             // Single invalid UTF-8 byte.
	Control             // Single C0/C1 control character or DEL.
	SGR                 // SGR escape sequence setting colors or text attributes.
	Link                // OSC 8 escape sequence starting or ending a hyperlink.
	Other               // Any other or truncated escape sequence.
)

// Token represents one scanned unit of terminal text.
type Token struct {
	Kind   Kind
	Raw    string // Raw bytes of the token in the input string.
	Arg    string // SGR parameter string, or OSC 8 URL (empty when closing a link).
	Params string // OSC 8 key=value parameters for a Link token.
}

// IsEscape reports whether t is an escape sequence or a C1 control character.
func (t Token) IsEscape() bool {
	return t.Kind >= SGR || (t.Kind == Control && t.Raw[0] >= utf8.RuneSelf)
}

// Next scans and returns the leading [Token] from a non-empty string s along
// with the remaining suffix.
func Next(s string) (tok Token, rest string) {
	n := textRun(s)
	if n == 0 {
		tok, n = scanControl(s)
	}
	tok.Raw = s[:n]
	return tok, s[n:]
}

// HasEscape reports whether s contains any escape sequence or C1 control character.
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

// IsClean reports whether s is valid UTF-8 with no control characters other than
// the bytes in keep.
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

// Strip removes escape sequences and control characters other than '\n' and '\t'
// from s. It returns s unchanged if nothing needs to be removed.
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

// StripLines applies [Strip] to each newline-separated line independently so
// an unterminated escape sequence cannot swallow subsequent lines.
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

// Scrub sanitizes s for safe embedding inside an escape sequence by removing
// escape sequences, control characters, invalid UTF-8, and all occurrences of
// drop. Line breaks and tabs are replaced with spaces.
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

// isShown reports whether t is preserved by [Strip] and [Runs].
func (t Token) isShown() bool {
	return t.Kind <= Invalid || t.Kind == Control && (t.Raw == "\n" || t.Raw == "\t")
}

// decodeC1 decodes a leading C1 control character (0x80-0x9F) encoded either as
// UTF-8 or as a raw single byte.
func decodeC1(s string) (c1 byte, size int, ok bool) {
	b := s[0]
	if b == 0xc2 && len(s) > 1 && s[1] >= 0x80 && s[1] <= 0x9f {
		return s[1], 2, true
	}
	return b, 1, b >= 0x80 && b <= 0x9f
}

// textRun returns the byte length of the leading valid UTF-8 prefix of s that
// contains no control characters.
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

// scanControl scans a leading control character, escape sequence, or invalid
// byte from s and returns the token and its byte length.
func scanControl(s string) (Token, int) {
	c, i, kind := s[0], 1, Control
	switch {
	case c == 0x1b:
		kind = Other
		i = skipRange(s, 1, 0x20, 0x2f)
		if i < len(s) && s[i] >= 0x30 && s[i] <= 0x7e {
			if i == 1 {
				c = s[i] + 0x40 // Map ESC + '@'..'_' to its corresponding C1 control byte.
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

// skipRange advances i past consecutive bytes in the inclusive range [lo, hi].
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

// scanString scans the payload and terminator of an OSC, DCS, SOS, PM, or APC
// control string starting at start.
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
