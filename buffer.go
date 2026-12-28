package matrix

import (
	"cmp"
	"math/bits"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Cell is a single terminal character cell.
type Cell struct {
	Rune           rune     // Single Unicode code point (fast path when Grapheme is empty).
	Grapheme       string   // Multi-codepoint grapheme cluster; empty for single-rune cells.
	Width          uint8    // Display width in columns: 0 for wide continuation, 1 for normal, 2 for wide.
	FG             Color    // Foreground text color.
	BG             Color    // Background fill color.
	UnderlineColor Color    // Custom SGR 58 underline color.
	Attrs          TextAttr // Character attributes and underline flags.
	linkID         uint32
}

// Buffer is a 2D terminal cell surface supporting clipping, Porter-Duff alpha compositing,
// wide-character integrity, OSC 8 hyperlinks, and native Kitty/Sixel pixel placements.
type Buffer struct {
	Width  int          // Buffer width in terminal columns.
	Height int          // Buffer height in terminal rows.
	Cells  []Cell       // Row-major cell slice of length Width * Height.
	Caps   Capabilities // Terminal capabilities governing color blending and blitting.

	dirtyRows     []bool
	images        []placement
	externalDirty bool
	clipStack     []Rect
	clip          Rect

	retainToken uint64
	retainSeq   uint64
	paintScope
	backed []backedPaint
	linkTable
	imgIdx   imageIndex
	imageIDs map[uint32]struct{} // Scratch space of settleImages.
	subcells subcells            // Scratch space of forEachSubcell.
}

// paintScope is what is being repainted, a damaged region or a layer, and what that depends on
// besides the cells of its own.
type paintScope struct {
	regionActive bool
	regionCut    bool
	region       Rect
	regionRead   Rect // Bounds the cells read outside region.

	layering bool // The scope is a layer.
}

// backedPaint records that what is painted in all depends on the cells beneath it
// in on. A repaint region that touches on grows to cover all.
type backedPaint struct {
	on, all Rect
}

// At returns the cell at (x, y) or a zero [Cell] if out of bounds.
func (b *Buffer) At(x, y int) Cell {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return Cell{}
	}
	if b.regionActive && !b.region.Contains(x, y) {
		b.noteRegionRead(x, y)
	}
	return b.Cells[y*b.Width+x]
}

// PlainText extracts the visible text lines of the buffer separated by newlines.
func (b *Buffer) PlainText() string {
	var sb strings.Builder
	sb.Grow(b.Width*b.Height + b.Height)
	for y := range b.Height {
		if y > 0 {
			sb.WriteByte('\n')
		}
		for x := range b.Width {
			c := b.Cells[y*b.Width+x]
			if c.Width == 0 {
				continue
			}
			if c.Grapheme != "" {
				sb.WriteString(c.Grapheme)
			} else if c.Rune == 0 {
				sb.WriteByte(' ')
			} else {
				sb.WriteRune(c.Rune)
			}
		}
	}
	return sb.String()
}

// StringWidth computes the exact visible terminal display column width of s,
// transparently ignoring ANSI escape sequences when present.
func StringWidth(s string) int {
	if w, ok := narrowWidth(s); ok {
		return w
	}
	if hasESCOrC1(s) {
		s = StripANSI(s)
		if w, ok := narrowWidth(s); ok {
			return w
		}
	}
	return uniseg.StringWidth(s)
}

// Truncate clips s to at most maxW display columns and ends it in ellipsis if that cut something off.
// An ellipsis wider than maxW is left out.
// ANSI SGR styles and OSC 8 hyperlinks are preserved and closed when present.
func Truncate(s string, maxW int, ellipsis string) string {
	if maxW <= 0 {
		return ""
	}
	if hasESCOrC1(s) || hasESCOrC1(ellipsis) {
		return ansiTruncate(s, maxW, ellipsis)
	}
	if StringWidth(s) <= maxW {
		return s
	}
	ellW := StringWidth(ellipsis)
	if ellW > maxW {
		ellipsis = ""
		ellW = 0
	}
	head, _ := cutText(s, maxW-ellW)
	return head + ellipsis
}

// cutText returns as much of the start of s as fits in maxW columns, and its width.
func cutText(s string, maxW int) (head string, width int) {
	rest := s
	for state := -1; rest != ""; {
		_, tail, _, w, next := nextCluster(rest, state)
		if width+w > maxW {
			break
		}
		width += w
		rest, state = tail, next
	}
	return s[:len(s)-len(rest)], width
}

// WrapText wraps or truncates s into display lines fitting maxW columns.
// When ANSI escape sequences are present, active SGR styles and OSC 8 hyperlinks
// are preserved across line breaks and closed at the end of every line.
func WrapText(s string, maxW int, mode TextWrap) []string {
	if maxW <= 0 {
		return nil
	}
	if hasESCOrC1(s) {
		return ansiWrap(s, maxW, mode)
	}
	rawLines := strings.Split(s, "\n")
	if mode == WrapNone {
		return rawLines
	}
	if mode == WrapTruncate {
		for i, line := range rawLines {
			rawLines[i] = Truncate(line, maxW, "…")
		}
		return rawLines
	}

	var out []string
	for _, raw := range rawLines {
		if raw == "" {
			out = append(out, "")
			continue
		}
		if StringWidth(raw) <= maxW {
			out = append(out, raw)
			continue
		}
		lw := newLineWrapper(len(raw), maxW, mode)
		if isPurePrintableASCII(raw) {
			for i := range len(raw) {
				lw.put(i, 1, rune(raw[i]), raw[i] == ' ')
			}
		} else {
			for rest, state := raw, -1; rest != ""; {
				var tok textTok
				at := len(raw) - len(rest)
				tok, rest, state = nextTok(rest, state)
				lw.put(at, tok.w, tok.r, tok.space)
			}
		}
		for _, r := range lw.finish(len(raw)) {
			out = append(out, raw[r.from:r.to])
		}
	}
	return out
}

// ExpandTabs replaces every tab in s with spaces reaching the next tabWidth multiple.
func ExpandTabs(s string, tabWidth int) string {
	if strings.IndexByte(s, '\t') < 0 {
		return s
	}
	tabWidth = max(1, tabWidth)
	var sb strings.Builder
	sb.Grow(len(s) + 8)
	for col := 0; ; {
		i := strings.IndexAny(s, "\t\n")
		if i < 0 {
			sb.WriteString(s)
			return sb.String()
		}
		sb.WriteString(s[:i])
		if s[i] == '\n' {
			sb.WriteByte('\n')
			col = 0
		} else {
			col += StringWidth(s[:i])
			pad := tabWidth - col%tabWidth
			sb.WriteString(strings.Repeat(" ", pad))
			col += pad
		}
		s = s[i+1:]
	}
}

func blankCell(bg Color) Cell {
	return Cell{
		Rune:  ' ',
		Width: 1,
		FG:    DefaultColor,
		BG:    bg.toCellColor(),
	}
}

func wideContinuation(fg, bg, underline Color, attrs TextAttr, linkID uint32) Cell {
	return Cell{
		Rune:           0,
		Width:          0,
		FG:             fg,
		BG:             bg,
		UnderlineColor: underline,
		Attrs:          attrs,
		linkID:         linkID,
	}
}

func sameCell(a, b *Cell) bool {
	return a.Rune == b.Rune &&
		a.FG == b.FG &&
		a.BG == b.BG &&
		a.Width == b.Width &&
		a.Attrs == b.Attrs &&
		a.UnderlineColor == b.UnderlineColor &&
		a.linkID == b.linkID &&
		a.Grapheme == b.Grapheme
}

func fillCells(dst []Cell, c Cell) {
	if len(dst) == 0 {
		return
	}
	dst[0] = c
	for filled := 1; filled < len(dst); filled *= 2 {
		copy(dst[filled:], dst[:filled])
	}
}

func clearWideCell(c *Cell) {
	c.Rune, c.Grapheme, c.Width = ' ', "", 1
}

func tintCell(dst *Cell, tint Color, defaults *defaultColors) {
	dst.BG = tint.blendOverToCell(&dst.BG, &defaults.bg)
	if dst.FG.IsSet() {
		dst.FG = tint.blendOverToCell(&dst.FG, &defaults.fg)
	}
}

// defaultColors is what a terminal draws [DefaultColor] in.
type defaultColors struct {
	fg, bg Color
}

func (c Capabilities) defaultColors() defaultColors {
	return defaultColors{fg: c.defaultForeground(), bg: c.defaultBackdrop()}
}

// defaultBackdrop is the terminal's own background if that is known, and otherwise a neutral one for
// its dark or light mode.
func (c Capabilities) defaultBackdrop() Color {
	if c.HasBackground && !c.BackgroundIsDark {
		return concreteRGB(c.BackgroundColor, NeoWhiteSoft)
	}
	return concreteRGB(c.BackgroundColor, NeoGrey)
}

// defaultForeground is the color of text that sets none: the terminal's own if that is known, and
// otherwise one that reads on [Capabilities.defaultBackdrop].
func (c Capabilities) defaultForeground() Color {
	if c.ForegroundColor.IsSet() && !c.ForegroundColor.IsDefault() {
		return RGB(c.ForegroundColor.R, c.ForegroundColor.G, c.ForegroundColor.B)
	}
	if c.defaultBackdrop().Luminance() < 0.5 {
		return RGB(236, 239, 244)
	}
	return RGB(21, 24, 32)
}

