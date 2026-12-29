package markdown

import (
	"html"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/ansi"
)

const (
	maxLabelLength = 999
	maxParens      = 32 // Maximum nesting depth of parentheses in a link destination.
)

// Resolve resolves address against the document's base URL.
// It returns address unchanged if base is empty, address is absolute or a fragment, or either URL fails to parse.
func Resolve(base, address string) string {
	if base == "" || address == "" || address[0] == '#' {
		return address
	}
	ref, err := url.Parse(address)
	if err != nil || ref.IsAbs() {
		return address
	}
	from, err := url.Parse(base)
	if err != nil {
		return address
	}
	return from.ResolveReference(ref).String()
}

// newLink creates a [Link], clearing address if it contains control characters
// that could break out of a terminal hyperlink escape sequence.
func newLink(address, title string) *Link {
	if !ansi.IsClean(address, "") {
		address = ""
	}
	return &Link{URL: address, Title: title}
}

// definition maps a normalized reference label to its [Link].
type definition struct {
	label string
	link  *Link
}

// parseDefinition parses a link reference definition at the start of s and returns its byte length including the trailing newline.
// When unfinished is true, a partial definition at the end of s succeeds with an empty label until its destination completes.
func parseDefinition(s string, unfinished bool) (def definition, size int, ok bool) {
	length := scanLabel(s)
	if length == 0 || length >= len(s) || s[length] != ':' || s[1] == '^' {
		return definition{}, 0, false // Footnote labels ([^...]) remain visible text.
	}
	label := normalizeLabel(s[1 : length-1])
	if label == "" {
		return definition{}, 0, false
	}
	start := skipSpace(s, length+1)
	address, i, ok := scanAddress(s, start)
	if i == start || !ok {
		return definition{}, len(s), unfinished && (start == len(s) || i == len(s))
	}

	lineEnd := func(i int) (int, bool) {
		for i < len(s) && isSpaceOrTab(s[i]) {
			i++
		}
		if i < len(s) && s[i] != '\n' {
			return 0, false
		}
		return min(i+1, len(s)), true
	}
	size, ok = lineEnd(i)
	if next := skipSpace(s, i); next > i && next < len(s) {
		title, end, found := scanTitle(s, next)
		if !found && unfinished && end == len(s) {
			title, found = "", true
		}
		if found {
			if titleEnd, isEnd := lineEnd(end); isEnd {
				return definition{label, newLink(address, title)}, titleEnd, true
			}
		}
	}
	return definition{label, newLink(address, "")}, size, ok
}

// scanLabel returns the byte length of a bracketed link label at the start of s, or 0.
func scanLabel(s string) int {
	if s == "" || s[0] != '[' {
		return 0
	}
	for i := 1; i < len(s) && i <= maxLabelLength+1; i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			return 0
		case ']':
			return i + 1
		}
	}
	return 0
}

// normalizeLabel collapses whitespace and case-folds s for CommonMark label matching, returning "" if invalid.
func normalizeLabel(s string) string {
	if len(s) > maxLabelLength {
		return ""
	}
	// Round-trip through lower/upper/lower to approximate Unicode case folding (plus ß -> ss).
	s = strings.ToLower(strings.ToUpper(strings.ToLower(strings.Join(strings.Fields(s), " "))))
	return strings.ReplaceAll(s, "ß", "ss")
}

// scanAddress parses a link destination starting at s[i] and returns the unescaped URL and end offset.
// When ok is false, end is the offset where parsing failed, or len(s) if additional streaming input could complete it.
func scanAddress(s string, i int) (address string, end int, ok bool) {
	if i < len(s) && s[i] == '<' {
		for end = i + 1; end < len(s); end++ {
			switch s[end] {
			case '\\':
				end++
			case '>':
				return unescape(s[i+1 : end]), end + 1, true
			case '<', '\n':
				return "", end, false
			}
		}
		return "", len(s), false
	}
	parens := 0
scan:
	for end = i; end < len(s); end++ {
		switch b := s[end]; {
		case b == '\\' && end+1 < len(s) && isPunctuation(s[end+1]):
			end++
		case b == '(':
			if parens++; parens > maxParens {
				return "", end, false
			}
		case b == ')':
			if parens == 0 {
				break scan
			}
			parens--
		case isSpace(b):
			break scan
		}
	}
	if parens > 0 {
		return "", end, false
	}
	return unescape(s[i:end]), end, true
}

