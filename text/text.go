package text

import (
	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/fuzzy"
	"github.com/lotekrelay/matrix/internal/span"
	"github.com/lotekrelay/matrix/internal/syntax"
	"github.com/lotekrelay/matrix/style"
)

// Span pairs a text segment with a [style.Ink]. Because [style.Ink] is
// embedded, its fields can be set directly (such as Span{Text: "ok", FG: th.Success}).
type Span struct {
	Text string // Text content; escape sequences are ignored.
	style.Ink
}

// Range specifies a half-open byte interval [Start, End) and the [style.Ink] to
// apply to it.
type Range struct {
	Start int // Inclusive start byte offset.
	End   int // Exclusive end byte offset.
	style.Ink
}

// Mark splits s into styled spans starting from base ink and applying ranges in
// order. A range ending inside a grapheme expands to cover the full grapheme.
func Mark(s string, base style.Ink, ranges ...Range) []Span {
	return span.Mark[Span](s, base, ranges)
}

// Width returns the terminal cell width of s, ignoring ANSI escape sequences.
func Width(s string) int {
	return span.Width(s)
}

// Wrap breaks s into lines of at most width cells using mode.
func Wrap(s string, width int, mode style.TextWrap) []string {
	return span.Wrap(s, width, mode)
}

// Truncate shortens s to at most width cells, appending ellipsis if text is
// omitted.
func Truncate(s string, width int, ellipsis string) string {
	return span.Truncate(s, width, ellipsis)
}

// ExpandTabs replaces each tab in s with spaces advancing to the next multiple
// of width cells.
func ExpandTabs(s string, width int) string {
	return span.ExpandTabs(s, width)
}

// Parse decodes ANSI escape sequences (including hyperlinks) in s into styled
// [Span] values.
func Parse(s string) []Span {
	return span.Parse[Span](s)
}

// Strip removes ANSI escape sequences and control characters from s.
func Strip(s string) string {
	return ansi.Strip(s)
}

// Direction returns the base text direction of the first strongly directional
// character in s, defaulting to [style.DirLTR].
func Direction(s string) style.TextDirection {
	return span.Direction(s)
}

// Reorder converts bidirectional spans from logical order to visual display
// order and returns the resolved direction (useful when dir is [style.DirAuto]).
func Reorder(spans []Span, dir style.TextDirection) ([]Span, style.TextDirection) {
	return span.Reorder(spans, dir)
}

// Match performs a case-insensitive subsequence match of query against
// candidate. When ok is true, score ranks match quality (higher is better) and
// parts lists the matched byte ranges ready to style and pass to [Mark].
func Match(query, candidate string) (score int, parts []Range, ok bool) {
	return fuzzy.Match[Range](query, candidate)
}

// Language infers the syntax highlighting language name from filename, or
// returns "" if unrecognized.
func Language(filename string) string {
	return syntax.Language(filename)
}

// Highlight tokenizes code using language and returns one slice of styled
// [Span] values per line using colors from th.
func Highlight(code, language string, th style.Theme) [][]Span {
	return syntax.Highlight[Span](code, language, th)
}