func isNarrowRune(r rune) bool {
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

func neverBinds(r rune) bool {
	return r < 0x300 || (r >= 0x370 && r < 0x483) || (r >= 0x2100 && r < 0x2c00) ||
		(r >= 0x3400 && r < 0xa000) || (r >= 0xac00 && r < 0xd7a4) || (r >= 0xe000 && r < 0xf900) ||
		(r >= 0xff61 && r < 0xffa0) || (r >= 0x1fb00 && r < 0x1fc00)
}

func bindsToNeighbor(r rune, memo *[1024]uint32) bool {
	switch {
	case neverBinds(r):
		return false
	case r >= 0x1160 && r < 0x1200, r >= 0xd7b0 && r < 0xd800:
		return true
	}
	slot := &memo[r&1023]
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

func narrowRunePrefix(s string) (r rune, size int) {
	if c := s[0]; c < utf8.RuneSelf {
		if c < 0x20 || c == 0x7f {
			return 0, 0
		}
		r, size = rune(c), 1
	} else {
		r, size = utf8.DecodeRuneInString(s)
		if !isNarrowRune(r) {
			return 0, 0
		}
	}
	if size == len(s) {
		return r, size
	}
	if c := s[size]; c < utf8.RuneSelf {
		if c < 0x20 || c == 0x7f {
			return 0, 0
		}
		return r, size
	}
	if next, _ := utf8.DecodeRuneInString(s[size:]); !isNarrowRune(next) {
		return 0, 0
	}
	return r, size
}

func narrowWidth(s string) (width int, ok bool) {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if c < 0x20 || c == 0x7f {
				return 0, false
			}
			i++
		} else {
			r, size := utf8.DecodeRuneInString(s[i:])
			if !isNarrowRune(r) {
				return 0, false
			}
			i += size
		}
		width++
	}
	return width, true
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
	if r < 0x2E80 {
		return false
	}
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r)
}

func isBreakAfterChar(r rune) bool {
	return r == '-' || r == '/' || r == '\u2010' || r == '\u2013' || r == '\u2014' || r == '\u200b'
}

func canBreakBetween(prev, next rune, hasNonBreakContent bool) bool {
	if isBreakBeforeProhibited(next) || isBreakAfterProhibited(prev) {
		return false
	}
	if isCJKBreakable(prev) || isCJKBreakable(next) {
		return true
	}
	return hasNonBreakContent && isBreakAfterChar(prev) && !isBreakAfterChar(next)
}

func isBreakingSpace(r rune) bool {
	return unicode.IsSpace(r) && r != '\u00a0' && r != '\u2007' && r != '\u202f'
}

func isPurePrintableASCII(s string) bool {
	for i := range len(s) {
		c := s[i]
		if c < 0x20 || c > 0x7E {
			return false
		}
	}
	return true
}

// breakScan is the one rule for where text may break. Fed the clusters of a paragraph in order, it
// tells the segments apart that a line has to keep whole.
type breakScan struct {
	prev    rune
	inWord  bool // prev is part of a segment, not a space.
	content bool // The segment holds more than break characters and opening brackets.
}

// next takes the cluster that starts with r and reports whether it begins a new segment.
func (b *breakScan) next(r rune, space bool) bool {
	if space {
		*b = breakScan{}
		return false
	}
	starts := !b.inWord || canBreakBetween(b.prev, r, b.content)
	b.content = b.content && !starts || !isBreakAfterChar(r) && !isBreakAfterProhibited(r)
	b.prev, b.inWord = r, true
	return starts
}

// textRange is one wrapped line: the positions [from, to) of its paragraph and their width.
type textRange struct{ from, to, width int }

// lineWrapper breaks one paragraph into lines of maxW columns, at the ends of segments if it can and
// between clusters if a segment is wider than a line or chars is set. Spaces at a break are dropped.
type lineWrapper struct {
	maxW  int
	chars bool
	scan  breakScan
	lines []textRange

	from, width int       // The open line and its width up to the last visible cluster.
	gap         int       // The width of the spaces after that cluster.
	inner       bool      // The paragraph is past its leading spaces, which stay on their line.
	brk         textRange // The open line if it ends at the last break,
	next, nextW int       // and the start and width of what then follows. next is 0 without a break.
}

func newLineWrapper(clusters, maxW int, mode TextWrap) lineWrapper {
	return lineWrapper{maxW: maxW, chars: mode == WrapChar, lines: make([]textRange, 0, clusters/maxW+2)}
}

// put adds the cluster at position at, which starts with r and is w columns wide.
func (lw *lineWrapper) put(at, w int, r rune, space bool) {
	if !lw.chars {
		inWord := lw.scan.inWord
		starts := lw.scan.next(r, space)
		if inWord && (starts || space) {
			lw.brk = textRange{lw.from, at, lw.width}
		}
		if space && lw.inner {
			lw.gap += w
			return
		}
		if starts && lw.inner {
			lw.next, lw.nextW = at, 0
		}
		lw.inner = lw.inner || !space
	}
	if lw.next > 0 && lw.width+lw.gap+w > lw.maxW {
		lw.lines = append(lw.lines, lw.brk)
		lw.from, lw.width, lw.gap, lw.next = lw.next, lw.nextW, 0, 0
	}
	if lw.width > 0 && lw.width+w > lw.maxW {
		lw.lines = append(lw.lines, textRange{lw.from, at, lw.width})
		lw.from, lw.width = at, 0
	}
	lw.width += lw.gap + w
	lw.nextW += w
	lw.gap = 0
}

// finish returns the lines of the paragraph, which ends at position end.
func (lw *lineWrapper) finish(end int) []textRange {
	switch {
	case lw.chars || lw.scan.inWord:
		lw.brk = textRange{lw.from, end, lw.width}
	case !lw.inner:
		return []textRange{{}}
	}
	return append(lw.lines, lw.brk)
}

// textTok is one grapheme cluster of a paragraph.
type textTok struct {
	text  string
	w     int
	r     rune
	space bool
	level uint8 // The embedding level of bidirectional text; see [resolveBidi].
	tab   uint8 // 1 for the first of the blanks that a tab was expanded to and 2 for the others.
	st    *Style
}

// source returns what t is in the text it was made from.
func (t *textTok) source() string {
	switch t.tab {
	case 1:
		return "\t"
	case 2:
		return ""
	}
	return t.text
}

// nextCluster splits the first grapheme cluster off s. It starts with r and is w columns wide. state
// is -1 at first, then what the call before returned.
func nextCluster(s string, state int) (cluster, rest string, r rune, w, newState int) {
	if r, size := narrowRunePrefix(s); size > 0 {
		return s[:size], s[size:], r, 1, -1
	}
	cluster, rest, w, newState = uniseg.FirstGraphemeClusterInString(s, state)
	r, _ = utf8.DecodeRuneInString(cluster)
	return cluster, rest, r, w, newState
}

// nextTok is [nextCluster] for wrapping.
func nextTok(s string, state int) (tok textTok, rest string, newState int) {
	tok.text, rest, tok.r, tok.w, newState = nextCluster(s, state)
	tok.space = isBreakingSpace(tok.r) && (len(tok.text) == utf8.RuneLen(tok.r) || tok.r == '\r')
	return tok, rest, newState
}

func joinToks(toks []textTok) string {
	size := 0
	for i := range toks {
		size += len(toks[i].text)
	}
	var sb strings.Builder
	sb.Grow(size)
	for i := range toks {
		sb.WriteString(toks[i].text)
	}
	return sb.String()
}

// tokSpans gathers clusters into spans.
func tokSpans(toks []textTok) []Span {
	var spans []Span
	for len(toks) > 0 {
		n := 1
		for n < len(toks) && toks[n].st == toks[0].st {
			n++
		}
		spans = append(spans, Span{Text: joinToks(toks[:n]), Style: *toks[0].st})
		toks = toks[n:]
	}
	return spans
}

// textLine is one line of a text node: a plain text, or the clusters of a styled or bidirectional one in
// logical order.
type textLine struct {
	text  string
	toks  []textTok
	width int
	bidi  bool          // toks have embedding levels.
	dir   TextDirection // The base direction of the paragraph.
	cut   bool          // The line ends in an ellipsis,
	rest  []textTok     // which stands for these clusters.
	lead  []textTok     // What the text has between the line before and this one: a line break, or the spaces it was wrapped at. Nil for the first line.
}

// ellipsize ends the line in an ellipsis within maxW columns. The mark takes the style of the text
// before it.
func (ln *textLine) ellipsize(maxW int) {
	if ln.cut {
		return
	}
	ln.cut = true
	if ln.toks == nil {
		ln.text, ln.width = cutText(ln.text, maxW-1)
		ln.text += "…"
		ln.width++
		return
	}
	mark := textTok{text: "…", w: 1, r: '…', level: ln.dir.level(), st: &Style{}}
	kept := 0
	ln.width = 1
	for kept < len(ln.toks) && ln.width+ln.toks[kept].w <= maxW {
		ln.width += ln.toks[kept].w
		mark.st = ln.toks[kept].st
		kept++
	}
	ln.toks, ln.rest = ln.toks[:kept:kept], ln.toks[kept:]
	resetTrailing(ln.toks, mark.level)
	ln.toks = append(ln.toks, mark)
}

