package uni

import (
	"unicode"
	"unicode/utf8"
)

// Breaker identifies line-break opportunities across grapheme clusters in a
// paragraph. Its zero value is ready for the start of a paragraph.
type Breaker struct {
	prev    rune
	inWord  bool // True when prev belonged to a non-space segment.
	content bool // True once the current segment contains a non-break, non-opening rune.
}

// Next advances b with the next grapheme cluster. It reports whether cluster
// begins a new indivisible segment (starts) and whether cluster is breaking
// whitespace (space).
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

// isBreakingSpace reports whether a cluster of size bytes starting with r is
// breaking whitespace. Non-breaking spaces and spaces with combining marks
// return false; "\r\n" returns true.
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

// Segment describes a single wrapped line as a byte range [From, To) and its
// cell width.
type Segment struct{ From, To, Width int }

// Wrapper breaks a single paragraph into lines of bounded cell width.
// It breaks at word boundaries when possible, or between clusters when a word
// exceeds the line width or character wrapping is enabled. Breaking spaces at
// line breaks are omitted from emitted segments.
type Wrapper struct {
	Lines  []Segment // Emitted line segments (empty when CountOnly is enabled).
	Count  int       // Total number of emitted lines.
	Widest int       // Maximum cell width among emitted lines.

	start    int
	maxWidth int
	chars    bool
	counting bool
	breaker  Breaker

	from, width int     // Start offset and cell width of the open line up to the last visible cluster.
	gap         int     // Cell width of pending breaking spaces after the last visible cluster.
	inner       bool    // True once the paragraph has seen a non-space cluster (leading spaces are kept).
	broken      bool    // True when brk holds a valid word-break candidate for the open line.
	brk         Segment // Line segment emitted if the open line breaks at the candidate.
	next, nextW int     // Start offset and width of content following brk.
}

// NewWrapper returns a [Wrapper] for a paragraph beginning at offset start with
// lines of at most width cells. If chars is true, lines wrap at grapheme cluster
// boundaries instead of word boundaries.
func NewWrapper(start, width int, chars bool) Wrapper {
	return Wrapper{start: start, from: start, maxWidth: width, chars: chars}
}

// CountOnly configures w to track [Wrapper.Count] and [Wrapper.Widest] without
// appending to [Wrapper.Lines].
func (w *Wrapper) CountOnly() { w.counting = true }

func (w *Wrapper) emit(line Segment) {
	w.Count++
	w.Widest = max(w.Widest, line.Width)
	if !w.counting {
		w.Lines = append(w.Lines, line)
	}
}

// Put feeds the next grapheme cluster at byte offset at with the given cell width.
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

// Exceeds reports whether the paragraph is guaranteed to produce more than n
// lines (accounting for the open line following Count). A paragraph containing
// only leading spaces does not trigger Exceeds because [Wrapper.Finish]
// collapses it to a single empty line.
func (w *Wrapper) Exceeds(n int) bool {
	return w.Count >= n && (w.chars || w.inner)
}

// Finish terminates the paragraph at byte offset end and emits the final line.
// A paragraph containing only breaking spaces emits a single empty line.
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
