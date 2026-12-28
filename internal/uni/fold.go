package uni

import (
	"unicode"
	"unicode/utf8"
)

// Query is what a user searches for, in upper or lower case. It is the runes of the text with their case folded.
type Query []rune

// NewQuery returns the query for text.
func NewQuery(text string) Query {
	q := make(Query, 0, len(text))
	for _, r := range text {
		q = append(q, Fold(r))
	}
	return q
}

// Fold returns r in the case that all cases of a letter are compared in.
func Fold(r rune) rune {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}
	return unicode.ToLower(r)
}

// Find returns where the first text in s from offset on that q stands for starts and ends, or -1 for both. A query of
// nothing is found nowhere.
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

// Matches reports whether s has the characters of q in the same order, with or without others between them.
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