// visual returns the spans of the line in the order they are drawn in. It reorders toks.
func (ln *textLine) visual() []Span {
	if ln.bidi {
		orderBidi(ln.toks, ln.dir)
	}
	return tokSpans(ln.toks)
}

// columns returns the column of each cluster of the line.
func (ln *textLine) columns() []int {
	order, cols := slices.Clone(ln.toks), make([]int, len(ln.toks))
	for i := range order {
		order[i].w = i // orderBidi leaves w alone.
	}
	if ln.bidi {
		orderBidi(order, ln.dir)
	}
	x := 0
	for i := range order {
		cols[order[i].w] = x
		x += ln.toks[order[i].w].w
	}
	return cols
}

// setLevels gives the clusters of a line the levels they have in the paragraph it was taken from.
func (ln *textLine) setLevels(levels []uint8) {
	kept := ln.toks
	if ln.cut {
		kept = kept[:len(kept)-1]
	}
	ln.bidi = true
	for i := range min(len(kept), len(levels)) {
		kept[i].level = levels[i]
	}
}

// element returns a text node that shows the line on its own as it is in its paragraph.
func (ln *textLine) element(st Style) *Element {
	e := Text(ln.text, st)
	if len(ln.toks) > 0 {
		e = RichText(Props{Style: st}, tokSpans(ln.toks)...)
	}
	p := e.props.(*hostTextPayload)
	p.lead, p.goesOn = joinToks(ln.lead), ln.lead != nil
	if ln.bidi {
		p.props.Style.Direction = ln.dir
		for i := range ln.toks {
			p.levels = append(p.levels, ln.toks[i].level)
		}
	}
	return e
}

// indent returns the free columns before the line in a box w columns wide.
func (ln *textLine) indent(w int, align TextAlign) int {
	free := max(0, w-ln.width)
	switch {
	case align == TextCenter:
		return free / 2
	case align == TextRight, align == TextAuto && ln.dir == DirRTL:
		return free
	}
	return 0
}

// hardBreak is the lead of a line that begins a paragraph.
var hardBreak = []textTok{{text: "\n", r: '\n'}}

// wrapSpans wraps a sequence of inline [Span] runs across maxW columns while preserving per-span
// styles, attributes, and hyperlinks across line breaks. The embedding levels of bidirectional text are
// those it has in its whole paragraph.
func wrapSpans(spans []Span, dir TextDirection, maxW int, mode TextWrap, expandTabs bool) []textLine {
	if maxW <= 0 || len(spans) == 0 {
		return nil
	}
	var lines []textLine
	var toks, lead []textTok
	start, total := 0, 0
	endPara := func() {
		para := toks[start:len(toks):len(toks)]
		ln := textLine{toks: para, width: total, lead: lead}
		ln.bidi = dir == DirRTL || slices.ContainsFunc(para, func(t textTok) bool { return containsRTL(t.text) })
		if ln.bidi {
			ln.dir = resolveBidi(para, dir)
		}
		if total > maxW && (mode == WrapWord || mode == WrapChar) {
			lw, end := newLineWrapper(len(para), maxW, mode), 0
			for i := range para {
				lw.put(i, para[i].w, para[i].r, para[i].space)
			}
			for i, r := range lw.finish(len(para)) {
				if i > 0 {
					ln.lead = para[end:r.from:r.from]
				}
				ln.toks, ln.width, end = para[r.from:r.to:r.to], r.width, r.to
				lines = append(lines, ln)
			}
			if lead = hardBreak; end < len(para) {
				lead = append(para[end:], lead...)
			}
		} else {
			if total > maxW && mode == WrapTruncate {
				ln.ellipsize(maxW)
			}
			lines, lead = append(lines, ln), hardBreak
		}
		start, total = len(toks), 0
	}
	for i := range spans {
		for idx, part := range strings.Split(spans[i].Text, "\n") {
			if idx > 0 {
				endPara()
			}
			for state := -1; part != ""; {
				var tok textTok
				tok, part, state = nextTok(part, state)
				tok.st = &spans[i].Style
				if expandTabs && tok.text == "\t" {
					tok.text, tok.r, tok.w, tok.tab = " ", ' ', 1, 1
					for range textTabWidth - 1 - total%textTabWidth {
						toks = append(toks, tok)
						total, tok.tab = total+1, 2
					}
				}
				toks = append(toks, tok)
				total += tok.w
			}
		}
	}
	endPara()
	return lines
}

func newBuffer(w, h int) *Buffer {
	w = max(0, w)
	h = max(0, h)
	b := &Buffer{
		Width:     w,
		Height:    h,
		Cells:     make([]Cell, w*h),
		dirtyRows: make([]bool, h),
		clip:      Rect{W: w, H: h},
	}
	b.clear(DefaultColor)
	return b
}

func (b *Buffer) resize(w, h int) {
	w = max(0, w)
	h = max(0, h)
	total := w * h
	if cap(b.Cells) >= total {
		b.Cells = b.Cells[:total]
	} else {
		b.Cells = make([]Cell, total)
	}
	if cap(b.dirtyRows) >= h {
		b.dirtyRows = b.dirtyRows[:h]
	} else {
		b.dirtyRows = make([]bool, h)
	}
	b.Width = w
	b.Height = h
	b.clipStack = b.clipStack[:0]
	b.clip = Rect{W: w, H: h}
	b.clear(DefaultColor)
}

func (b *Buffer) clear(bg Color) {
	fillCells(b.Cells, blankCell(bg))
	b.resetFrame()
}

func (b *Buffer) resetFrame() {
	for i := range b.dirtyRows {
		b.dirtyRows[i] = true
	}
	b.externalDirty = false
	b.clipStack = b.clipStack[:0]
	b.clip = Rect{W: b.Width, H: b.Height}
	clear(b.images)
	b.images = b.images[:0]
	b.imgIdx.n = -1
	b.backed = b.backed[:0]
	b.links = b.links[:0]
	clear(b.linkMap)
	b.retainToken, b.paintScope = 0, paintScope{}
}

const maxRetainedLinks = 1024

func (b *Buffer) retain() uint64 {
	if len(b.links) > maxRetainedLinks {
		b.retainToken = 0
		return 0
	}
	b.retainSeq++
	b.retainToken = b.retainSeq
	return b.retainToken
}

func (b *Buffer) retained(token uint64) bool {
	return token != 0 && b.retainToken == token
}

func (b *Buffer) beginRegion(r Rect, bg Color) Rect {
	b.clipStack = b.clipStack[:0]
	b.clip = Rect{W: b.Width, H: b.Height}
	b.regionActive, b.regionCut, b.regionRead = false, false, Rect{}
	r = r.Intersect(b.clip)
	if r.Empty() {
		b.clip = Rect{}
		b.region, b.regionActive = Rect{}, true
		return Rect{}
	}
	// Rebuild whole intersecting placements so their source coordinates, IDs
	// and stacking order survive a clipped paint, and everything painted by
	// the cells beneath it that are in r. Preserve all others.
	for {
		before := r
		for _, img := range b.images {
			if !r.Intersect(img.rect).Empty() {
				r = r.Union(img.rect)
			}
		}
		for _, p := range b.backed {
			if !r.Intersect(p.on).Empty() {
				r = r.Union(p.all)
			}
		}
		x0, x1 := r.X, r.X+r.W
		for y := r.Y; y < r.Y+r.H; y++ {
			rowBase := y * b.Width
			if x0 > 0 && b.Cells[rowBase+x0].Width == 0 && b.Cells[rowBase+x0-1].Width == 2 {
				x0--
			}
			if x1 < b.Width && b.Cells[rowBase+x1].Width == 0 && b.Cells[rowBase+x1-1].Width == 2 {
				x1++
			}
		}
		r.X, r.W = x0, x1-x0
		if before == r {
			break
		}
	}
	kept := b.images[:0]
	for _, img := range b.images {
		if r.Intersect(img.rect).Empty() {
			kept = append(kept, img)
		}
	}
	if len(kept) != len(b.images) {
		clear(b.images[len(kept):])
		b.images, b.imgIdx.n = kept, -1
	}
	b.backed = slices.DeleteFunc(b.backed, func(p backedPaint) bool { return !r.Intersect(p.on).Empty() })
	x0, x1 := r.X, r.X+r.W
	first := b.Cells[r.Y*b.Width+x0 : r.Y*b.Width+x1]
	fillCells(first, blankCell(bg))
	b.dirtyRows[r.Y] = true
	for y := r.Y + 1; y < r.Y+r.H; y++ {
		copy(b.Cells[y*b.Width+x0:y*b.Width+x1], first)
		b.dirtyRows[y] = true
	}
	b.clip = r
	b.region, b.regionActive = r, true
	return r
}

func (b *Buffer) endRegion() Rect {
	r, grown := b.region, false
	if b.regionCut {
		r.X--
		r.W += 2
		grown = true
	}
	if !b.regionRead.Empty() {
		r = r.Union(b.regionRead)
		grown = true
	}
	b.clipStack = b.clipStack[:0]
	b.clip = Rect{W: b.Width, H: b.Height}
	b.regionActive, b.regionCut, b.regionRead = false, false, Rect{}
	if !grown {
		return Rect{}
	}
	return r.Intersect(b.clip)
}

