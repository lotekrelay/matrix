package uni

import (
	"unicode"
	"unicode/utf8"
)

// WordClass categorizes a grapheme cluster for word-boundary navigation.
// Contiguous clusters of the same class form a word.
type WordClass uint8

// Word classes returned by [ClassOf].
const (
	WordSpace  WordClass = iota // Whitespace separating words.
	WordIdent                   // Letters, numbers, combining marks, and connector punctuation.
	WordPunct                   // Punctuation.
	WordSymbol                  // Symbols and emoji.
)

// ClassOf returns the [WordClass] of a grapheme cluster.
func ClassOf(cluster string) WordClass {
	if cluster == "" {
		return WordSpace
	}
	// Inspect multi-byte clusters for emoji markers first, since keycap
	// sequences start with an ASCII digit or symbol.
	if len(cluster) > 1 {
		for _, r := range cluster {
			if r == '\u200d' || r == '\ufe0f' || r == '\u20e3' ||
				(r >= 0x1f3fb && r <= 0x1f3ff) || (r >= 0x1f1e6 && r <= 0x1f1ff) {
				return WordSymbol
			}
		}
	}
	r, _ := utf8.DecodeRuneInString(cluster)
	switch {
	case unicode.IsSpace(r):
		return WordSpace
	case unicode.IsLetter(r), unicode.IsNumber(r), unicode.Is(unicode.Pc, r), unicode.IsMark(r):
		return WordIdent
	case unicode.IsSymbol(r), r >= 0x1f000 && r <= 0x1faff, r >= 0x2600 && r <= 0x27bf:
		return WordSymbol
	}
	return WordPunct
}

// PrevWord returns the starting byte offset of the previous word before offset,
// skipping intervening whitespace, or 0 if none exists.
func PrevWord(s string, offset int) int {
	offset = min(offset, len(s))
	class := WordSpace
	for offset > 0 {
		start, end := ClusterAt(s, offset-1)
		c := ClassOf(s[start:end])
		if class != WordSpace && c != class {
			return offset
		}
		class, offset = c, start
	}
	return 0
}

// NextWord returns the ending byte offset of the next word after offset,
// skipping leading whitespace, or len(s) if none exists.
func NextWord(s string, offset int) int {
	offset, _ = ClusterAt(s, offset)
	class := WordSpace
	for offset < len(s) {
		start, end := ClusterAt(s, offset)
		c := ClassOf(s[start:end])
		if class != WordSpace && c != class {
			return offset
		}
		class, offset = c, end
	}
	return len(s)
}
