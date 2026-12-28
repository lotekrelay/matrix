package uni

import (
	"unicode"
	"unicode/utf8"
)

// WordClass is what kind of word a grapheme cluster belongs to. A run of clusters of one class is a word.
type WordClass uint8

// Word classes.
const (
	WordSpace  WordClass = iota // White space, which separates words.
	WordIdent                   // Letters, numbers and underscores.
	WordPunct                   // Punctuation.
	WordSymbol                  // Symbols and emoji.
)

// ClassOf returns the class of a grapheme cluster.
func ClassOf(cluster string) WordClass {
	if cluster == "" {
		return WordSpace
	}
	// An emoji can begin with a digit, as a keycap does, so what follows decides first.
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

// PrevWord returns where the last word that starts before offset starts, or 0. White space between that word and offset
// is skipped.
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

// NextWord returns where the first word that ends after offset ends, or len(s). White space between offset and that
// word is skipped.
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