// blitRect copies region from src, a buffer of the same size without images.
func (b *Buffer) blitRect(src *Buffer, region Rect) {
	vis := region.Intersect(b.clip)
	if vis.Empty() {
		return
	}
	relink := len(src.links) > 0
	x0, x1 := vis.X, vis.X+vis.W
	if x0 > b.clip.X {
		x0--
	}
	if x1 < b.clip.X+b.clip.W {
		x1++
	}
	for y := vis.Y; y < vis.Y+vis.H; y++ {
		rowBase := y * b.Width
		copy(b.Cells[rowBase+x0:rowBase+x1], src.Cells[rowBase+x0:rowBase+x1])
		if relink {
			for i := rowBase + x0; i < rowBase+x1; i++ {
				if c := &b.Cells[i]; c.linkID != 0 {
					c.linkID = b.internLink(src.linkURL(c.linkID))
				}
			}
		}
		b.repairWideBoundary(rowBase, x0)
		b.repairWideBoundary(rowBase, x1)
		b.dirtyRows[y] = true
	}
}

func (b *Buffer) repairWideBoundary(rowBase, x int) {
	if x > 0 {
		if left := &b.Cells[rowBase+x-1]; left.Width == 2 && (x >= b.Width || b.Cells[rowBase+x].Width != 0) {
			clearWideCell(left)
		}
	}
	if x < b.Width {
		if right := &b.Cells[rowBase+x]; right.Width == 0 && (x == 0 || b.Cells[rowBase+x-1].Width != 2) {
			clearWideCell(right)
		}
	}
}

func (b *Buffer) pushClip(r Rect) {
	b.clipStack = append(b.clipStack, b.clip)
	b.clip = b.clip.Intersect(r)
}

func (b *Buffer) popClip() {
	if n := len(b.clipStack); n > 0 {
		b.clip = b.clipStack[n-1]
		b.clipStack = b.clipStack[:n-1]
	}
}

func (b *Buffer) clipRect() Rect { return b.clip }

// linkTable numbers the hyperlinks of cells from 1.
type linkTable struct {
	links   []string
	linkMap map[string]uint32
}

func (b *linkTable) internLink(url string) uint32 {
	if url == "" {
		return 0
	}
	if id, ok := b.linkMap[url]; ok {
		return id
	}
	if b.linkMap == nil {
		b.linkMap = make(map[string]uint32, 16)
	}
	b.links = append(b.links, url)
	id := uint32(len(b.links))
	b.linkMap[url] = id
	return id
}

func (b *linkTable) linkURL(id uint32) string {
	if id == 0 || int(id) > len(b.links) {
		return ""
	}
	return b.links[id-1]
}

func (b *Buffer) bgOr(x, y int, fallback Color) Color {
	if bg := b.At(x, y).BG; bg.IsSet() && !bg.IsDefault() {
		return bg
	}
	return fallback
}

// blockQuadrants returns the quadrants of a cell that r fills: 1 top left, 2 top right, 4 bottom left and 8
// bottom right.
func blockQuadrants(r rune) uint8 {
	switch r {
	case '▘':
		return 1
	case '▝':
		return 2
	case '▀':
		return 1 | 2
	case '▖':
		return 4
	case '▌':
		return 1 | 4
	case '▗':
		return 8
	case '▐':
		return 2 | 8
	case '▄':
		return 4 | 8
	}
	return 0
}

// blockGlyph returns the block that fills quadrants.
func blockGlyph(quadrants uint8) rune {
	return [16]rune{' ', '▘', '▝', '▀', '▖', '▌', '▞', '▛', '▗', '▚', '▐', '▜', '▄', '▙', '▟', '█'}[quadrants&15]
}

// besideBlock returns the color that the cell at x, y shows where glyph, a block about to be drawn over it,
// leaves it uncovered. A cell has room for one such color. Where the edge of a surface below crosses that
// part, it is the surface rather than its shadow, which would else reach past the edge.
func (b *Buffer) besideBlock(x, y int, glyph rune, fallback Color) Color {
	bg := b.bgOr(x, y, fallback)
	c := b.At(x, y)
	block := blockQuadrants(c.Rune)
	if block == 0 || c.Grapheme != "" || !c.FG.IsSet() || c.FG.IsDefault() {
		return bg
	}
	open := ^blockQuadrants(glyph) & 15
	inFG, inBG := bits.OnesCount8(open&block), bits.OnesCount8(open&^block)
	if inFG > inBG || inFG == inBG && bg.Luminance() < fallback.Luminance() {
		return c.FG
	}
	return bg
}

func (b *Buffer) notePlacement(r Rect) {
	if b.regionActive {
		r = r.Intersect(Rect{W: b.Width, H: b.Height})
		if r.Intersect(b.region) != r {
			b.regionRead = b.regionRead.Union(r)
		}
	}
}

// layerCache keeps what painting a layer did to a buffer, and all that it depended on, so that it
// can be done again without painting. Rects are relative to the layer's.
type layerCache struct {
	linkTable
	caps Capabilities
	fg   Color

	rect, target Rect // The layer, and the buffer it was painted into; not relative.
	clip         Rect // The part of the layer that was visible.
	edge         Rect // clip and a column on either side, where it may split wide characters.
	reads        Rect // Bounds the cells outside clip that were read.

	under, painted, around []Cell // edge before and after, and reads.

	before, after []placement // All images if whole, and otherwise only the new ones.
	whole         bool        // The layer changed images it was painted over.
	backed        []backedPaint
	cursor        cursorState

	outer              paintScope
	backedAt, imagesAt int
}

func (r Rect) moved(dx, dy int) Rect {
	return Rect{X: r.X + dx, Y: r.Y + dy, W: r.W, H: r.H}
}

// place returns the clip and edge of a layer at r in buf.
func (l *layerCache) place(buf *Buffer, r Rect) (clip, edge Rect) {
	clip = buf.clip.Intersect(r)
	edge = clip.Inset(XY(-1, 0)).Intersect(Rect{W: buf.Width, H: buf.Height})
	return clip.moved(-r.X, -r.Y), edge.moved(-r.X, -r.Y)
}

// holds reports whether painting the layer at r into buf would do what l recorded.
func (l *layerCache) holds(buf *Buffer, r Rect, fg Color) bool {
	clip, edge := l.place(buf, r)
	if l.caps != buf.Caps || l.fg != fg || l.clip != clip || l.edge != edge || l.rect.W != r.W || l.rect.H != r.H {
		return false
	}
	if l.whole || len(l.after) > 0 || !l.reads.Empty() {
		if l.rect != r || l.target != (Rect{W: buf.Width, H: buf.Height}) {
			return false
		}
	}
	if l.whole {
		if !slices.Equal(l.before, buf.images) {
			return false
		}
	} else if buf.imagesTouch(clip.moved(r.X, r.Y)) {
		return false
	}
	return l.same(buf, edge.moved(r.X, r.Y), l.under, Rect{}) &&
		l.same(buf, l.reads.moved(r.X, r.Y), l.around, edge.moved(r.X, r.Y))
}

// same reports whether the cells of buf in r, except those in skip, are the saved ones.
func (l *layerCache) same(buf *Buffer, r Rect, saved []Cell, skip Rect) bool {
	for i := range saved {
		x, y := r.X+i%r.W, r.Y+i/r.W
		if skip.Contains(x, y) {
			continue
		}
		c, s := buf.Cells[y*buf.Width+x], &saved[i]
		if (c.linkID != 0 || s.linkID != 0) && buf.linkURL(c.linkID) != l.linkURL(s.linkID) {
			return false
		}
		c.linkID = s.linkID
		if !sameCell(&c, s) {
			return false
		}
	}
	return true
}

// save copies the cells of buf in r to dst.
func (l *layerCache) save(dst []Cell, buf *Buffer, r Rect) []Cell {
	dst = dst[:0]
	for y := r.Y; y < r.Bottom(); y++ {
		for _, c := range buf.Cells[y*buf.Width+r.X : y*buf.Width+r.Right()] {
			if c.linkID != 0 {
				c.linkID = l.internLink(buf.linkURL(c.linkID))
			}
			dst = append(dst, c)
		}
	}
	return dst
}

// begin starts recording what is painted into buf as a layer at r, until end is called.
func (l *layerCache) begin(buf *Buffer, r Rect, fg Color) {
	l.caps, l.fg, l.rect, l.target = buf.Caps, fg, r, Rect{W: buf.Width, H: buf.Height}
	l.links = l.links[:0]
	clear(l.linkMap)
	l.clip, l.edge = l.place(buf, r)
	l.under = l.save(l.under, buf, l.edge.moved(r.X, r.Y))
	l.before = nil
	if l.whole = buf.imagesTouch(l.clip.moved(r.X, r.Y)); l.whole {
		l.before = slices.Clone(buf.images)
	}
	l.outer, l.backedAt, l.imagesAt = buf.paintScope, len(buf.backed), len(buf.images)
	buf.pushClip(r)
	buf.paintScope = paintScope{regionActive: true, region: buf.clip, layering: true}
}

func (l *layerCache) end(buf *Buffer, cursor cursorState) {
	r, inner := l.rect, buf.paintScope
	buf.paintScope = l.outer
	buf.popClip()
	l.painted = l.save(l.painted, buf, l.edge.moved(r.X, r.Y))
	// Nothing outside edge has changed since it was read.
	reads := inner.regionRead.Intersect(l.target)
	l.around = l.save(l.around, buf, reads)
	l.reads = reads.moved(-r.X, -r.Y)
	if l.whole {
		l.imagesAt = 0
	}
	l.after = slices.Clone(buf.images[l.imagesAt:])
	l.backed = l.backed[:0]
	for _, p := range buf.backed[l.backedAt:] {
		l.backed = append(l.backed, backedPaint{on: p.on.moved(-r.X, -r.Y), all: p.all.moved(-r.X, -r.Y)})
	}
	l.cursor = cursor
	l.cursor.X -= r.X
	l.cursor.Y -= r.Y
	buf.notePlacement(reads)
}

