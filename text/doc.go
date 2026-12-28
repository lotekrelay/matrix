// Package text measures, wraps, matches and highlights text the way a terminal shows it: in cells, by grapheme.
//
// A [Span] is text in one [style.Ink]. Everything here that returns styled text returns spans, and everything in
// Matrix that shows styled text takes them.
package text
