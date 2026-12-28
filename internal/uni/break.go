package uni

import (
	"unicode"
	"unicode/utf8"
)

// Breaker is the one rule for where text may break. Fed the clusters of a paragraph in order, it tells the segments
// apart that a line has to keep whole. Its zero value is ready for the start of a paragraph.
type Breaker struct {
	prev    rune
	inWord  bool // prev is part of a segment, not a space.
	content bool // The segment holds more than break characters and opening brackets.
}

// Next takes the next cluster. It reports whether that begins a new segment, and whether it is a space to break at,
// which belongs to none.
func (b *Breaker) Next(cluster string) (starts, space bool) {
	r, _ := utf8.DecodeRuneInString(cluster)
	if isBreakingSpace(r, len(cluster)) {
		*b = Breaker{}
		return false, true
	}
	starts = !b.inWord || canBreakBetween(b.prev, r, b.content)
	b.content = b.content && !starts || !isBreakAfterChar(r) && !isBreakAfterProhibited(r)
	b.prev, b.inWord = r, true
	return starts, false
}

// isBreakingSpace reports whether a cluster of size bytes that starts with r is a space to break at. One that has a
// combining mark on it is not, but \r\n is.
func isBreakingSpace(r rune, size int) bool {
	return unicode.IsSpace(r) && r != '\u00a0' && r != '\u2007' && r != '\u202f' &&
		(size == utf8.RuneLen(r) || r == '\r')
}

func isBreakBeforeProhibited(r rune) bool {
	switch r {
	case '.', ',', '!', '?', ';', ':', ')', ']', '}',
		'…', '”', '’', '»', '›',
		'、', '。', '》', '」', '』', '】', '〕',
		'）', '］', '｝', '，', '．', '！', '？', '；', '：':
		return true
	}
	return r >= 0x80 && (unicode.Is(unicode.Pe, r) || unicode.Is(unicode.Pf, r))
}

func isBreakAfterProhibited(r rune) bool {
	switch r {
	case '(', '[', '{', '«', '‹', '“', '‘',
		'「', '『', '【', '〔', '《', '（', '［', '｛':
		return true
	}
	return r >= 0x80 && (unicode.Is(unicode.Ps, r) || unicode.Is(unicode.Pi, r))
}

func isCJKBreakable(r rune) bool {
	if r < 0x2e80 {
		return false
	}
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r)
}

func isBreakAfterChar(r rune) bool {
	return r == '-' || r == '/' || r == '\u2010' || r == '\u2013' || r == '\u2014' || r == '\u200b'
}

func canBreakBetween(prev, next rune, hasContent bool) bool {
	if isBreakBeforeProhibited(next) || isBreakAfterProhibited(prev) {
		return false
	}
	if isCJKBreakable(prev) || isCJKBreakable(next) {
		return true
	}
	return hasContent && isBreakAfterChar(prev) && !isBreakAfterChar(next)
}

// Segment is one wrapped line: the positions from From up to To of its paragraph, and the cells they take up.
type Segment struct{ From, To, Width int }

// Wrapper breaks one paragraph into lines, at the ends of words if it can, and between clusters if a word is wider than
// a line or it wraps at characters. Spaces at a break belong to no line.
type Wrapper struct {
	Lines  []Segment // The lines so far, unless the wrapper only counts them.
	Count  int       // How many there are.
	Widest int       // The cells that the widest of them takes up.

	start    int
	maxWidth int
	chars    bool
	counting bool
	breaker  Breaker

	from, width int     // The open line and its width up to the last visible cluster.
	gap         int     // The width of the spaces after that cluster.
	inner       bool    // The paragraph is past its leading spaces, which stay on their line.
	broken      bool    // The open line can end at a break:
	brk         Segment // the line if it does,
	next, nextW int     // and the start and width of what then follows.
}

// NewWrapper returns a wrapper for the paragraph at position start, for lines of at most width cells. It wraps at
// characters rather than at words if chars is true.
func NewWrapper(start, width int, chars bool) Wrapper {
	return Wrapper{start: start, from: start, maxWidth: width, chars: chars}
}

// CountOnly makes w count the lines without keeping them.
func (w *Wrapper) CountOnly() { w.counting = true }

func (w *Wrapper) emit(line Segment) {
	w.Count++
	w.Widest = max(w.Widest, line.Width)
	if !w.counting {
		w.Lines = append(w.Lines, line)
	}
}

// Put adds the cluster at position at, which takes up width cells.
func (w *Wrapper) Put(at, width int, cluster string) {
	if !w.chars {
		inWord := w.breaker.inWord
		starts, space := w.breaker.Next(cluster)
		if inWord && (starts || space) {
			w.brk = Segment{w.from, at, w.width}
		}
		if space && w.inner {
			w.gap += width
			return
		}
		if starts && w.inner {
			w.broken, w.next, w.nextW = true, at, 0
		}
		w.inner = w.inner || !space
	}
	if w.broken && w.width+w.gap+width > w.maxWidth {
		w.emit(w.brk)
		w.from, w.width, w.gap, w.broken = w.next, w.nextW, 0, false
	}
	if w.width > 0 && w.width+width > w.maxWidth {
		w.emit(Segment{w.from, at, w.width})
		w.from, w.width = at, 0
	}
	w.width += w.gap + width
	w.nextW += width
	w.gap = 0
}

// Exceeds reports whether the paragraph is sure to have more than n lines, as an open line follows those in Count. Only
// leading spaces do not count, since they may turn out to be all there is.
func (w *Wrapper) Exceeds(n int) bool {
	return w.Count >= n && (w.chars || w.inner)
}

// Finish ends the paragraph at position end, and with it the last line. A paragraph of nothing but spaces is one empty
// line.
func (w *Wrapper) Finish(end int) {
	switch {
	case w.chars || w.breaker.inWord:
		w.brk = Segment{w.from, end, w.width}
	case !w.inner:
		w.Lines, w.Count, w.Widest = w.Lines[:0], 0, 0
		w.brk = Segment{w.start, w.start, 0}
	}
	w.emit(w.brk)
}