// replay does to buf what was recorded, with the layer at r.
func (l *layerCache) replay(buf *Buffer, r Rect) {
	l.rect = r
	edge := l.edge.moved(r.X, r.Y)
	for i, c := range l.painted {
		if c.linkID != 0 {
			c.linkID = buf.internLink(l.linkURL(c.linkID))
		}
		buf.Cells[(edge.Y+i/edge.W)*buf.Width+edge.X+i%edge.W] = c
	}
	for y := edge.Y; y < edge.Bottom(); y++ {
		buf.dirtyRows[y] = true
	}
	if l.whole {
		buf.images, buf.imgIdx.n = slices.Replace(buf.images, 0, len(buf.images), l.after...), -1
	} else {
		for _, p := range l.after {
			idx := buf.imageIndex()
			buf.images = append(buf.images, p)
			idx.appended(buf.images)
		}
	}
	for _, p := range l.backed {
		buf.backed = append(buf.backed, backedPaint{on: p.on.moved(r.X, r.Y), all: p.all.moved(r.X, r.Y)})
	}
	buf.notePlacement(l.reads.moved(r.X, r.Y))
}

func (b *Buffer) imagesTouch(r Rect) bool {
	return slices.ContainsFunc(b.images, func(p placement) bool { return !p.rect.Intersect(r).Empty() })
}

// noteBacked records a [backedPaint].
func (b *Buffer) noteBacked(on, all Rect) {
	b.notePlacement(on)
	b.backed = append(b.backed, backedPaint{on: on, all: all.Intersect(Rect{W: b.Width, H: b.Height})})
}

func (b *Buffer) noteRegionRead(x, y int) {
	b.regionRead = b.regionRead.Union(Rect{X: x, Y: y, W: 1, H: 1})
}

func (b *Buffer) setCell(x, y int, c Cell) {
	if !b.clip.Contains(x, y) {
		if b.regionActive && c.Width == 2 && x >= 0 && x == b.region.X-1 && y >= b.region.Y && y < b.region.Y+b.region.H {
			b.regionCut = true
		}
		return
	}
	idx := y*b.Width + x
	existing := b.Cells[idx]

	if existing.Width == 0 && x > 0 && b.Cells[idx-1].Width == 2 {
		clearWideCell(&b.Cells[idx-1])
	}
	if existing.Width == 2 && x+1 < b.Width && b.Cells[idx+1].Width == 0 {
		clearWideCell(&b.Cells[idx+1])
	}

	if !c.BG.IsSet() {
		c.BG = existing.BG
	} else if !c.BG.IsOpaque() {
		backdrop := b.Caps.defaultBackdrop()
		c.BG = c.BG.drawnAs(backdrop).blendOverToCell(&existing.BG, &backdrop)
	} else {
		c.BG = c.BG.toCellColor()
	}

	if !c.FG.IsSet() {
		c.FG = existing.FG
	} else if !c.FG.IsOpaque() && c.BG.IsOpaque() {
		defaults := b.Caps.defaultColors()
		c.FG = c.FG.drawnAs(defaults.fg).blendOverToCell(&c.BG, &defaults.bg)
	} else {
		c.FG = c.FG.toCellColor()
	}
	c.UnderlineColor = c.UnderlineColor.toCellColor()

	if c.Width == 0 && c.Rune == 0 && c.Grapheme == "" {
		c.Rune = ' '
		c.Width = 1
	}

	b.Cells[idx] = c
	b.dirtyRows[y] = true

	if c.Width == 2 {
		if x+1 < b.Width && b.clip.Contains(x+1, y) {
			nextIdx := idx + 1
			if b.Cells[nextIdx].Width == 2 && x+2 < b.Width {
				clearWideCell(&b.Cells[nextIdx+1])
			}
			b.Cells[nextIdx] = wideContinuation(c.FG, c.BG, c.UnderlineColor, c.Attrs, c.linkID)
		} else {
			clearWideCell(&b.Cells[idx])
			if b.regionActive && x+1 == b.region.X+b.region.W && x+1 < b.Width {
				b.regionCut = true
			}
		}
	}
}

func (b *Buffer) setRune(x, y int, ch rune, fg, bg Color) {
	b.setCell(x, y, Cell{Rune: ch, Width: 1, FG: fg, BG: bg})
}

// A rail can cross multiple backing surfaces. Normalize its ink and clip
// once per run, keeping each cell's background and repairing wide boundaries.
func (b *Buffer) rail(x, y, width int, ink Color) {
	r := Rect{x, y, width, 1}.Intersect(b.clip)
	if r.Empty() {
		return
	}
	if !ink.IsOpaque() {
		for i := r.X; i < r.X+r.W; i++ {
			b.setRune(i, y, '━', ink, NoColor)
		}
		return
	}
	base := y * b.Width
	b.splitWideAtEdges(base, r.X, r.X+r.W)
	b.dirtyRows[y] = true
	cell := Cell{Rune: '━', Width: 1, FG: ink.toCellColor()}
	row := b.Cells[base+r.X : base+r.X+r.W]
	for i := range row {
		cell.BG = row[i].BG
		row[i] = cell
	}
}

func (b *Buffer) fillRect(r Rect, bg Color, ch rune) {
	ir := r.Intersect(b.clip)
	if ir.Empty() {
		return
	}
	if bg.IsSet() && bg.IsOpaque() {
		if ch == 0 {
			ch = ' '
		}
		cell := Cell{
			Rune:  ch,
			Width: 1,
			FG:    DefaultColor,
			BG:    bg.toCellColor(),
		}
		firstStart := ir.Y*b.Width + ir.X
		b.splitWideAtEdges(firstStart-ir.X, ir.X, ir.X+ir.W)
		firstRow := b.Cells[firstStart : firstStart+ir.W]
		fillCells(firstRow, cell)
		b.dirtyRows[ir.Y] = true
		for y := ir.Y + 1; y < ir.Y+ir.H; y++ {
			b.dirtyRows[y] = true
			b.splitWideAtEdges(y*b.Width, ir.X, ir.X+ir.W)
			start := y*b.Width + ir.X
			copy(b.Cells[start:start+ir.W], firstRow)
		}
		return
	}
	preserveGlyph := ch == 0 && bg.IsSet() && !bg.IsOpaque()
	if ch == 0 && !preserveGlyph {
		ch = ' '
	}
	defaults := b.Caps.defaultColors()
	bg = bg.drawnAs(defaults.bg).toCellColor()
	for y := ir.Y; y < ir.Y+ir.H; y++ {
		rowBase := y * b.Width
		b.dirtyRows[y] = true
		row := b.Cells[rowBase+ir.X : rowBase+ir.X+ir.W]
		if preserveGlyph {
			var in, out Cell // The last cell that was tinted.
			for i := range row {
				c := &row[i]
				if c.BG != in.BG || c.FG != in.FG || i == 0 {
					in = *c
					tintCell(c, bg, &defaults)
					out = *c
					continue
				}
				c.FG, c.BG = out.FG, out.BG
			}
			continue
		}
		b.splitWideAtEdges(rowBase, ir.X, ir.X+ir.W)
		for i := range row {
			row[i] = Cell{Rune: ch, Width: 1, FG: DefaultColor, BG: bg.blendOverToCell(&row[i].BG, &defaults.bg)}
		}
	}
	if preserveGlyph && len(b.images) > 0 {
		b.tintImagesInRect(ir, bg)
	}
}

func (b *Buffer) splitWideAtEdges(rowBase, x0, x1 int) {
	if x0 > 0 && x0 < b.Width && b.Cells[rowBase+x0].Width == 0 && b.Cells[rowBase+x0-1].Width == 2 {
		clearWideCell(&b.Cells[rowBase+x0-1])
	}
	if x1 > 0 && x1 < b.Width && b.Cells[rowBase+x1].Width == 0 && b.Cells[rowBase+x1-1].Width == 2 {
		clearWideCell(&b.Cells[rowBase+x1])
	}
}

func (b *Buffer) drawShadow(r Rect, shadowColor Color) {
	if r.Empty() || !shadowColor.IsSet() {
		return
	}
	b.fillRect(Rect{X: r.X + r.W, Y: r.Y + 1, W: 1, H: r.H}, shadowColor, 0)
	b.fillRect(Rect{X: r.X + 1, Y: r.Y + r.H, W: r.W - 1, H: 1}, shadowColor, 0)
}

// textPen is how a run of text is drawn. Its color is fg, unless from and to are both set: then it
// fades between them over fadeW columns, of which the text starts at column fadeAt.
type textPen struct {
	fg, bg, underline, from, to *Color
	fadeAt, fadeW               int
	attrs                       TextAttr
	linkID                      uint32
}

