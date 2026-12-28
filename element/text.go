package element

import "github.com/lotekrelay/matrix/style"

// StyleRange applies a [style.Style] to the half-open UTF-8 byte range [Start, End).
type StyleRange struct {
	Start int         // Inclusive UTF-8 byte offset.
	End   int         // Exclusive UTF-8 byte offset.
	Style style.Style // Style merged onto the grapheme-aligned range.
}

// StyleRanges splits s into styled spans starting from base and overlaying ranges in order.
func StyleRanges(s string, base style.Style, ranges ...StyleRange) []Span {
	panic("not implemented")
}

// StringWidth returns the visible terminal column width of s after stripping ANSI escapes.
func StringWidth(s string) int {
	panic("not implemented")
}

// Truncate clips s to at most maxW columns on grapheme boundaries, appending ellipsis if clipped.
func Truncate(s string, maxW int, ellipsis string) string {
	panic("not implemented")
}

// WrapText wraps or truncates s to fit maxW display columns according to mode.
func WrapText(s string, maxW int, mode style.TextWrap) []string {
	panic("not implemented")
}

// ExpandTabs replaces tab runes in s with spaces up to the next tabWidth column stop.
func ExpandTabs(s string, tabWidth int) string {
	panic("not implemented")
}

// FuzzyMatch scores query as a case-insensitive subsequence of candidate and returns matched rune indices.
func FuzzyMatch(query, candidate string) (score int, positions []int, ok bool) {
	panic("not implemented")
}

// DetectLanguage maps a filename or extension to a canonical syntax-highlighting language name.
func DetectLanguage(filename string) string {
	panic("not implemented")
}

// Highlight tokenizes code for lang and returns one styled [Span] slice per line using th.
func Highlight(code, lang string, th style.Theme) [][]Span {
	panic("not implemented")
}
