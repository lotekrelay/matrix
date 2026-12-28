package markdown

import (
	"strings"
)

// scanAngleLink returns the address between angle brackets that s starts with, and its length, which is 0 if there is
// none.
func scanAngleLink(s string) (text, address string, size int) {
	end := 1
	for end < len(s) && s[end] != '>' {
		if s[end] <= ' ' || s[end] == '<' {
			return "", "", 0
		}
		end++
	}
	if end == len(s) {
		return "", "", 0
	}
	text = s[1:end]
	switch {
	case hasScheme(text):
		return text, text, end + 1
	case isMail(text):
		return text, "mailto:" + text, end + 1
	}
	return "", "", 0
}

// hasScheme reports whether s starts with the scheme of a URL and a colon.
func hasScheme(s string) bool {
	const minLength, maxLength = 2, 32
	i := 0
	for i < len(s) && (isLetter(s[i]) || i > 0 && (isDigit(s[i]) || strings.IndexByte("+.-", s[i]) >= 0)) {
		i++
	}
	return i >= minLength && i <= maxLength && i < len(s) && s[i] == ':'
}

func isMail(s string) bool {
	name, domain, ok := strings.Cut(s, "@")
	if !ok || name == "" {
		return false
	}
	for i := range len(name) {
		if !isLetter(name[i]) && !isDigit(name[i]) && strings.IndexByte(".!#$%&'*+/=?^_`{|}~-", name[i]) < 0 {
			return false
		}
	}
	for label := range strings.SplitSeq(domain, ".") {
		const maxLength = 63
		if label == "" || len(label) > maxLength || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range len(label) {
			if !isLetter(label[i]) && !isDigit(label[i]) && label[i] != '-' {
				return false
			}
		}
	}
	return true
}

var bareSchemes = [...]string{"https://", "http://", "ftp://"}

// scanBareLink returns the address at i that has nothing around it to mark it, and where it ends, which is 0 if there
// is none. An address in brackets ends at the closing one.
func scanBareLink(s string, i int, inBrackets bool) (address string, end int) {
	if i > 0 && (isLetter(s[i-1]) || isDigit(s[i-1])) {
		return "", 0
	}
	domain := 0
	prefix := ""
	for _, scheme := range bareSchemes {
		if len(s)-i > len(scheme) && strings.EqualFold(s[i:i+len(scheme)], scheme) {
			domain = i + len(scheme)
		}
	}
	if domain == 0 {
		if len(s)-i <= len("www.") || !strings.EqualFold(s[i:i+len("www.")], "www.") ||
			i > 0 && strings.IndexByte("/.-@", s[i-1]) >= 0 {
			return "", 0
		}
		domain, prefix = i, "http://"
	}
	domainEnd := scanDomain(s, domain)
	if domainEnd == domain || prefix != "" && domainEnd <= domain+len("www.") {
		return "", 0
	}

	end = domainEnd
	brackets := 0
	for end < len(s) && s[end] > ' ' && s[end] != '<' {
		if s[end] == '[' {
			brackets++
		} else if s[end] == ']' {
			if brackets--; brackets < 0 && inBrackets {
				break
			}
		}
		end++
	}
	end = i + len(trimLinkEnd(s[i:end]))
	if end < domainEnd {
		if end = scanDomain(s[:end], domain); end == domain {
			return "", 0
		}
	}
	return prefix + s[i:end], end
}

// scanDomain returns where the domain at i ends, which is i if it is not valid.
func scanDomain(s string, i int) int {
	end := i
	underscores, last := 0, 0 // In the last label, and the one before it.
	for ; end < len(s); end++ {
		switch b := s[end]; {
		case b == '.':
			underscores, last = last, 0
		case b == '_':
			last++
		case b != '-' && b < 0x80 && !isLetter(b) && !isDigit(b):
			if underscores+last > 0 {
				return i
			}
			return end
		}
		if end == i && (s[i] == '.' || s[i] == '-') {
			return i
		}
	}
	if underscores+last > 0 {
		return i
	}
	return end
}

// trimLinkEnd returns the address without the punctuation at its end that belongs to the text around it.
func trimLinkEnd(s string) string {
	var open, closed [3]int
	const opening, closing = "([{", ")]}"
	for i := range len(s) {
		if k := strings.IndexByte(opening, s[i]); k >= 0 {
			open[k]++
		} else if k := strings.IndexByte(closing, s[i]); k >= 0 {
			closed[k]++
		}
	}
	for s != "" {
		b := s[len(s)-1]
		switch {
		case b == ';':
			name := strings.TrimRightFunc(s[:len(s)-1], func(r rune) bool {
				return r < 0x80 && (isLetter(byte(r)) || isDigit(byte(r)))
			})
			if len(name) < len(s)-1 && strings.HasSuffix(name, "&") {
				s = name[:len(name)-1]
				continue
			}
		case strings.IndexByte("?!.,:*_~'\"", b) >= 0:
		default:
			k := strings.IndexByte(closing, b)
			if k < 0 || closed[k] <= open[k] {
				return s
			}
			closed[k]--
		}
		s = s[:len(s)-1]
	}
	return s
}

// scanMail returns where the first mail address in s that has nothing around it to mark it starts and ends, or 0 for
// both if there is none.
func scanMail(s string) (start, end int) {
	from := 0
	for {
		at := strings.IndexByte(s[from:], '@')
		if at < 0 {
			return 0, 0
		}
		at += from
		start = at
		for start > from && (isLetter(s[start-1]) || isDigit(s[start-1]) || strings.IndexByte(".+-_", s[start-1]) >= 0) {
			start--
		}
		dots := 0
		end = at + 1
		for end < len(s) && (isLetter(s[end]) || isDigit(s[end]) || strings.IndexByte(".-_", s[end]) >= 0) {
			if s[end] == '.' {
				if end+1 == len(s) || !isLetter(s[end+1]) && !isDigit(s[end+1]) {
					break
				}
				dots++
			}
			end++
		}
		if start < at && dots > 0 && s[end-1] != '-' && s[end-1] != '_' {
			return start, end
		}
		from = at + 1
	}
}