// drawText draws the first line of s and returns the columns it took, at most maxW. Clusters without
// a width take no cell.
func (b *Buffer) drawText(x, y, maxW int, s string, pen *textPen) int {
	if maxW <= 0 || s == "" || y < b.clip.Y || y >= b.clip.Y+b.clip.H {
		return 0
	}
	fg, bg := pen.fg, pen.bg
	cell := Cell{
		Width:          1,
		FG:             fg.toCellColor(),
		BG:             bg.toCellColor(),
		UnderlineColor: pen.underline.toCellColor(),
		Attrs:          pen.attrs,
		linkID:         pen.linkID,
	}
	ascii := isPurePrintableASCII(s)
	if !ascii {
		s, _, _ = strings.Cut(s, "\n")
	}
	var fade okLabGradient
	if pen.from.IsSet() && pen.to.IsSet() {
		ink := b.Caps.defaultForeground()
		fade = okLabGradient{toOKLabStop(pen.from.drawnAs(ink)), toOKLabStop(pen.to.drawnAs(ink))}
	}
	put := func(col int, r rune, grapheme string, w int) {
		sc := cell
		sc.FG, sc.BG, sc.Rune, sc.Grapheme, sc.Width = *fg, *bg, r, grapheme, uint8(w)
		if fade != nil {
			sc.FG = fade.at(float64(pen.fadeAt+col) / float64(max(1, pen.fadeW-1)))
		}
		b.setCell(x+col, y, sc)
	}

	// A narrow cell over a narrow cell in opaque colors needs no blending and no repair.
	direct := fade == nil && fg.IsSet() && fg.IsOpaque() && (!bg.IsSet() || bg.IsOpaque())
	keepBG, dirty := !bg.IsSet(), false
	row := b.Cells[y*b.Width : (y+1)*b.Width]
	first, end := max(0, b.clip.X-x), min(maxW, b.clip.X+b.clip.W-x)
	narrow := func(col int, r rune) {
		dst := &row[x+col]
		if !direct || dst.Width != 1 {
			put(col, r, "", 1)
			return
		}
		if !keepBG {
			dst.BG = cell.BG
		}
		dst.Rune, dst.Grapheme = r, ""
		dst.FG = cell.FG // Not in one assignment with the next, which copies both twice.
		dst.UnderlineColor = cell.UnderlineColor
		dst.Attrs, dst.linkID = cell.Attrs, cell.linkID
		dirty = true
	}

	col := 0
	if ascii {
		col = min(len(s), maxW)
		for i := first; i < min(col, end); i++ {
			narrow(i, rune(s[i]))
		}
		s = ""
	}
	for state := -1; s != ""; {
		var cluster string
		var r rune
		var w int
		cluster, s, r, w, state = nextCluster(s, state)
		if col+w > maxW {
			break
		}
		switch grapheme := ""; {
		case w == 0:
		case w == 1 && len(cluster) == utf8.RuneLen(r):
			if col >= first && col < end {
				narrow(col, r)
			}
		default:
			if len(cluster) != utf8.RuneLen(r) {
				if isPlainText(cluster) {
					grapheme = cluster
				} else {
					r, w = utf8.RuneError, 1
				}
			}
			put(col, r, grapheme, w)
		}
		col += w
	}
	if dirty {
		b.dirtyRows[y] = true
	}
	return col
}

// drawTruncatedNarrowSpans paints a known-overflowing single-line span run
// where every rune occupies one cell, attaching mark to the last visible span
// so it inherits attributes, OKLab gradients, and OSC 8 links without mutating
// the caller's spans.
func (b *Buffer) drawTruncatedNarrowSpans(x, y, maxW int, spans []Span, base *Style, fg Color, mark string) {
	if maxW <= 1 {
		b.drawSpansLine(x, y, 0, maxW, []Span{{Text: mark}}, base, fg)
		return
	}
	left := maxW - 1
	for i := range spans {
		text := spans[i].Text
		for end := 0; end < len(text); {
			_, size := utf8.DecodeRuneInString(text[end:])
			end += size
			left--
			if left == 0 {
				col := b.drawSpansLine(x, y, 0, maxW, spans[:i], base, fg)
				tail := Span{Text: text[:end] + mark, Style: spans[i].Style}
				b.drawSpansLine(x, y, col, maxW, []Span{tail}, base, fg)
				return
			}
		}
	}
}

// drawSpansLine draws spans from column col of the line at x on, which is width columns wide, and returns
// the column it ends at. What a span leaves unset comes from base, then from fg. A gradient of base
// fades over the whole line, one of a span over its text.
func (b *Buffer) drawSpansLine(x, y, col, width int, spans []Span, base *Style, fg Color) int {
	for i := range spans {
		st := &spans[i].Style
		pen := textPen{
			fg:        firstSet(firstSet(&st.FG, &base.FG), &fg),
			bg:        firstSet(&st.BG, &base.BG),
			underline: firstSet(&st.UnderlineColor, &base.UnderlineColor),
			from:      &base.GradientFrom,
			to:        &base.GradientTo,
			fadeAt:    col,
			fadeW:     width,
			attrs:     base.Attrs | st.Attrs,
			linkID:    b.internLink(cmp.Or(st.LinkURL, base.LinkURL)),
		}
		if st.GradientFrom.IsSet() || st.GradientTo.IsSet() {
			pen.from, pen.to = firstSet(&st.GradientFrom, pen.from), firstSet(&st.GradientTo, pen.to)
			pen.fadeAt, pen.fadeW = 0, min(StringWidth(spans[i].Text), width-col)
		}
		col += b.drawText(x+col, y, width-col, spans[i].Text, &pen)
	}
	return col
}

func firstSet(a, b *Color) *Color {
	if a.IsSet() {
		return a
	}
	return b
}

func sanitizeBorderRune(r rune) rune {
	if r == 0 || r == ' ' {
		return ' '
	}
	if isNarrowRune(r) {
		return r
	}
	if r < 0x20 || (r >= 0x7f && r < 0xa0) || !utf8.ValidRune(r) {
		return ' '
	}
	if uniseg.StringWidth(string(r)) != 1 {
		return ' '
	}
	return r
}

func borderPerimeterLen(w, h int) int {
	if w <= 1 {
		return max(1, h)
	}
	if h <= 1 {
		return w
	}
	return 2*(w+h) - 4
}

// frameStrips returns the parts of r around inner, a rect inside it: the rows above and
// below, then what is to its left and right.
func frameStrips(r, inner Rect) [4]Rect {
	return [4]Rect{
		{X: r.X, Y: r.Y, W: r.W, H: inner.Y - r.Y},
		{X: r.X, Y: inner.Bottom(), W: r.W, H: r.Bottom() - inner.Bottom()},
		{X: r.X, Y: inner.Y, W: inner.X - r.X, H: inner.H},
		{X: inner.Right(), Y: inner.Y, W: r.Right() - inner.Right(), H: inner.H},
	}
}

// eachEdge calls fn for every cell of the outline of r inside clip, with the sides of r the
// cell is on: two for a corner, and opposite ones where r is a single row or column.
func eachEdge(r, clip Rect, fn func(x, y int, side BorderSides)) {
	clip = clip.Intersect(r)
	for _, s := range frameStrips(r, r.InsetAll(1)) {
		s = s.Intersect(clip)
		for y := s.Y; y < s.Bottom(); y++ {
			for x := s.X; x < s.Right(); x++ {
				var side BorderSides
				if y == r.Y {
					side |= BorderTop
				}
				if y == r.Bottom()-1 {
					side |= BorderBottom
				}
				if x == r.X {
					side |= BorderLeft
				}
				if x == r.Right()-1 {
					side |= BorderRight
				}
				fn(x, y, side)
			}
		}
	}
}

// glyphs returns what b draws in each cell, by the sides the cell is on.
func (b Border) glyphs() [13]rune {
	out := [13]rune{
		BorderTop: b.Top, BorderRight: b.Right, BorderBottom: b.Bottom, BorderLeft: b.Left,
		BorderTop | BorderLeft: b.TopLeft, BorderTop | BorderRight: b.TopRight,
		BorderBottom | BorderLeft: b.BottomLeft, BorderBottom | BorderRight: b.BottomRight,
	}
	for i, ch := range out {
		out[i] = sanitizeBorderRune(ch)
	}
	return out
}

// drawBorder draws the given sides of border g around r, each cell in the color ink gives it. The
// cells keep their background; those without one get under.
func (b *Buffer) drawBorder(r Rect, g Border, sides BorderSides, under Color, ink func(x, y int, side BorderSides) Color) {
	glyphs := g.glyphs()
	if g == borderInset && !b.Caps.drawsInsetCorners() {
		g.TopLeft, g.BottomLeft, g.TopRight, g.BottomRight = g.Left, g.Left, g.Right, g.Right
		glyphs = g.glyphs()
	}
	eachEdge(r, b.clip, func(x, y int, side BorderSides) {
		if sides != BorderAll {
			side &= sides
		}
		if side&BorderTop != 0 {
			side &^= BorderBottom
		}
		if side&BorderLeft != 0 {
			side &^= BorderRight
		}
		if side == 0 {
			return
		}
		bg := under
		if cur := b.Cells[y*b.Width+x].BG; cur.IsSet() && !cur.IsDefault() {
			bg = NoColor
		}
		b.setRune(x, y, glyphs[side], ink(x, y, side), bg)
	})
}

