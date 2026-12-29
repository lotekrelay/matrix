package uni

import (
	"unicode"
	"unicode/utf8"
)

// Query is a case-folded search pattern for case-insensitive matching.
type Query []rune

// NewQuery builds a case-folded [Query] from text.
func NewQuery(text string) Query {
	q := make(Query, 0, len(text))
	for _, r := range text {
		q = append(q, Fold(r))
	}
	return q
}

// Fold returns the lowercased form of r used for case-insensitive comparison.
func Fold(r rune) rune {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}
	return unicode.ToLower(r)
}

// Find returns the byte range [start, end) of the first case-insensitive
// occurrence of q in s at or after offset, or (-1, -1) if not found or if q is empty.
func (q Query) Find(s string, offset int) (start, end int) {
	for i := offset; i < len(s) && len(q) > 0; {
		n, at := 0, i
		for n < len(q) && at < len(s) {
			r, size := utf8.DecodeRuneInString(s[at:])
			if Fold(r) != q[n] {
				break
			}
			at += size
			n++
		}
		if n == len(q) {
			return i, at
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return -1, -1
}

// Matches reports whether q is a case-insensitive subsequence of s.
func (q Query) Matches(s string) bool {
	if len(q) == 0 {
		return true
	}
	i := 0
	for _, r := range s {
		if Fold(r) == q[i] {
			if i++; i == len(q) {
				return true
			}
		}
	}
	return false
}
