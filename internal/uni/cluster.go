// Package uni provides terminal-oriented Unicode text primitives: grapheme
// cluster iteration and cell widths, line wrapping, word boundaries,
// case-folded search, and UAX #9 bidirectional ordering.
//
// Functions in this package operate on plain text; callers must strip or parse
// ANSI escape sequences with package ansi first.
package uni

import (
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// TabWidth is the default tab stop interval in cells.
const TabWidth = 4

// TabStop returns the cell width of a tab at column col for tab stops every tab cells.
func TabStop(col, tab int) int {
	tab = max(1, tab)
	return tab - col%tab
}

// NextCluster returns the leading grapheme cluster of s, the remaining suffix,
// the cluster's cell width, and the updated parser state. Pass state -1 at the
// start of a string and pass newState to subsequent calls.
func NextCluster(s string, state int) (cluster, rest string, width, newState int) {
	if size := narrowPrefix(s); size > 0 {
		return s[:size], s[size:], 1, -1
	}
	return uniseg.FirstGraphemeClusterInString(s, state)
}

// Width returns the display width of s in terminal cells.
func Width(s string) int {
	if w, ok := NarrowWidth(s); ok {
		return w
	}
	return uniseg.StringWidth(s)
}

// NarrowWidth computes [Width] on a fast path when every rune in s is a
// standalone single-cell character, returning ok=false otherwise.
func NarrowWidth(s string) (width int, ok bool) {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if c < 0x20 || c == 0x7f {
				return 0, false
			}
			i++
		} else {
			r, size := utf8.DecodeRuneInString(s[i:])
			if !isNarrow(r) {
				return 0, false
			}
			i += size
		}
		width++
	}
	return width, true
}

// Cut returns the longest cluster-aligned prefix of s that fits within width
// cells, along with its cell width.
func Cut(s string, width int) (head string, taken int) {
	rest := s
	for state := -1; rest != ""; {
		_, tail, w, next := NextCluster(rest, state)
		if taken+w > width {
			break
		}
		taken += w
		rest, state = tail, next
	}
	return s[:len(s)-len(rest)], taken
}

// ClusterAt returns the byte range [start, end) of the grapheme cluster
// containing byte offset. For offset >= len(s), both values are len(s).
func ClusterAt(s string, offset int) (start, end int) {
	if offset >= len(s) {
		return len(s), len(s)
	}
	offset = max(0, offset)
	if isPrintable(s[offset]) && (offset == 0 || isPrintable(s[offset-1])) &&
		(offset+1 == len(s) || isPrintable(s[offset+1])) {
		return offset, offset + 1
	}
	end = certainBoundary(s, offset)
	for state := -1; end <= offset; {
		var cluster string
		cluster, _, _, state = NextCluster(s[end:], state)
		start, end = end, end+len(cluster)
	}
	return start, end
}

// PrevCluster returns the last grapheme cluster boundary in s before offset, or 0.
func PrevCluster(s string, offset int) int {
	start, _ := ClusterAt(s, min(offset, len(s))-1)
	return start
}

// NextClusterOffset returns the first grapheme cluster boundary in s after offset, or len(s).
func NextClusterOffset(s string, offset int) int {
	_, end := ClusterAt(s, offset)
	return end
}

// certainBoundary scans backward from offset to a guaranteed cluster boundary
// determined solely from adjacent runes, avoiding a full scan from index 0.
func certainBoundary(s string, offset int) int {
	for offset > 0 && !utf8.RuneStart(s[offset]) {
		offset--
	}
	after, _ := utf8.DecodeRuneInString(s[offset:])
	for offset > 0 {
		before, size := utf8.DecodeLastRuneInString(s[:offset])
		if NeverBinds(before) && NeverBinds(after) && (before != '\r' || after != '\n') {
			break
		}
		offset -= size
		after = before
	}
	return offset
}

func isPrintable(c byte) bool { return c >= 0x20 && c < 0x7f }

// narrowPrefix returns the byte length of the first rune in s if both it and
// the following rune are guaranteed standalone single-cell characters (or if it
// is at the end of s), and 0 otherwise.
func narrowPrefix(s string) int {
	if s == "" {
		return 0
	}
	size := 1
	if s[0] >= utf8.RuneSelf {
		var r rune
		if r, size = utf8.DecodeRuneInString(s); !isNarrow(r) {
			return 0
		}
	} else if !isPrintable(s[0]) {
		return 0
	}
	if size == len(s) || isPrintable(s[size]) {
		return size
	}
	if next, _ := utf8.DecodeRuneInString(s[size:]); !isNarrow(next) {
		return 0
	}
	return size
}

// isNarrow reports whether r is guaranteed to have width 1 and never combine
// with adjacent narrow runes.
func isNarrow(r rune) bool {
	switch {
	case r < 0x7f:
		return r >= 0x20
	case r < 0xa1:
		return false
	case r < 0x300:
		return r != 0xad
	case r < 0x370:
		return false
	case r < 0x530:
		return r < 0x483 || r > 0x489
	case r < 0x2010:
		return false
	case r < 0x2190:
		return r < 0x2028 || (r >= 0x2030 && r < 0x205f) || (r >= 0x2070 && r < 0x20d0) || r >= 0x2100
	case r < 0x2300:
		return true
	case r < 0x2500:
		return false
	case r < 0x2600:
		return r != 0x25fd && r != 0x25fe
	case r < 0x2800:
		return false
	case r < 0x2900:
		return true
	case r < 0xe000:
		return false
	case r < 0xf900:
		return true
	case r >= 0xff61 && r < 0xffa0:
		return true
	}
	return false
}

// NeverBinds reports whether r is known not to join into a grapheme cluster
// with another non-binding rune (excluding "\r\n"). This is a conservative fast
// path that may return false for some non-binding runes; see [BindMemo].
func NeverBinds(r rune) bool {
	return r < 0x300 || (r >= 0x370 && r < 0x483) || (r >= 0x2100 && r < 0x2c00) ||
		(r >= 0x3400 && r < 0xa000) || (r >= 0xac00 && r < 0xd7a4) || (r >= 0xe000 && r < 0xf900) ||
		(r >= 0xff61 && r < 0xffa0) || (r >= 0x1f300 && r < 0x1f3fb) || (r >= 0x1f400 && r < 0x1fc00)
}

// BindMemo caches whether runes can combine into a grapheme cluster with an
// adjacent rune. Its zero value is ready to use.
type BindMemo [1024]uint32

// Binds reports whether r can combine into a grapheme cluster with an adjacent
// rune (such as combining marks, joiners, or Hangul jamo), causing a terminal
// to render it into a neighboring cell.
func (m *BindMemo) Binds(r rune) bool {
	switch {
	case NeverBinds(r):
		return false
	case r >= 0x1160 && r < 0x1200, r >= 0xd7b0 && r < 0xd800: // Hangul V/T jamo bind only to jamo, not to 'a'.
		return true
	}
	slot := &m[r&1023]
	if *slot>>1 == uint32(r) {
		return *slot&1 != 0
	}
	text := [2 + utf8.UTFMax]byte{'a'}
	size := utf8.EncodeRune(text[1:], r)
	text[1+size] = 'a'
	before, _, _, _ := uniseg.FirstGraphemeCluster(text[:1+size], -1)
	after, _, _, _ := uniseg.FirstGraphemeCluster(text[1:2+size], -1)
	binds := len(before) > 1 || len(after) > size
	*slot = uint32(r) << 1
	if binds {
		*slot |= 1
	}
	return binds
}