// borderTitle returns the title in the border of a classic box at r, with a space on both sides, and the
// column it begins at. The line is empty if the box shows none.
func borderTitle(r Rect, st *Style) (title textLine, x int) {
	row := r.Inset(st.borderInsets())
	if st.BorderTitle == "" || !st.BorderSides.HasTop() || row.W < 3 {
		return textLine{}, 0
	}
	text, _, _ := strings.Cut(StripANSI(st.BorderTitle), "\n")
	title = wrapSpans([]Span{{Text: " " + text + " "}}, st.Direction, row.W, WrapTruncate, false)[0]
	x = row.X + 1
	switch {
	case st.BorderTitleAlign == TextCenter:
		x = row.X + (row.W-title.width)/2
	case st.BorderTitleAlign == TextRight, st.BorderTitleAlign == TextAuto && title.dir == DirRTL:
		x = row.Right() - 1 - title.width
	}
	return title, max(row.X, min(x, row.Right()-title.width))
}

// drawBoxBorder draws the border and title of a classic box at r. A side without a color of its
// own shows st's gradient, which runs clockwise from the top left corner, or fg.
func (b *Buffer) drawBoxBorder(r Rect, st *Style, fg Color) {
	if r.Empty() {
		return
	}
	const maxExtent = 1 << 30
	r.W, r.H = min(r.W, maxExtent), min(r.H, maxExtent)
	grad := make(okLabGradient, 0, 8)
	for _, c := range st.BorderGradient {
		grad = append(grad, toOKLabStop(c.drawnAs(b.Caps.defaultForeground())))
	}
	perim := borderPerimeterLen(r.W, r.H)
	step := 1.0 / float64(max(1, perim-1))
	b.drawBorder(r, st.Border, st.BorderSides, NoColor, func(x, y int, side BorderSides) Color {
		for _, i := range [...]int{0, 2, 3, 1} { // A corner is part of its row first.
			if c := st.BorderColors[i]; side&(1<<i) != 0 && c.IsSet() {
				return c
			}
		}
		if len(grad) == 0 {
			return fg
		}
		at := x - r.X
		switch {
		case side&BorderTop != 0, side&BorderBottom != 0 && r.H == 1:
		case side&BorderRight != 0:
			at = r.W - 1 + y - r.Y
		case side&BorderBottom != 0:
			at = r.W - 1 + r.H - 1 + r.Right() - 1 - x
		case r.W == 1:
			at = y - r.Y
		default:
			at = 2*(r.W-1) + r.H - 1 + r.Bottom() - 1 - y
		}
		return grad.at(float64(((at+st.BorderGradientOffset)%perim+perim)%perim) * step)
	})

	title, x := borderTitle(r, st)
	b.drawText(x, r.Y, title.width, joinSpanText(title.visual()), &textPen{
		fg:        firstSet(firstSet(&st.FG, &st.BorderColors[0]), &fg),
		bg:        &NoColor,
		underline: &NoColor,
		from:      &NoColor,
		to:        &NoColor,
		attrs:     AttrBold,
	})
}

// kittyUnderlayBaseZ is the base Kitty z-index for underlay placements that draw
// above cell backgrounds and beneath terminal text (-2^30 <= z < 0 per Kitty spec).
const kittyUnderlayBaseZ int32 = -1 << 20

func (b *Buffer) blankCellsPreserveBG(vis Rect) {
	if vis.Empty() {
		return
	}
	for cy := vis.Y; cy < vis.Y+vis.H; cy++ {
		rowBase := cy * b.Width
		b.dirtyRows[cy] = true
		b.splitWideAtEdges(rowBase, vis.X, vis.X+vis.W)
		row := b.Cells[rowBase+vis.X : rowBase+vis.X+vis.W]
		for i := range row {
			c := &row[i]
			*c = Cell{Rune: ' ', Width: 1, FG: DefaultColor, BG: c.BG}
		}
	}
}

// drawImage renders an immutable [Framebuffer] with its precomputed ContentHash and opacity. An
// underlay gets a negative Kitty z-index, above cell backgrounds and beneath terminal text, and
// leaves the cells it covers as they are.
func (b *Buffer) drawImage(id uint32, rect Rect, img *Framebuffer, hash uint64, opaque bool, mode GraphicsMode, underlay bool) {
	if !img.valid() || rect.Empty() {
		return
	}
	vis := rect.Intersect(b.clip)
	if vis.Empty() {
		return
	}

	resolved := resolveGraphicsMode(mode, b.Caps)
	switch resolved {
	case GraphicsHalfBlock:
		b.blitHalfBlock(rect, img)
		return
	case GraphicsQuadrant:
		b.blitMosaic(rect, img, 2, quadrantRune)
		return
	case GraphicsSextant:
		b.blitMosaic(rect, img, 3, sextantRune)
		return
	case GraphicsBraille:
		b.blitBraille(rect, img)
		return
	case GraphicsASCII:
		b.blitASCII(rect, img)
		return
	}

	b.notePlacement(rect)
	var src pixelRect
	if vis != rect {
		src = normalizeSourceRect(img, subSourceRect(pixelRect{W: img.Width, H: img.Height}, rect, vis))
	}

	idx := b.imageIndex()
	useUnderlay := underlay && resolved == GraphicsKitty
	var zIndex int32
	if useUnderlay {
		zIndex = idx.nextUnderlayZIndex(b.images, vis)
	} else {
		zIndex = idx.nextZIndex(b.images, vis)
	}

	if hash == 0 {
		hash, opaque = img.contentHashAndOpacity()
	}

	if !useUnderlay {
		if opaque || resolved != GraphicsKitty {
			b.blankCellsPreserveBG(vis)
		} else {
			cover := imageCoverFor(img, hash, rect.W, rect.H)
			if cover.all {
				b.blankCellsPreserveBG(vis)
			} else {
				for cy := vis.Y; cy < vis.Y+vis.H; cy++ {
					for cx := vis.X; cx < vis.X+vis.W; cx++ {
						if !cover.opaqueAt(cx-rect.X, cy-rect.Y) {
							continue
						}
						b.setCell(cx, cy, blankCell(b.At(cx, cy).BG))
					}
				}
			}
		}
	}

	b.images = append(b.images, placement{
		id:       id,
		base:     id,
		rect:     vis,
		protocol: resolved,
		pixels:   img,
		hash:     hash,
		zIndex:   zIndex,
		src:      src,
		opaque:   opaque,
	})
	idx.appended(b.images)
}

type imageIndex struct {
	n    int
	last uint32
	rows [][]int32
}

func (b *Buffer) imageIndex() *imageIndex {
	idx := &b.imgIdx
	n := len(b.images)
	if idx.n == n && len(idx.rows) == b.Height && (n == 0 || b.images[n-1].base == idx.last) {
		return idx
	}
	if cap(idx.rows) >= b.Height {
		idx.rows = idx.rows[:b.Height]
	} else {
		idx.rows = make([][]int32, b.Height)
	}
	for y := range idx.rows {
		idx.rows[y] = idx.rows[y][:0]
	}
	idx.n = 0
	for idx.n < n {
		idx.appended(b.images[:idx.n+1])
	}
	return idx
}

func (ix *imageIndex) appended(images []placement) {
	i := len(images) - 1
	p := &images[i]
	for y := max(p.rect.Y, 0); y < min(p.rect.Y+p.rect.H, len(ix.rows)); y++ {
		ix.rows[y] = append(ix.rows[y], int32(i))
	}
	ix.n, ix.last = len(images), p.base
}

// settleImages puts the images in an order and gives them unique IDs that depend only on which images
// there are, not on which of them this frame painted anew.
func (b *Buffer) settleImages() {
	if len(b.images) == 0 {
		return
	}
	slices.SortFunc(b.images, func(p, q placement) int {
		return cmp.Or(cmp.Compare(p.zIndex, q.zIndex), cmp.Compare(p.base, q.base),
			cmp.Compare(p.rect.Y, q.rect.Y), cmp.Compare(p.rect.X, q.rect.X),
			cmp.Compare(p.rect.H, q.rect.H), cmp.Compare(p.rect.W, q.rect.W),
			cmp.Compare(p.src.Y, q.src.Y), cmp.Compare(p.src.X, q.src.X),
			cmp.Compare(p.src.H, q.src.H), cmp.Compare(p.src.W, q.src.W),
			cmp.Compare(p.hash, q.hash), cmp.Compare(p.protocol, q.protocol))
	})
	b.imgIdx.n = -1
	if b.imageIDs == nil {
		b.imageIDs = make(map[uint32]struct{}, 64)
	}
	clear(b.imageIDs)
	for i := range b.images {
		b.images[i].id = b.images[i].base
		b.imageIDs[b.images[i].base] = struct{}{}
	}
	if len(b.imageIDs) == len(b.images) {
		return
	}
	for i := range b.images {
		p := &b.images[i]
		if !slices.ContainsFunc(b.images[:i], func(q placement) bool { return q.base == p.base }) {
			continue // The first one keeps it.
		}
		for taken := true; taken; _, taken = b.imageIDs[p.id] {
			p.id = nextPlacementID(p.id)
		}
		b.imageIDs[p.id] = struct{}{}
	}
}

func (ix *imageIndex) nextZIndex(images []placement, vis Rect) int32 {
	var z int32
	for y := max(vis.Y, 0); y < min(vis.Y+vis.H, len(ix.rows)); y++ {
		for _, i := range ix.rows[y] {
			if p := &images[i]; p.zIndex >= z && p.rect.X < vis.X+vis.W && p.rect.X+p.rect.W > vis.X {
				z = p.zIndex + 1
			}
		}
	}
	return z
}

