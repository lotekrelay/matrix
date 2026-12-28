package text

import (
	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/fuzzy"
	"github.com/lotekrelay/matrix/internal/span"
	"github.com/lotekrelay/matrix/internal/syntax"
	"github.com/lotekrelay/matrix/style"
)

// Span is text in one ink, whose fields are its own: Span{Text: "ok", FG: th.Success}.
type Span struct {
	Text string // The text. Escape sequences in it are not shown.
	style.Ink
}

// Range is a part of a text, by its bytes, and the ink to show it in.
type Range struct {
	Start int // First byte.
	End   int // Byte after the last.
	style.Ink
}

// Mark returns s in base ink, with ranges laid over it in order. A range that ends inside of a grapheme covers all of it.
func Mark(s string, base style.Ink, ranges ...Range) []Span {
	return span.Mark[Span](s, base, ranges)
}

// Width returns the number of cells that s takes up. Escape sequences in it take up none.
func Width(s string) int {
	return span.Width(s)
}

// Wrap returns s in lines of at most width cells.
func Wrap(s string, width int, mode style.TextWrap) []string {
	return span.Wrap(s, width, mode)
}

// Truncate returns s cut to at most width cells, ending in ellipsis if anything is missing.
func Truncate(s string, width int, ellipsis string) string {
	return span.Truncate(s, width, ellipsis)
}

// ExpandTabs returns s with each tab replaced by spaces up to the next multiple of width cells.
func ExpandTabs(s string, width int) string {
	return span.ExpandTabs(s, width)
}

// Parse returns the text of s in the ink that its escape sequences ask for, including links.
func Parse(s string) []Span {
	return span.Parse[Span](s)
}

// Strip returns s without escape sequences and control characters.
func Strip(s string) string {
	return ansi.Strip(s)
}

// Direction returns the direction of the first character of s that has one, or [style.DirLTR].
func Direction(s string) style.TextDirection {
	return span.Direction(s)
}

// Reorder returns bidirectional text in the order that it is shown in, and the direction that it has, for a dir of
// [style.DirAuto].
func Reorder(spans []Span, dir style.TextDirection) ([]Span, style.TextDirection) {
	return span.Reorder(spans, dir)
}

// Match reports whether candidate has the characters of query in the same order, in upper or lower case. It returns a
// score, which is higher for a better match, and the parts of candidate that match, to give an ink and pass to [Mark].
func Match(query, candidate string) (score int, parts []Range, ok bool) {
	return fuzzy.Match[Range](query, candidate)
}

// Language returns the name of the language that a file is in, by the name of the file, or "" if it is not known.
func Language(filename string) string {
	return syntax.Language(filename)
}

// Highlight returns the lines of code with the syntax of language in the colors of th.
func Highlight(code, language string, th style.Theme) [][]Span {
	return syntax.Highlight[Span](code, language, th)
}
