package syntax

import (
	"strings"
	"unicode/utf8"
)

func scanBlockComment(line string, i int, nested bool, depth *int) (int, bool) {
	n := len(line)
	for i < n {
		if nested && i+1 < n && line[i] == '/' && line[i+1] == '*' {
			*depth++
			i += 2
			continue
		}
		if i+1 < n && line[i] == '*' && line[i+1] == '/' {
			i += 2
			*depth--
			if *depth <= 0 {
				*depth = 0
				return i, true
			}
			continue
		}
		i++
	}
	return i, false
}

func scanBacktick(line string, i int, allowEscape bool) (int, bool) {
	if !allowEscape {
		if idx := strings.IndexByte(line[i:], '`'); idx >= 0 {
			return i + idx + 1, true
		}
		return len(line), false
	}
	n := len(line)
	for i < n {
		if line[i] == '\\' && i+1 < n {
			i += 2
			continue
		}
		if line[i] == '`' {
			return i + 1, true
		}
		i++
	}
	return n, false
}

// scanTemplateSegment scans inside a JS/TS template literal starting at bodyStart.
// It returns the next index and stop kind: '`' (closed), '$' (started "${"), or 0 (EOL).
func scanTemplateSegment(line string, bodyStart int) (end int, stop byte) {
	n := len(line)
	for i := bodyStart; i < n; {
		if line[i] == '\\' {
			if i+1 < n {
				i += 2
			} else {
				i++
			}
			continue
		}
		if line[i] == '`' {
			return i + 1, '`'
		}
		if line[i] == '$' && i+1 < n && line[i+1] == '{' {
			return i, '$'
		}
		i++
	}
	return n, 0
}

func scanTripleQuote(line string, i int, quote byte, allowEscape bool) (int, bool) {
	n := len(line)
	for i < n {
		if allowEscape && line[i] == '\\' && i+1 < n {
			i += 2
			continue
		}
		if i+2 < n && line[i] == quote && line[i+1] == quote && line[i+2] == quote {
			return i + 3, true
		}
		i++
	}
	return i, false
}

func matchRustRawStringStart(line string, i int) (bodyStart, hashes int, ok bool) {
	if i > 0 && isIdentPart(line[i-1]) {
		return 0, 0, false
	}
	n := len(line)
	j := i
	if j < n && (line[j] == 'b' || line[j] == 'c') {
		j++
	}
	if j >= n || line[j] != 'r' {
		return 0, 0, false
	}
	j++
	hStart := j
	for j < n && line[j] == '#' {
		j++
	}
	if j >= n || line[j] != '"' {
		return 0, 0, false
	}
	return j + 1, j - hStart, true
}

func scanRustRawStringBody(line string, i, hashes int) (int, bool) {
	n := len(line)
	for i < n {
		if line[i] == '"' {
			if i+1+hashes <= n {
				matched := true
				for k := 0; k < hashes; k++ {
					if line[i+1+k] != '#' {
						matched = false
						break
					}
				}
				if matched {
					return i + 1 + hashes, true
				}
			}
		}
		i++
	}
	return n, false
}

type rustAttrState struct {
	depth        int
	commentDepth int
	inRawStr     bool
	rawHashes    int
}

// scanRustAttr scans the remainder of a Rust #[...] or #![...] attribute while
// ignoring brackets inside string literals, raw strings (including multi-line),
// char literals, and nested block comments (including multi-line).
func scanRustAttr(line string, i int, st *rustAttrState) (int, bool) {
	n := len(line)
	for i < n {
		if st.inRawStr {
			var closed bool
			i, closed = scanRustRawStringBody(line, i, st.rawHashes)
			if !closed {
				return n, false
			}
			st.inRawStr = false
			continue
		}
		if st.commentDepth > 0 {
			var closed bool
			i, closed = scanBlockComment(line, i, true, &st.commentDepth)
			if !closed {
				return n, false
			}
			continue
		}

		ch := line[i]
		if ch == '/' && i+1 < n && line[i+1] == '/' {
			return n, false
		}
		if ch == '/' && i+1 < n && line[i+1] == '*' {
			st.commentDepth = 1
			var closed bool
			i, closed = scanBlockComment(line, i+2, true, &st.commentDepth)
			if !closed {
				return n, false
			}
			continue
		}
		if bodyStart, hashes, ok := matchRustRawStringStart(line, i); ok {
			var closed bool
			i, closed = scanRustRawStringBody(line, bodyStart, hashes)
			if !closed {
				st.inRawStr = true
				st.rawHashes = hashes
				return n, false
			}
			continue
		}
		if ch == '"' {
			i = scanQuotedString(line, i, '"', quoteEscBackslash)
			continue
		}
		if ch == '\'' {
			if end, ok := scanRustCharLiteral(line, i); ok {
				i = end
				continue
			}
			i++
			continue
		}
		switch ch {
		case '[':
			st.depth++
		case ']':
			st.depth--
			if st.depth <= 0 {
				*st = rustAttrState{}
				return i + 1, true
			}
		}
		i++
	}
	return n, false
}