// scanTitle parses a quoted or parenthesized link title at s[i], using the same end-offset convention as [scanAddress].
func scanTitle(s string, i int) (title string, end int, ok bool) {
	if i == len(s) {
		return "", i, false
	}
	open, closer := s[i], s[i]
	switch open {
	case '"', '\'':
	case '(':
		closer = ')'
	default:
		return "", i, false
	}
	for end = i + 1; end < len(s); end++ {
		switch s[end] {
		case '\\':
			end++
		case closer:
			return unescape(s[i+1 : end]), end + 1, true
		case '(':
			if open == '(' {
				return "", end, false
			}
		}
	}
	return "", len(s), false
}

// scanTarget parses a parenthesized inline link target at s[i], using the same end-offset convention as [scanAddress].
func scanTarget(s string, i int) (link *Link, end int, ok bool) {
	start := skipSpace(s, i+1)
	address, end, ok := scanAddress(s, start)
	if !ok {
		return nil, end, false
	}
	next := skipSpace(s, end)
	title := ""
	if next > end && next < len(s) && s[next] != ')' {
		if title, end, ok = scanTitle(s, next); !ok {
			return nil, end, false
		}
		next = skipSpace(s, end)
	}
	if next == len(s) || s[next] != ')' {
		return nil, next, false
	}
	return newLink(address, title), next + 1, true
}

// isPunctuation reports whether b is an ASCII punctuation character escapable with a backslash.
func isPunctuation(b byte) bool {
	return b > ' ' && b < 0x7f && !isLetter(b) && !isDigit(b)
}

// unescape decodes backslash punctuation escapes and HTML character references in s.
func unescape(s string) string {
	if strings.IndexByte(s, '\\') < 0 && strings.IndexByte(s, '&') < 0 {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) && isPunctuation(s[i+1]) {
			sb.WriteByte(s[i+1])
			i += 2
			continue
		}
		if s[i] == '&' {
			if text, size := parseReference(s[i:]); size > 0 {
				sb.WriteString(text)
				i += size
				continue
			}
		}
		sb.WriteByte(s[i])
		i++
	}
	return sb.String()
}

// parseReference decodes an HTML character reference (such as &amp; or &#39;) at the start of s.
// It returns the decoded text and bytes consumed, or size 0 if none matches.
func parseReference(s string) (text string, size int) {
	const maxNameLength = 32
	end := strings.IndexByte(s[:min(len(s), maxNameLength+2)], ';')
	if end < 2 {
		return "", 0
	}
	name := s[1:end]
	if name[0] != '#' {
		for i := range len(name) {
			if !isLetter(name[i]) && !isDigit(name[i]) {
				return "", 0
			}
		}
		// Reject legacy HTML entities that html.UnescapeString decodes without consuming the trailing semicolon.
		text = html.UnescapeString(s[:end+1])
		if strings.HasSuffix(text, ";") && name != "semi" {
			return "", 0
		}
		return text, end + 1
	}
	digits, base, maxDigits := name[1:], 10, 7
	if digits != "" && digits[0]|0x20 == 'x' {
		digits, base, maxDigits = digits[1:], 16, 6
	}
	if len(digits) > maxDigits {
		return "", 0
	}
	n, err := strconv.ParseUint(digits, base, 32)
	if err != nil {
		return "", 0
	}
	r := rune(n)
	if !utf8.ValidRune(r) || unicode.IsControl(r) && r != '\n' && r != '\t' {
		r = utf8.RuneError
	}
	return string(r), end + 1
}
