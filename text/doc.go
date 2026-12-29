// Package text measures, wraps, parses, reorders, fuzzy-matches, and
// syntax-highlights terminal text by grapheme cluster and display cell width.
//
// Styled text is represented as slices of [Span], each pairing a text segment
// with a [style.Ink]. Functions in this package produce spans, and Matrix
// components consume them.
package text