func isShellCommentStart(line string, i int) bool {
	if i == 0 {
		return true
	}
	switch line[i-1] {
	case ' ', '\t', ';', '&', '|', '(', ')':
		return true
	}
	return false
}

func scanQuotedString(line string, start int, quote byte, esc quoteEscape) int {
	n := len(line)
	i := start + 1
	for i < n {
		if esc == quoteEscBackslash && line[i] == '\\' && i+1 < n {
			i += 2
			continue
		}
		if line[i] == quote {
			if esc == quoteEscDoubled && i+1 < n && line[i+1] == quote {
				// Doubled quote escape (e.g. SQL/YAML '' inside '...').
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return n
}

func scanRustCharLiteral(line string, start int) (int, bool) {
	n := len(line)
	i := start + 1
	if i >= n {
		return 0, false
	}
	if line[i] == '\\' {
		i++
		if i >= n {
			return 0, false
		}
		switch line[i] {
		case 'x':
			i += 3
		case 'u':
			if i+1 < n && line[i+1] == '{' {
				i += 2
				for i < n && (isHexDigit(line[i]) || line[i] == '_') {
					i++
				}
				if i < n && line[i] == '}' {
					i++
				} else {
					return 0, false
				}
			} else {
				i++
			}
		default:
			i++
		}
		if i < n && line[i] == '\'' {
			return i + 1, true
		}
		return 0, false
	}
	if line[i] == '\'' {
		return 0, false
	}
	_, sz := utf8.DecodeRuneInString(line[i:])
	if sz > 0 && i+sz < n && line[i+sz] == '\'' {
		return i + sz + 1, true
	}
	return 0, false
}

func scanNumber(line string, start int) int {
	n := len(line)
	i := start
	if line[i] == '0' && i+1 < n {
		switch line[i+1] {
		case 'x', 'X':
			i += 2
			for i < n && (isHexDigit(line[i]) || line[i] == '_') {
				i++
			}
			return scanIdent(line, i)
		case 'b', 'B':
			i += 2
			for i < n && (line[i] == '0' || line[i] == '1' || line[i] == '_') {
				i++
			}
			return scanIdent(line, i)
		case 'o', 'O':
			i += 2
			for i < n && ((line[i] >= '0' && line[i] <= '7') || line[i] == '_') {
				i++
			}
			return scanIdent(line, i)
		}
	}
	for i < n && (isDigit(line[i]) || line[i] == '_') {
		i++
	}
	if i+1 < n && line[i] == '.' && isDigit(line[i+1]) {
		i++
		for i < n && (isDigit(line[i]) || line[i] == '_') {
			i++
		}
	}
	if i < n && (line[i] == 'e' || line[i] == 'E') {
		j := i + 1
		if j < n && (line[j] == '+' || line[j] == '-') {
			j++
		}
		if j < n && isDigit(line[j]) {
			i = j
			for i < n && (isDigit(line[i]) || line[i] == '_') {
				i++
			}
		}
	}
	return scanIdent(line, i)
}

func isPyPrefixChar(b byte) bool {
	return b == 'r' || b == 'R' || b == 'f' || b == 'F' || b == 'b' || b == 'B' || b == 'u' || b == 'U'
}

func isPyStringPrefix(line string, i int) bool {
	if i > 0 && isIdentPart(line[i-1]) {
		return false
	}
	n := len(line)
	j := i
	for j < n && j-i < 2 && isPyPrefixChar(line[j]) {
		j++
	}
	return j > i && j < n && (line[j] == '"' || line[j] == '\'')
}

// scanIdent returns where the identifier at i ends.
func scanIdent(line string, i int) int {
	for i < len(line) && isIdentPart(line[i]) {
		i++
	}
	return i
}

func skipSpaces(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
func isHexDigit(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}
func isASCIIAlpha(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
func isIdentStart(b byte) bool { return isASCIIAlpha(b) || b == '_' }
func isIdentPart(b byte) bool  { return isIdentStart(b) || isDigit(b) }
