package element

import "github.com/lotekrelay/matrix/style"

// ParseANSI decodes SGR attributes and OSC 8 hyperlinks in s into styled spans.
func ParseANSI(s string) []Span {
	panic("not implemented")
}

// StripANSI removes terminal escape sequences and C1 control codes from s.
func StripANSI(s string) string {
	panic("not implemented")
}

// DetectDirection infers [style.DirLTR] or [style.DirRTL] from the first strong rune in text.
func DetectDirection(text string) style.TextDirection {
	panic("not implemented")
}

// ReorderBidi reorders plain text into visual display order per UAX #9.
func ReorderBidi(text string, dir style.TextDirection) (visual string, resolved style.TextDirection) {
	panic("not implemented")
}

// ReorderBidiSpans reorders styled spans into visual display order per UAX #9.
func ReorderBidiSpans(spans []Span, dir style.TextDirection) (visual []Span, resolved style.TextDirection) {
	panic("not implemented")
}