func (ix *imageIndex) nextUnderlayZIndex(images []placement, vis Rect) int32 {
	z := kittyUnderlayBaseZ
	for y := max(vis.Y, 0); y < min(vis.Y+vis.H, len(ix.rows)); y++ {
		for _, i := range ix.rows[y] {
			if p := &images[i]; p.zIndex < 0 && p.zIndex >= z && p.rect.X < vis.X+vis.W && p.rect.X+p.rect.W > vis.X {
				z = min(p.zIndex+1, -1)
			}
		}
	}
	return z
}

type imageCoverMask struct {
	all   bool
	cols  int
	cells []bool
}

func (m *imageCoverMask) opaqueAt(col, row int) bool {
	if m.all {
		return true
	}
	idx := row*m.cols + col
	return idx >= 0 && idx < len(m.cells) && m.cells[idx]
}

type imageCoverKey struct {
	hash       uint64
	w, h       int
	cols, rows int
}

const imageCoverEntryOverhead = 96

func (m *imageCoverMask) byteSize() int { return imageCoverEntryOverhead + len(m.cells) }

var (
	imageCoverCache  = pixelCache[imageCoverKey, *imageCoverMask]{maxEntries: 4096, maxBytes: 4 << 20}
	opaqueImageCover = &imageCoverMask{all: true}
)

func imageCoverFor(img *Framebuffer, hash uint64, cols, rows int) *imageCoverMask {
	if !img.valid() || cols <= 0 || rows <= 0 {
		return opaqueImageCover
	}
	key := imageCoverKey{hash: hash, w: img.Width, h: img.Height, cols: cols, rows: rows}
	return imageCoverCache.getOrBuild(key, func() *imageCoverMask { return computeImageCover(img, cols, rows) })
}

func computeImageCover(img *Framebuffer, cols, rows int) *imageCoverMask {
	w, h := img.Width, img.Height
	pix := img.Pix
	var cells []bool
	for row := range rows {
		y0 := row * h / rows
		y1 := max(y0+1, ((row+1)*h+rows-1)/rows)
		for col := range cols {
			x0 := col * w / cols
			x1 := max(x0+1, ((col+1)*w+cols-1)/cols)
			opaque := true
		scan:
			for y := y0; y < y1 && y < h; y++ {
				off := (y*w+x0)*4 + 3
				for x := x0; x < x1 && x < w; x++ {
					if pix[off] != 255 {
						opaque = false
						break scan
					}
					off += 4
				}
			}
			if !opaque {
				if cells == nil {
					cells = make([]bool, cols*rows)
					idx := row*cols + col
					for i := range idx {
						cells[i] = true
					}
				}
			} else if cells != nil {
				cells[row*cols+col] = true
			}
		}
	}
	if cells == nil {
		return opaqueImageCover
	}
	return &imageCoverMask{cols: cols, cells: cells}
}

func deriveSubPlacementID(baseID, pieceIdx uint32, sub Rect) uint32 {
	h := fnv32Offset ^ baseID
	for _, v := range [5]uint32{pieceIdx, uint32(sub.X), uint32(sub.Y), uint32(sub.W), uint32(sub.H)} {
		h = fnv32Step(h, v)
	}
	return sanitizePlacementID(h)
}

type tintCacheKey struct {
	hash       uint64
	w, h       int
	region     pixelRect
	r, g, b, a uint8
}

type tintedImage struct {
	pb   *Framebuffer
	hash uint64
}

func (t tintedImage) byteSize() int { return len(t.pb.Pix) }

var tintCache = pixelCache[tintCacheKey, tintedImage]{maxEntries: 2048, maxBytes: 96 << 20}

func tintedPixels(src *Framebuffer, srcHash uint64, region pixelRect, tr, tg, tb, ta uint8) tintedImage {
	key := tintCacheKey{hash: srcHash, w: src.Width, h: src.Height, region: region, r: tr, g: tg, b: tb, a: ta}
	return tintCache.getOrBuild(key, func() tintedImage {
		cp := NewFramebuffer(src.Width, src.Height)
		copy(cp.Pix, src.Pix)
		for py := region.Y; py < region.Y+region.H; py++ {
			row := cp.Pix[(py*cp.Width+region.X)*4 : (py*cp.Width+region.X+region.W)*4]
			for off := 0; off < len(row); off += 4 {
				if row[off+3] != 0 {
					row[off] = over8(tr, row[off], ta)
					row[off+1] = over8(tg, row[off+1], ta)
					row[off+2] = over8(tb, row[off+2], ta)
				}
			}
		}

		h := fnv64Offset
		h = fnv64Mix(h, srcHash)
		h = fnv64Mix(h, uint64(src.Width)<<32|uint64(uint32(src.Height)))
		h = fnv64Rect(h, region)
		h = fnv64Mix(h, uint64(tr)<<24|uint64(tg)<<16|uint64(tb)<<8|uint64(ta))
		h = fnv64Mix(h, 0x74696E74)
		return tintedImage{pb: cp, hash: h}
	})
}

func (b *Buffer) tintImagesInRect(r Rect, tint Color) {
	if len(b.images) == 0 || r.Empty() || !tint.IsSet() || tint.IsOpaque() {
		return
	}
	if tint.A == 0 {
		return
	}

	full := Rect{W: b.Width, H: b.Height}
	tr := r.Intersect(full)
	if tr.Empty() {
		return
	}

	for i := range b.images {
		img := &b.images[i]
		if !img.pixels.valid() || img.rect.Empty() {
			continue
		}
		ov := img.rect.Intersect(tr)
		if ov.Empty() {
			continue
		}
		pw, ph := img.pixels.Width, img.pixels.Height
		region := pixelRect{W: pw, H: ph}
		if ov != img.rect {
			region = subSourceRect(img.sourceRect(), img.rect, ov)
		}
		if img.hash == 0 {
			img.hash = img.pixels.ContentHash()
		}
		tinted := tintedPixels(img.pixels, img.hash, region, tint.R, tint.G, tint.B, tint.A)
		img.pixels, img.hash = tinted.pb, tinted.hash
	}
}

func (b *Buffer) blitPlacementCells(img placement, cells Rect) {
	if !img.pixels.valid() || cells.Empty() {
		return
	}
	sub := subSourceRect(img.sourceRect(), img.rect, cells)
	pb := img.pixels
	if sub.X != 0 || sub.Y != 0 || sub.W != pb.Width || sub.H != pb.Height {
		pb = pb.SubImage(sub.X, sub.Y, sub.W, sub.H)
	}
	savedClip := b.clip
	b.clip = cells.Intersect(Rect{W: b.Width, H: b.Height})
	b.blitHalfBlock(cells, pb)
	b.clip = savedClip
}

// recoverPlacement restores the surviving region of a rejected protocol
// placement, redrawing semantic cell controls directly rather than half-block
// blitting their native raster.
func (b *Buffer) recoverPlacement(img placement) {
	if n := img.control; n != nil {
		if art, ok := n.pixelsData.(cellGraphic); ok {
			b.pushClip(img.rect)
			art.paintCells(b, n.contentRect, n.theme)
			b.popClip()
			return
		}
	}
	b.blitPlacementCells(img, img.rect)
}

func (b *Buffer) occludeImagesInRect(r Rect) {
	b.occludeImagesMasked(r, Rect{}, GraphicsAuto)
}

func (b *Buffer) occludeImagesInOpaqueRect(r Rect) {
	b.occludeImagesMasked(r, r, GraphicsAuto)
}

func (b *Buffer) occludeProtocolImagesInRect(r Rect, proto GraphicsMode) {
	b.occludeImagesMasked(r, Rect{}, proto)
}

func (b *Buffer) blitExposedOccludedCells(img placement, inter, opaqueFill Rect) {
	if inter.Empty() {
		return
	}
	cov := inter.Intersect(opaqueFill)
	if cov.Empty() {
		b.blitPlacementCells(img, inter)
		return
	}
	for _, s := range frameStrips(inter, cov) {
		b.blitPlacementCells(img, s)
	}
}

func (b *Buffer) occludeImagesMasked(r, opaqueFill Rect, proto GraphicsMode) {
	if len(b.images) == 0 || r.Empty() {
		return
	}
	full := Rect{W: b.Width, H: b.Height}
	occ := r.Intersect(full)
	if occ.Empty() {
		return
	}

	var next []placement
	for idx, img := range b.images {
		inter := img.rect.Intersect(occ)
		if proto != GraphicsAuto && img.protocol != proto {
			inter = Rect{}
		}
		if inter.Empty() {
			if next != nil {
				next = append(next, img)
			}
			continue
		}
		if next == nil {
			next = make([]placement, idx, len(b.images)+3)
			copy(next, b.images[:idx])
		}

		b.blitExposedOccludedCells(img, inter, opaqueFill)

		orig := img.rect
		if !img.pixels.valid() || orig.Empty() {
			continue
		}
		src := img.sourceRect()
		for pi, sub := range frameStrips(orig, inter) {
			if sub.Empty() {
				continue
			}
			part := img
			part.base, part.rect = deriveSubPlacementID(img.base, uint32(pi+1), sub), sub
			part.id = part.base
			part.src = normalizeSourceRect(img.pixels, subSourceRect(src, orig, sub))
			next = append(next, part)
		}
	}
	if next != nil {
		b.images = next
		b.imgIdx.n = -1
	}
}
