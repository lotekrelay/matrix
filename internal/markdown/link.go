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
	maxParens      = 32 // Most parentheses around each other in the address of a link.
)

// Resolve returns the address that a link or image leads to from the document at base. It is address itself if that is
// absolute or leads to a place in the document, or if base is empty.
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

// newLink returns the link to address, without the address if it has control characters in it, which could end the
// escape sequence that a terminal reads it from.
func newLink(address, title string) *Link {
	if !ansi.IsClean(address, "") {
		address = ""
	}
	return &Link{URL: address, Title: title}
}

// definition gives the link that a label stands for.
type definition struct {
	label string
	link  *Link
}

// parseDefinition returns the link definition that s starts with, and its length with the line break after it. If s is
// unfinished, so can be the definition, which has no label then if its address is not there yet.
func parseDefinition(s string, unfinished bool) (def definition, size int, ok bool) {
	length := scanLabel(s)
	if length == 0 || length >= len(s) || s[length] != ':' || s[1] == '^' {
		return definition{}, 0, false // A caret makes it a footnote, whose text is to be shown.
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

// scanLabel returns the length of the label in brackets that s starts with, or 0.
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

// normalizeLabel returns the label in the form that labels are compared in. It is empty if the label is not valid.
func normalizeLabel(s string) string {
	if len(s) > maxLabelLength {
		return ""
	}
	// Lower case alone tells some letters apart that upper case does not, and the other way around.
	s = strings.ToLower(strings.ToUpper(strings.ToLower(strings.Join(strings.Fields(s), " "))))
	return strings.ReplaceAll(s, "ß", "ss")
}

// scanAddress returns the address of a link at i, and where it ends. If there is none, end is where that is certain,
// which is the end of s if more of it could make it one.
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

// scanTitle returns the title of a link at i, and where it ends, as [scanAddress] does.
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

// scanTarget returns the address and title in parentheses at i, and where they end, as [scanAddress] does.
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

// isPunctuation reports whether b is a character that a backslash can go before.
func isPunctuation(b byte) bool {
	return b > ' ' && b < 0x7f && !isLetter(b) && !isDigit(b)
}

// unescape returns s with its backslash escapes and character references replaced by what they stand for.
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

// parseReference returns the text of the character reference that s starts with, such as &amp; or &#39;, and its
// length, which is 0 if there is none.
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
		// Some names are also read without the semicolon, or as the start of a longer one, which only HTML allows.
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
