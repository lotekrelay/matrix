package matrix

import (
	"cmp"
	"slices"
	"strings"
	"sync"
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
	opaque        bool
	clipStack     []Rect
	clip          Rect

	retainToken  uint64
	retainSeq    uint64
	regionActive bool
	regionCut    bool
	region       Rect
	regionRead   Rect

	links   []string
	linkMap map[string]uint32

	imgIdx imageIndex

	// backdrop holds, for a layer's buffer, the cells it was painted over,
	// and backdropClip the part of it that was visible then.
	backdrop     []Cell
	backdropClip Rect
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

// Truncate clips s to at most maxW display columns, appending ellipsis if truncated.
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
	if ellW >= maxW {
		ellipsis = ""
		ellW = 0
	}
	budget := maxW - ellW
	var sb strings.Builder
	col := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		w := gr.Width()
		if col+w > budget {
			break
		}
		sb.WriteString(gr.Str())
		col += w
	}
	sb.WriteString(ellipsis)
	return sb.String()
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
		out := make([]string, len(rawLines))
		for i, line := range rawLines {
			out[i] = Truncate(line, maxW, "…")
		}
		return out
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
		if mode == WrapChar {
			out = append(out, wrapChars(raw, maxW)...)
			continue
		}
		if isPurePrintableASCII(raw) {
			out = append(out, wrapWordASCII(raw, maxW)...)
		} else {
			out = append(out, wrapWordUnicode(raw, maxW)...)
		}
	}
	return out
}

// ExpandTabs replaces every tab in s with spaces reaching the next tabWidth multiple.
func ExpandTabs(s string, tabWidth int) string {
	if strings.IndexByte(s, '\t') < 0 {
		return s
	}
	out, _ := expandTabsFromCol(s, tabWidth, 0)
	return out
}

func blankCell(bg Color) Cell {
	return Cell{
		Rune:  ' ',
		Width: 1,
		FG:    DefaultColor,
		BG:    bg.toCellColor(),
	}
}

func transparentCell() Cell {
	return Cell{
		Rune:  0,
		Width: 0,
		FG:    NoColor,
		BG:    NoColor,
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

func (c Cell) isTransparent() bool {
	return c.Rune == 0 && c.Width == 0 && c.Grapheme == "" && !c.FG.IsSet() && !c.BG.IsSet()
}

func (c Cell) isTint() bool {
	return c.Rune == 0 && c.Width == 1 && c.Grapheme == "" && c.BG.IsSet() && !c.BG.IsOpaque()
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

func tintCell(dst *Cell, tint, backdrop Color) {
	if dst.isTransparent() {
		*dst = Cell{Width: 1, FG: NoColor, BG: tint.toCellColor()}
		return
	}
	dst.BG = compositeOver(tint, dst.BG, backdrop)
	if dst.FG.IsSet() {
		dst.FG = compositeOver(tint, dst.FG, backdrop)
	}
}

func compositeOver(src, dst, backdrop Color) Color {
	return src.blendOverToCell(dst, backdrop)
}

func (c Capabilities) defaultBackdrop() Color {
	if c.BackgroundColor.IsSet() && !c.BackgroundColor.IsDefault() {
		return c.BackgroundColor.Alpha(1).toCellColor()
	}
	if c.HasBackground && !c.BackgroundIsDark {
		return NeoWhiteSoft.toCellColor()
	}
	return NeoGrey.toCellColor()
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

func wrapWordASCII(raw string, maxW int) []string {
	i := 0
	n := len(raw)
	for i < n && raw[i] == ' ' {
		i++
	}
	if i >= n {
		return []string{""}
	}

	var out []string
	var cur strings.Builder
	curW := 0
	onlyIndent := false
	flush := func() {
		if curW > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
			onlyIndent = false
		}
	}
	writeHard := func(seg string) {
		for len(seg) > 0 {
			rem := maxW - curW
			if rem <= 0 {
				flush()
				rem = maxW
			}
			take := min(len(seg), rem)
			cur.WriteString(seg[:take])
			curW += take
			onlyIndent = false
			seg = seg[take:]
			if curW == maxW && len(seg) > 0 {
				flush()
			}
		}
	}
	pushSeg := func(seg string, hadSpace bool) {
		sw := len(seg)
		if curW == 0 {
			if sw <= maxW {
				cur.WriteString(seg)
				curW = sw
				return
			}
			writeHard(seg)
			return
		}
		sep := 0
		if hadSpace {
			sep = 1
		}
		if curW+sep+sw <= maxW {
			if hadSpace {
				cur.WriteByte(' ')
			}
			cur.WriteString(seg)
			curW += sep + sw
			onlyIndent = false
			return
		}
		if onlyIndent {
			writeHard(seg)
			return
		}
		flush()
		if sw <= maxW {
			cur.WriteString(seg)
			curW = sw
			return
		}
		writeHard(seg)
	}

	if i > 0 {
		lead := raw[:i]
		for len(lead) > maxW {
			out = append(out, lead[:maxW])
			lead = lead[maxW:]
		}
		if len(lead) > 0 {
			cur.WriteString(lead)
			curW = len(lead)
			onlyIndent = true
		}
	}

	firstWord := true
	for i < n {
		hadSpace := false
		for i < n && raw[i] == ' ' {
			hadSpace = true
			i++
		}
		if i >= n {
			break
		}
		if firstWord {
			hadSpace = false
			firstWord = false
		}
		// Scan one non-space run, splitting at UAX #14 break opportunities (after '-' / '/').
		hasContent := false
		segStart := i
		firstInRun := true
		for i < n && raw[i] != ' ' {
			c := rune(raw[i])
			if i > segStart && canBreakBetween(rune(raw[i-1]), c, hasContent) {
				pushSeg(raw[segStart:i], firstInRun && hadSpace)
				firstInRun = false
				segStart = i
				hasContent = false
			}
			if !isBreakAfterChar(c) && !isBreakAfterProhibited(c) {
				hasContent = true
			}
			i++
		}
		if i > segStart {
			pushSeg(raw[segStart:i], firstInRun && hadSpace)
		}
	}
	flush()
	return out
}

func wrapWordUnicode(raw string, maxW int) []string {
	type cluster struct {
		str   string
		w     int
		r     rune
		space bool
	}
	var cls []cluster
	gr := uniseg.NewGraphemes(raw)
	for gr.Next() {
		s := gr.Str()
		r, _ := utf8.DecodeRuneInString(s)
		cls = append(cls, cluster{
			str:   s,
			w:     gr.Width(),
			r:     r,
			space: isBreakingSpace(r) && len(s) == utf8.RuneLen(r),
		})
	}

	i := 0
	n := len(cls)
	for i < n && cls[i].space {
		i++
	}
	if i >= n {
		return []string{""}
	}

	var out []string
	var cur strings.Builder
	curW := 0
	onlyIndent := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
			onlyIndent = false
		}
	}
	writeHardWrapped := func(seg []cluster) {
		for _, c := range seg {
			if curW+c.w > maxW && curW > 0 {
				flush()
			}
			cur.WriteString(c.str)
			curW += c.w
			onlyIndent = false
		}
	}
	pushSeg := func(seg []cluster, sw int, hadSpace bool) {
		if cur.Len() == 0 {
			if sw <= maxW {
				for _, c := range seg {
					cur.WriteString(c.str)
				}
				curW = sw
				return
			}
			writeHardWrapped(seg)
			return
		}
		sep := 0
		if hadSpace {
			sep = 1
		}
		if curW+sep+sw <= maxW {
			if hadSpace {
				cur.WriteByte(' ')
			}
			for _, c := range seg {
				cur.WriteString(c.str)
			}
			curW += sep + sw
			onlyIndent = false
			return
		}
		if onlyIndent {
			writeHardWrapped(seg)
			return
		}
		flush()
		if sw <= maxW {
			for _, c := range seg {
				cur.WriteString(c.str)
			}
			curW = sw
			return
		}
		writeHardWrapped(seg)
	}

	if i > 0 {
		for _, c := range cls[:i] {
			if curW+c.w > maxW && curW > 0 {
				flush()
			}
			cur.WriteString(c.str)
			curW += c.w
		}
		if cur.Len() > 0 {
			onlyIndent = true
		}
	}

	firstWord := true
	for i < n {
		hadSpace := false
		for i < n && cls[i].space {
			hadSpace = true
			i++
		}
		if i >= n {
			break
		}
		if firstWord {
			hadSpace = false
			firstWord = false
		}
		hasContent := false
		segStart := i
		segW := 0
		firstInRun := true
		for i < n && !cls[i].space {
			c := cls[i]
			if i > segStart && canBreakBetween(cls[i-1].r, c.r, hasContent) {
				pushSeg(cls[segStart:i], segW, firstInRun && hadSpace)
				firstInRun = false
				segStart = i
				segW = 0
				hasContent = false
			}
			if !isBreakAfterChar(c.r) && !isBreakAfterProhibited(c.r) {
				hasContent = true
			}
			segW += c.w
			i++
		}
		if i > segStart {
			pushSeg(cls[segStart:i], segW, firstInRun && hadSpace)
		}
	}
	flush()
	return out
}

func expandTabsFromCol(s string, tabWidth, startCol int) (string, int) {
	if tabWidth < 1 {
		tabWidth = 1
	}
	if startCol < 0 {
		startCol = 0
	}
	if strings.IndexByte(s, '\t') < 0 {
		if nl := strings.LastIndexByte(s, '\n'); nl >= 0 {
			return s, StringWidth(s[nl+1:])
		}
		return s, startCol + StringWidth(s)
	}
	var sb strings.Builder
	sb.Grow(len(s) + 8)
	col := startCol
	for len(s) > 0 {
		i := strings.IndexAny(s, "\t\n")
		if i < 0 {
			sb.WriteString(s)
			col += StringWidth(s)
			break
		}
		sb.WriteString(s[:i])
		col += StringWidth(s[:i])
		if s[i] == '\n' {
			sb.WriteByte('\n')
			col = 0
		} else {
			pad := tabWidth - col%tabWidth
			for range pad {
				sb.WriteByte(' ')
			}
			col += pad
		}
		s = s[i+1:]
	}
	return sb.String(), col
}

func isBreakingSpace(r rune) bool {
	return unicode.IsSpace(r) && r != '\u00a0' && r != '\u2007' && r != '\u202f'
}

func wrapChars(s string, maxW int) []string {
	var out []string
	var sb strings.Builder
	col := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		w := gr.Width()
		if col+w > maxW && col > 0 {
			out = append(out, sb.String())
			sb.Reset()
			col = 0
		}
		sb.WriteString(gr.Str())
		col += w
	}
	if sb.Len() > 0 {
		out = append(out, sb.String())
	}
	return out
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

type styledLine struct {
	spans []Span
	width int
	dir   TextDirection
}

// wrapStyledSpans wraps a sequence of inline [Span] runs across maxW columns while preserving
// per-span styles, attributes, and hyperlinks across line breaks.
func wrapStyledSpans(spans []Span, base Style, maxW int, mode TextWrap) []styledLine {
	return wrapStyledSpansOpts(spans, base, maxW, mode, true)
}

func wrapStyledSpansOpts(spans []Span, base Style, maxW int, mode TextWrap, expandTabs bool) []styledLine {
	if maxW <= 0 || len(spans) == 0 {
		return nil
	}
	type graphemeTok struct {
		str   string
		w     int
		r     rune
		space bool
		nl    bool
		st    *Style
	}
	var toks []graphemeTok
	tabCol := 0
	for _, sp := range spans {
		merged := base.Merge(sp.Style)
		text := sp.Text
		if expandTabs {
			text, tabCol = expandTabsFromCol(text, textTabWidth, tabCol)
		}
		for idx, part := range strings.Split(text, "\n") {
			if idx > 0 {
				toks = append(toks, graphemeTok{nl: true, st: &merged})
			}
			gr := uniseg.NewGraphemes(part)
			for gr.Next() {
				s := gr.Str()
				w := gr.Width()
				r, rLen := utf8.DecodeRuneInString(s)
				isTab := !expandTabs && s == "\t"
				if w <= 0 && !isTab && r != '\u200b' && !isBidiControlRune(r) {
					continue
				}
				toks = append(toks, graphemeTok{
					str:   s,
					w:     w,
					r:     r,
					space: len(s) == rLen && isBreakingSpace(r),
					st:    &merged,
				})
			}
		}
	}

	// Share the merged style across graphemes in a run and flush the built
	// string only when switching styles or ending a line (O(N) instead of O(N^2)).
	var run strings.Builder
	var current *Style
	var lines []styledLine
	var paraDir TextDirection
	flushRun := func(line *styledLine) {
		if run.Len() > 0 && len(line.spans) > 0 {
			line.spans[len(line.spans)-1].Text = run.String()
			run.Reset()
		}
		current = nil
	}
	pushLine := func(line *styledLine) {
		flushRun(line)
		line.dir = paraDir
		lines = append(lines, *line)
		*line = styledLine{}
	}
	appendTok := func(line *styledLine, str string, w int, st *Style) {
		if str == "" {
			return
		}
		if len(line.spans) == 0 || current != st {
			flushRun(line)
			current = st
			line.spans = append(line.spans, Span{Style: *st})
		}
		run.WriteString(str)
		line.width += w
	}

	var rawParagraphs [][]graphemeTok
	start := 0
	for i, tk := range toks {
		if tk.nl {
			rawParagraphs = append(rawParagraphs, toks[start:i])
			start = i + 1
		}
	}
	rawParagraphs = append(rawParagraphs, toks[start:])

	for _, para := range rawParagraphs {
		paraDir = base.Direction
		if paraDir == DirAuto {
			depth := 0
			paraDir = DirLTR
			for _, tk := range para {
				if d, ok := stepDirection(tk.str, &depth); ok {
					paraDir = d
					break
				}
			}
		}
		if len(para) == 0 {
			lines = append(lines, styledLine{dir: paraDir})
			continue
		}
		switch mode {
		case WrapNone:
			var ln styledLine
			for _, tk := range para {
				appendTok(&ln, tk.str, tk.w, tk.st)
			}
			pushLine(&ln)

		case WrapTruncate:
			totalW := 0
			for _, tk := range para {
				totalW += tk.w
			}
			var ln styledLine
			if totalW <= maxW {
				for _, tk := range para {
					appendTok(&ln, tk.str, tk.w, tk.st)
				}
			} else {
				budget := max(0, maxW-1)
				lastSt := &base
				for _, tk := range para {
					if ln.width+tk.w > budget {
						break
					}
					appendTok(&ln, tk.str, tk.w, tk.st)
					lastSt = tk.st
				}
				if maxW >= 1 {
					appendTok(&ln, "…", 1, lastSt)
				}
			}
			pushLine(&ln)

		case WrapChar:
			var ln styledLine
			for _, tk := range para {
				if ln.width+tk.w > maxW && ln.width > 0 {
					pushLine(&ln)
				}
				appendTok(&ln, tk.str, tk.w, tk.st)
			}
			if ln.width > 0 || len(ln.spans) > 0 {
				pushLine(&ln)
			}

		default: // WrapWord
			totalW := 0
			for _, tk := range para {
				totalW += tk.w
			}
			if totalW <= maxW {
				var ln styledLine
				for _, tk := range para {
					appendTok(&ln, tk.str, tk.w, tk.st)
				}
				pushLine(&ln)
				continue
			}

			i := 0
			n := len(para)
			for i < n && para[i].space {
				i++
			}
			if i >= n {
				lines = append(lines, styledLine{dir: paraDir})
				continue
			}

			var ln styledLine
			onlyIndent := false
			writeHardSpans := func(seg []graphemeTok) {
				for _, tk := range seg {
					if ln.width+tk.w > maxW && ln.width > 0 {
						pushLine(&ln)
					}
					appendTok(&ln, tk.str, tk.w, tk.st)
					onlyIndent = false
				}
			}
			appendSeg := func(seg []graphemeTok, segW int, spaceSt *Style) {
				if ln.width == 0 && len(ln.spans) == 0 {
					if segW <= maxW {
						for _, tk := range seg {
							appendTok(&ln, tk.str, tk.w, tk.st)
						}
						return
					}
					writeHardSpans(seg)
					return
				}
				sep := 0
				if spaceSt != nil {
					sep = 1
				}
				if ln.width+sep+segW <= maxW {
					if spaceSt != nil {
						appendTok(&ln, " ", 1, spaceSt)
					}
					for _, tk := range seg {
						appendTok(&ln, tk.str, tk.w, tk.st)
					}
					onlyIndent = false
					return
				}
				if onlyIndent {
					writeHardSpans(seg)
					return
				}
				pushLine(&ln)
				onlyIndent = false
				if segW <= maxW {
					for _, tk := range seg {
						appendTok(&ln, tk.str, tk.w, tk.st)
					}
					return
				}
				writeHardSpans(seg)
			}

			if i > 0 {
				for _, tk := range para[:i] {
					if ln.width+tk.w > maxW && ln.width > 0 {
						pushLine(&ln)
					}
					appendTok(&ln, tk.str, tk.w, tk.st)
				}
				if ln.width > 0 || len(ln.spans) > 0 {
					onlyIndent = true
				}
			}

			firstWord := true
			for i < n {
				var spaceSt *Style
				for i < n && para[i].space {
					if spaceSt == nil {
						spaceSt = para[i].st
					}
					i++
				}
				if i >= n {
					break
				}
				if firstWord {
					spaceSt = nil
					firstWord = false
				}
				hasContent := false
				segStart := i
				segW := 0
				firstInRun := true
				for i < n && !para[i].space {
					tk := para[i]
					if i > segStart && canBreakBetween(para[i-1].r, tk.r, hasContent) {
						var sp *Style
						if firstInRun {
							sp = spaceSt
						}
						appendSeg(para[segStart:i], segW, sp)
						firstInRun = false
						segStart = i
						segW = 0
						hasContent = false
					}
					if !isBreakAfterChar(tk.r) && !isBreakAfterProhibited(tk.r) {
						hasContent = true
					}
					segW += tk.w
					i++
				}
				if i > segStart {
					var sp *Style
					if firstInRun {
						sp = spaceSt
					}
					appendSeg(para[segStart:i], segW, sp)
				}
			}
			if ln.width > 0 || len(ln.spans) > 0 {
				pushLine(&ln)
			} else {
				lines = append(lines, styledLine{dir: paraDir})
			}
		}
	}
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
		linkMap:   make(map[string]uint32, 16),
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
	b.opaque = bg.IsSet() && bg.IsOpaque()
	b.resetFrame()
}

func (b *Buffer) clearTransparent() {
	fillCells(b.Cells, transparentCell())
	b.opaque = false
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
	b.links = b.links[:0]
	clear(b.linkMap)
	b.retainToken, b.regionActive, b.regionCut, b.regionRead = 0, false, false, Rect{}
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
	// and stacking order survive a clipped paint. Preserve all other images.
	for {
		before := r
		for _, img := range b.images {
			if !r.Intersect(img.rect).Empty() {
				r = r.Union(img.rect)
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
	x0, x1 := r.X, r.X+r.W
	first := b.Cells[r.Y*b.Width+x0 : r.Y*b.Width+x1]
	fillCells(first, blankCell(bg))
	b.dirtyRows[r.Y] = true
	for y := r.Y + 1; y < r.Y+r.H; y++ {
		copy(b.Cells[y*b.Width+x0:y*b.Width+x1], first)
		b.dirtyRows[y] = true
	}
	if !(bg.IsSet() && bg.IsOpaque()) {
		b.opaque = false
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

func (b *Buffer) blitRect(src *Buffer, region Rect) {
	if src == nil {
		return
	}
	vis := region.Intersect(b.clip)
	if vis.Empty() {
		return
	}
	if !src.opaque || src.Width != b.Width || src.Height != b.Height || len(src.images) > 0 {
		b.pushClip(vis)
		b.blit(src, 0, 0)
		b.popClip()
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
		if right := &b.Cells[rowBase+x]; right.Width == 0 && !right.isTransparent() && (x == 0 || b.Cells[rowBase+x-1].Width != 2) {
			clearWideCell(right)
		}
	}
}

func (b *Buffer) blit(src *Buffer, dstX, dstY int) {
	if src == nil || src.Width <= 0 || src.Height <= 0 {
		return
	}
	dstRect := Rect{X: dstX, Y: dstY, W: src.Width, H: src.Height}
	vis := dstRect.Intersect(b.clip)
	if vis.Empty() {
		return
	}

	if src.opaque && dstX == 0 && dstY == 0 && src.Width == b.Width && src.Height == b.Height &&
		vis.X == 0 && vis.Y == 0 && vis.W == b.Width && vis.H == b.Height &&
		len(src.links) == 0 && len(src.images) == 0 {
		copy(b.Cells, src.Cells)
		for y := range b.dirtyRows {
			b.dirtyRows[y] = true
		}
		return
	}

	backdrop := b.Caps.defaultBackdrop()
	for y := vis.Y; y < vis.Y+vis.H; y++ {
		sy := y - dstY
		srcRow := sy * src.Width
		dstRow := y * b.Width
		b.dirtyRows[y] = true
		for x := vis.X; x < vis.X+vis.W; x++ {
			sx := x - dstX
			if sc := &src.Cells[srcRow+sx]; sc.Width == 1 && sc.BG.IsOpaque() && (!sc.FG.IsSet() || sc.FG.IsOpaque()) {
				if dst := &b.Cells[dstRow+x]; dst.Width == 1 {
					under := dst.FG
					*dst = *sc
					if sc.linkID != 0 {
						dst.linkID = b.internLink(src.linkURL(sc.linkID))
					}
					if !sc.FG.IsSet() {
						dst.FG = under
					}
					continue
				}
			}
			c := src.Cells[srcRow+sx]
			if c.isTransparent() {
				continue
			}
			if c.Width == 0 {
				if b.regionActive && x == b.region.X && sx > 0 && x > 0 {
					b.regionCut = true
				}
				continue
			}
			if c.isTint() {
				tintCell(&b.Cells[dstRow+x], c.BG, backdrop)
				continue
			}
			if c.linkID != 0 {
				c.linkID = b.internLink(src.linkURL(c.linkID))
			}
			b.setCell(x, y, c)
		}
	}

	for _, img := range src.images {
		shifted := Rect{
			X: img.rect.X + dstX,
			Y: img.rect.Y + dstY,
			W: img.rect.W,
			H: img.rect.H,
		}
		clipped := shifted.Intersect(b.clip)
		if clipped.Empty() {
			continue
		}
		b.notePlacement(shifted)
		cp := img
		cp.rect = clipped
		if clipped != shifted && img.pixels.valid() {
			cp.src = normalizeSourceRect(img.pixels, subSourceRect(img.sourceRect(), shifted, clipped))
		}
		idx := b.imageIndex()
		cp.id = idx.uniqueID(cp.id)
		if cp.zIndex < 0 {
			cp.zIndex = max(cp.zIndex, idx.nextUnderlayZIndex(b.images, clipped))
		} else {
			cp.zIndex = max(cp.zIndex, idx.nextZIndex(b.images, clipped))
		}
		b.images = append(b.images, cp)
		idx.appended(b.images)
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

func (b *Buffer) internLink(url string) uint32 {
	if url == "" {
		return 0
	}
	if id, ok := b.linkMap[url]; ok {
		return id
	}
	b.links = append(b.links, url)
	id := uint32(len(b.links))
	b.linkMap[url] = id
	return id
}

func (b *Buffer) linkURL(id uint32) string {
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

func (b *Buffer) notePlacement(r Rect) {
	if b.regionActive {
		r = r.Intersect(Rect{W: b.Width, H: b.Height})
		if r.Intersect(b.region) != r {
			b.regionRead = b.regionRead.Union(r)
		}
	}
}

// backdropAt returns dst's cell under layer cell i of r, with its hyperlink
// re-interned into b; outside dst it is a transparent cell.
func (b *Buffer) backdropAt(dst *Buffer, r Rect, i int) Cell {
	x, y := r.X+i%r.W, r.Y+i/r.W
	if x < 0 || y < 0 || x >= dst.Width || y >= dst.Height {
		return transparentCell()
	}
	c := dst.Cells[y*dst.Width+x]
	if c.linkID != 0 {
		c.linkID = b.internLink(dst.linkURL(c.linkID))
	}
	return c
}

// layerClip is the part of layer rect r visible through dst's clip, in the
// layer's own coordinates.
func layerClip(dst *Buffer, r Rect) Rect {
	c := dst.clip.Intersect(r)
	c.X -= r.X
	c.Y -= r.Y
	return c
}

// paintOver starts a repaint of layer buffer b, sized to r, over the cells
// under r in dst: b begins as a copy of them and clipped as dst is, so what is
// painted into it reads, blends and clips exactly as it would painted into dst.
func (b *Buffer) paintOver(dst *Buffer, r Rect) {
	b.clearTransparent()
	b.backdrop = b.backdrop[:0]
	for i := range r.W * r.H {
		b.backdrop = append(b.backdrop, b.backdropAt(dst, r, i))
	}
	copy(b.Cells, b.backdrop)
	b.backdropClip = layerClip(dst, r)
	b.clip = b.backdropClip
}

// keepPainted reduces b to the cells painted since paintOver; the rest become
// transparent, so blitting b writes only what the layer itself drew.
func (b *Buffer) keepPainted() {
	for i := range b.Cells {
		if sameCell(&b.Cells[i], &b.backdrop[i]) {
			b.Cells[i] = transparentCell()
		}
	}
}

// paintedOver reports whether the cells under r in dst are still the ones
// layer buffer b was painted over.
func (b *Buffer) paintedOver(dst *Buffer, r Rect) bool {
	if len(b.backdrop) != r.W*r.H || b.backdropClip != layerClip(dst, r) {
		return false
	}
	for i := range b.backdrop {
		x, y := r.X+i%r.W, r.Y+i/r.W
		if x < 0 || y < 0 || x >= dst.Width || y >= dst.Height {
			if !b.backdrop[i].isTransparent() {
				return false
			}
			continue
		}
		c, s := dst.Cells[y*dst.Width+x], b.backdrop[i]
		if dst.linkURL(c.linkID) != b.linkURL(s.linkID) {
			return false
		}
		c.linkID = s.linkID
		if !sameCell(&c, &s) {
			return false
		}
	}
	return true
}

// restoreContinuations follows a blit of layer at (x0, y0): where the layer
// only recoloured the first half of a wide character, the blit rewrote its
// second half too, which painting directly leaves as it was. Put it back.
func (b *Buffer) restoreContinuations(layer *Buffer, x0, y0 int) {
	for ly := range layer.Height {
		for lx := range layer.Width - 1 {
			i := ly*layer.Width + lx
			if layer.Cells[i].Width != 2 || !layer.Cells[i+1].isTransparent() || layer.backdrop[i+1].Width != 0 {
				continue
			}
			x, y := x0+lx+1, y0+ly
			if !b.clip.Contains(x, y) || !b.clip.Contains(x-1, y) || b.Cells[y*b.Width+x-1].Width != 2 {
				continue
			}
			c := layer.backdrop[i+1]
			if c.linkID != 0 {
				c.linkID = b.internLink(layer.linkURL(c.linkID))
			}
			b.Cells[y*b.Width+x] = c
		}
	}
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

	backdrop := b.Caps.defaultBackdrop()
	if !c.BG.IsSet() {
		c.BG = existing.BG
	} else if !c.BG.IsOpaque() {
		c.BG = compositeOver(c.BG, existing.BG, backdrop)
	} else {
		c.BG = c.BG.toCellColor()
	}

	if !c.FG.IsSet() {
		c.FG = existing.FG
	} else if !c.FG.IsOpaque() && c.BG.IsOpaque() {
		c.FG = c.FG.blendOverToCell(c.BG, backdrop)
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
	backdrop := b.Caps.defaultBackdrop()
	ct := newCellTint(bg, backdrop)
	bgCell := ct.srcCell

	var (
		hasLastBG           bool
		lastInBG, lastOutBG Color
		hasLastFG           bool
		lastInFG, lastOutFG Color
	)
	for y := ir.Y; y < ir.Y+ir.H; y++ {
		rowBase := y * b.Width
		b.dirtyRows[y] = true
		if !preserveGlyph {
			b.splitWideAtEdges(rowBase, ir.X, ir.X+ir.W)
		}
		if preserveGlyph {
			row := b.Cells[rowBase+ir.X : rowBase+ir.X+ir.W]
			for i := range row {
				dst := &row[i]
				if dst.isTransparent() {
					*dst = Cell{Width: 1, FG: NoColor, BG: bgCell}
					continue
				}
				if hasLastBG && dst.BG == lastInBG {
					dst.BG = lastOutBG
				} else {
					lastInBG = dst.BG
					lastOutBG = ct.composite(dst.BG)
					hasLastBG = true
					dst.BG = lastOutBG
				}
				if dst.FG.IsSet() {
					if hasLastFG && dst.FG == lastInFG {
						dst.FG = lastOutFG
					} else {
						lastInFG = dst.FG
						lastOutFG = ct.composite(dst.FG)
						hasLastFG = true
						dst.FG = lastOutFG
					}
				}
			}
			continue
		}
		for x := ir.X; x < ir.X+ir.W; x++ {
			idx := rowBase + x
			cell := Cell{
				Rune:  ch,
				Width: 1,
				FG:    DefaultColor,
				BG:    bgCell,
			}
			if !bg.IsSet() {
				cell.BG = b.Cells[idx].BG
			} else if !ct.opaque {
				curBG := b.Cells[idx].BG
				if hasLastBG && curBG == lastInBG {
					cell.BG = lastOutBG
				} else {
					lastInBG = curBG
					lastOutBG = ct.composite(curBG)
					hasLastBG = true
					cell.BG = lastOutBG
				}
			}
			b.Cells[idx] = cell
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

func (b *Buffer) drawText(x, y, maxW int, s string, fg, bg, ulColor Color, attrs TextAttr, linkURL string) int {
	if maxW <= 0 || s == "" || y < b.clip.Y || y >= b.clip.Y+b.clip.H {
		return 0
	}
	var linkID uint32
	if linkURL != "" {
		linkID = b.internLink(linkURL)
	}

	direct := fg.IsSet() && fg.IsOpaque() && (!bg.IsSet() || bg.IsOpaque())
	keepBG := !bg.IsSet()
	cell := Cell{
		Width:          1,
		FG:             fg.toCellColor(),
		BG:             bg.toCellColor(),
		UnderlineColor: ulColor.toCellColor(),
		Attrs:          attrs,
		linkID:         linkID,
	}
	rowBase := y * b.Width
	clipX0, clipX1 := b.clip.X, b.clip.X+b.clip.W
	dirty := false
	putNarrow := func(cx int, r rune) {
		if dst := &b.Cells[rowBase+cx]; direct && dst.Width == 1 {
			under := dst.BG
			*dst = cell
			dst.Rune = r
			if keepBG {
				dst.BG = under
			}
			dirty = true
			return
		}
		sc := cell
		sc.FG, sc.BG, sc.Rune = fg, bg, r
		b.setCell(cx, y, sc)
	}

	if isPurePrintableASCII(s) {
		n := min(len(s), maxW)
		for i := max(0, clipX0-x); i < min(n, clipX1-x); i++ {
			putNarrow(x+i, rune(s[i]))
		}
		if dirty {
			b.dirtyRows[y] = true
		}
		return n
	}

	col := 0
	state := -1
	for len(s) > 0 {
		if r, size := narrowRunePrefix(s); size > 0 {
			if col+1 > maxW {
				break
			}
			if cx := x + col; cx >= clipX0 && cx < clipX1 {
				putNarrow(cx, r)
			}
			col++
			s = s[size:]
			state = -1
			continue
		}
		var cluster string
		var w int
		cluster, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
		if cluster == "\n" || cluster == "\r" {
			break
		}
		if w == 0 {
			continue
		}
		if col+w > maxW {
			break
		}
		r, rLen := utf8.DecodeRuneInString(cluster)
		sc := cell
		sc.FG, sc.BG = fg, bg
		sc.Rune, sc.Grapheme, sc.Width = r, "", uint8(w)
		if rLen != len(cluster) {
			if graphemePrintable(cluster) {
				sc.Grapheme = cluster
			} else {
				sc.Rune = utf8.RuneError
				sc.Width = 1
				w = 1
			}
		}
		b.setCell(x+col, y, sc)
		col += w
	}
	if dirty {
		b.dirtyRows[y] = true
	}
	return col
}

func (b *Buffer) drawGradientText(x, y, maxW int, s string, from, to, bg, ulColor Color, attrs TextAttr, linkURL string) int {
	totalW := StringWidth(s)
	if totalW <= 0 || maxW <= 0 {
		return 0
	}
	var linkID uint32
	if linkURL != "" {
		linkID = b.internLink(linkURL)
	}
	totalW = min(totalW, maxW)
	fromStop := toOKLabStop(from)
	toStop := toOKLabStop(to)
	col := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		cluster := gr.Str()
		w := gr.Width()
		if w == 0 {
			continue
		}
		if col+w > maxW {
			break
		}
		t := 0.0
		if totalW > 1 {
			t = float64(col) / float64(totalW-1)
		}
		fg := lerpOKLabPrecomputed(from, to, fromStop, toStop, t)
		r, rLen := utf8.DecodeRuneInString(cluster)
		cell := Cell{
			Rune:           r,
			Width:          uint8(w),
			FG:             fg,
			BG:             bg,
			Attrs:          attrs,
			UnderlineColor: ulColor,
			linkID:         linkID,
		}
		if rLen != len(cluster) {
			if graphemePrintable(cluster) {
				cell.Grapheme = cluster
			} else {
				cell.Rune = utf8.RuneError
				cell.Width = 1
				w = 1
			}
		}
		b.setCell(x+col, y, cell)
		col += w
	}
	return col
}

// drawTruncatedNarrowSpans paints a known-overflowing single-line span run
// where every rune occupies one cell, attaching mark to the last visible span
// so it inherits attributes, OKLab gradients, and OSC 8 links without mutating
// the caller's spans.
func (b *Buffer) drawTruncatedNarrowSpans(x, y, maxW int, spans []Span, base *Style, fg Color, mark string) {
	if maxW <= 1 {
		b.drawSpansLine(x, y, maxW, []Span{{Text: mark}}, base, fg, NoColor)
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
				col := b.drawSpansLine(x, y, maxW, spans[:i], base, fg, NoColor)
				tail := Span{Text: text[:end] + mark, Style: spans[i].Style}
				b.drawSpansLine(x+col, y, maxW-col, []Span{tail}, base, fg, NoColor)
				return
			}
		}
	}
}

func (b *Buffer) drawSpansLine(x, y, maxW int, spans []Span, base *Style, fallbackFG, fallbackBG Color) int {
	col := 0
	var baseFG, baseBG, baseGradFrom, baseGradTo, baseUL Color
	var baseAttrs TextAttr
	var baseLink string
	if base != nil {
		baseFG, baseBG = base.FG, base.BG
		baseGradFrom, baseGradTo = base.GradientFrom, base.GradientTo
		baseUL, baseAttrs, baseLink = base.UnderlineColor, base.Attrs, base.LinkURL
	}
	for i := range spans {
		rem := maxW - col
		if rem <= 0 {
			break
		}
		sp := &spans[i]
		st := &sp.Style
		fg := st.FG
		if !fg.IsSet() {
			fg = baseFG
		}
		if !fg.IsSet() {
			fg = fallbackFG
		}
		bg := st.BG
		if !bg.IsSet() {
			bg = baseBG
		}
		if !bg.IsSet() {
			bg = fallbackBG
		}
		gradFrom := st.GradientFrom
		if !gradFrom.IsSet() {
			gradFrom = baseGradFrom
		}
		gradTo := st.GradientTo
		if !gradTo.IsSet() {
			gradTo = baseGradTo
		}
		ul := st.UnderlineColor
		if !ul.IsSet() {
			ul = baseUL
		}
		attrs := baseAttrs | st.Attrs
		link := st.LinkURL
		if link == "" {
			link = baseLink
		}
		if gradFrom.IsSet() && gradTo.IsSet() {
			col += b.drawGradientText(x+col, y, rem, sp.Text, gradFrom, gradTo, bg, ul, attrs, link)
		} else {
			col += b.drawText(x+col, y, rem, sp.Text, fg, bg, ul, attrs, link)
		}
	}
	return col
}

type borderSpec struct {
	border     Border
	sides      BorderSides
	fg, bg     Color
	sideColors [4]Color
	gradient   []Color
	gradOffset int
	title      string
	titleAlign TextAlign
	titleDir   TextDirection
	titleFG    Color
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

func (b *Buffer) drawBorder(r Rect, spec borderSpec) {
	if spec.border.IsZero() || r.W <= 0 || r.H <= 0 {
		return
	}
	g := Border{
		TopLeft:     sanitizeBorderRune(spec.border.TopLeft),
		Top:         sanitizeBorderRune(spec.border.Top),
		TopRight:    sanitizeBorderRune(spec.border.TopRight),
		Left:        sanitizeBorderRune(spec.border.Left),
		Right:       sanitizeBorderRune(spec.border.Right),
		BottomLeft:  sanitizeBorderRune(spec.border.BottomLeft),
		Bottom:      sanitizeBorderRune(spec.border.Bottom),
		BottomRight: sanitizeBorderRune(spec.border.BottomRight),
	}
	const maxExtent = 1 << 30
	r.W, r.H = min(r.W, maxExtent), min(r.H, maxExtent)
	clip := b.clipRect()
	clipX0, clipX1 := clip.X, clip.X+clip.W-1
	clipY0, clipY1 := clip.Y, clip.Y+clip.H-1
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W-1, r.Y+r.H-1

	hasTop := spec.sides.HasTop()
	hasBot := spec.sides.HasBottom()
	hasLeft := spec.sides.HasLeft()
	hasRight := spec.sides.HasRight()

	var gradStops okLabGradient
	perim := 0
	invPerim := 0.0
	if len(spec.gradient) > 0 {
		perim = borderPerimeterLen(r.W, r.H)
		gradStops.init(spec.gradient)
		if perim > 1 {
			invPerim = 1.0 / float64(perim-1)
		}
	}
	gradAt := func(idx int) Color {
		ci := ((idx+spec.gradOffset)%perim + perim) % perim
		if perim <= 1 {
			return spec.gradient[0]
		}
		return gradStops.at(float64(ci) * invPerim)
	}
	edgeFG := func(side, perimIdx int) Color {
		if spec.sideColors[side].IsSet() {
			return spec.sideColors[side]
		}
		if perim > 0 {
			return gradAt(perimIdx)
		}
		return spec.fg
	}
	cornerFG := func(primary, secondary, perimIdx int) Color {
		if spec.sideColors[primary].IsSet() {
			return spec.sideColors[primary]
		}
		if spec.sideColors[secondary].IsSet() {
			return spec.sideColors[secondary]
		}
		if perim > 0 {
			return gradAt(perimIdx)
		}
		return spec.fg
	}

	if hasTop {
		startX := x0
		endX := x1
		if hasLeft {
			b.setRune(x0, y0, g.TopLeft, cornerFG(0, 3, 0), spec.bg)
			startX++
		}
		if hasRight && (!hasLeft || x1 > x0) {
			b.setRune(x1, y0, g.TopRight, cornerFG(0, 1, r.W-1), spec.bg)
			endX--
		}
		for x := max(startX, clipX0); x <= min(endX, clipX1); x++ {
			b.setRune(x, y0, g.Top, edgeFG(0, x-x0), spec.bg)
		}
		if spec.title != "" && endX-startX >= 2 {
			avail := endX - startX + 1
			padded := " " + spec.title + " "
			tw := StringWidth(padded)
			titleDir := spec.titleDir
			if titleDir == DirAuto {
				titleDir = DetectDirection(spec.title)
			}
			if tw > avail {
				padded = Truncate(padded, avail, "…")
				tw = StringWidth(padded)
			}
			visualTitle, resolvedDir := ReorderBidi(padded, titleDir)
			tx := startX + 1
			switch spec.titleAlign {
			case TextCenter:
				tx = startX + (avail-tw)/2
			case TextRight:
				tx = endX - tw
			case TextAuto:
				if resolvedDir == DirRTL {
					tx = endX - tw
				}
			}
			tx = max(startX, min(tx, endX+1-tw))
			tfg := spec.titleFG
			if !tfg.IsSet() {
				tfg = edgeFG(0, tx-x0)
			}
			b.drawText(tx, y0, endX-tx+1, visualTitle, tfg, spec.bg, NoColor, AttrBold, "")
		}
	}

	if hasBot && (!hasTop || y1 > y0) {
		startX := x0
		endX := x1
		if hasLeft {
			blIdx := 2*(r.W-1) + (r.H - 1)
			if r.H == 1 {
				blIdx = 0
			}
			b.setRune(x0, y1, g.BottomLeft, cornerFG(2, 3, blIdx), spec.bg)
			startX++
		}
		if hasRight && (!hasLeft || x1 > x0) {
			b.setRune(x1, y1, g.BottomRight, cornerFG(2, 1, (r.W-1)+(r.H-1)), spec.bg)
			endX--
		}
		botBase := (r.W - 1) + (r.H - 1)
		for x := max(startX, clipX0); x <= min(endX, clipX1); x++ {
			idx := botBase + (x1 - x)
			if r.H == 1 {
				idx = x - x0
			}
			b.setRune(x, y1, g.Bottom, edgeFG(2, idx), spec.bg)
		}
	}

	startY := y0
	endY := y1
	if hasTop {
		startY++
	}
	if hasBot {
		endY--
	}
	leftBase := 2*(r.W-1) + (r.H - 1)
	for y := max(startY, clipY0); y <= min(endY, clipY1); y++ {
		if hasLeft {
			idx := leftBase + (y1 - y)
			if r.W == 1 {
				idx = y - y0
			}
			b.setRune(x0, y, g.Left, edgeFG(3, idx), spec.bg)
		}
		if hasRight && (!hasLeft || x1 > x0) {
			b.setRune(x1, y, g.Right, edgeFG(1, (r.W-1)+(y-y0)), spec.bg)
		}
	}
}

// kittyUnderlayBaseZ is the base Kitty z-index for underlay placements that draw
// above cell backgrounds and beneath terminal text (-2^30 <= z < 0 per Kitty spec).
const kittyUnderlayBaseZ int32 = -1 << 20

// drawImage renders an immutable [Framebuffer] with its precomputed ContentHash and opacity.
func (b *Buffer) drawImage(id uint32, rect Rect, img *Framebuffer, hash uint64, opaque bool, mode GraphicsMode) {
	b.drawImageZ(id, rect, img, hash, opaque, mode, false)
}

// drawImageUnderlay renders an immutable [Framebuffer] at a negative Kitty z-index
// (above cell backgrounds, beneath terminal text) without blanking existing cells.
func (b *Buffer) drawImageUnderlay(id uint32, rect Rect, img *Framebuffer, hash uint64, opaque bool, mode GraphicsMode) {
	b.drawImageZ(id, rect, img, hash, opaque, mode, true)
}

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

func (b *Buffer) drawImageZ(id uint32, rect Rect, img *Framebuffer, hash uint64, opaque bool, mode GraphicsMode, underlay bool) {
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
		b.blitQuadrant(rect, img)
		return
	case GraphicsSextant:
		b.blitSextant(rect, img)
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

	if id == 0 {
		h := fnv32Offset
		for _, v := range [4]int{vis.X, vis.Y, vis.W, vis.H} {
			h = fnv32Step(h, uint32(v))
		}
		id = sanitizePlacementID(h)
	}
	idx := b.imageIndex()
	id = idx.uniqueID(id)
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
	ids  map[uint32]struct{}
	rows [][]int32
}

func (b *Buffer) imageIndex() *imageIndex {
	idx := &b.imgIdx
	n := len(b.images)
	if idx.n == n && len(idx.rows) == b.Height && idx.ids != nil && (n == 0 || b.images[n-1].id == idx.last) {
		return idx
	}
	if idx.ids == nil {
		idx.ids = make(map[uint32]struct{}, 64)
	} else {
		clear(idx.ids)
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
	ix.ids[p.id] = struct{}{}
	for y := max(p.rect.Y, 0); y < min(p.rect.Y+p.rect.H, len(ix.rows)); y++ {
		ix.rows[y] = append(ix.rows[y], int32(i))
	}
	ix.n, ix.last = len(images), p.id
}

func (ix *imageIndex) uniqueID(id uint32) uint32 {
	id = sanitizePlacementID(id)
	for {
		if _, taken := ix.ids[id]; !taken {
			return id
		}
		id = nextPlacementID(id)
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

const (
	imageCoverCacheMaxEntries = 4096
	imageCoverCacheMaxBytes   = 4 << 20
	imageCoverEntryOverhead   = 96
)

func (m *imageCoverMask) byteSize() int { return imageCoverEntryOverhead + len(m.cells) }

var (
	imageCoverMu    sync.Mutex
	imageCoverCache = pixelCache[imageCoverKey, *imageCoverMask]{
		m:          make(map[imageCoverKey]*imageCoverMask, 256),
		maxEntries: imageCoverCacheMaxEntries,
		maxBytes:   imageCoverCacheMaxBytes,
	}
	opaqueImageCover = &imageCoverMask{all: true}
)

func imageCoverFor(img *Framebuffer, hash uint64, cols, rows int) *imageCoverMask {
	if !img.valid() || cols <= 0 || rows <= 0 {
		return opaqueImageCover
	}
	key := imageCoverKey{hash: hash, w: img.Width, h: img.Height, cols: cols, rows: rows}
	imageCoverMu.Lock()
	if m, ok := imageCoverCache.m[key]; ok {
		imageCoverMu.Unlock()
		return m
	}
	imageCoverMu.Unlock()

	mask := computeImageCover(img, cols, rows)

	imageCoverMu.Lock()
	if prev, ok := imageCoverCache.m[key]; ok {
		imageCoverMu.Unlock()
		return prev
	}
	imageCoverCache.put(key, mask)
	imageCoverMu.Unlock()
	return mask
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

func ensureUniqueImageID(id uint32, existingA, existingB []placement) uint32 {
	id = sanitizePlacementID(id)
	for {
		conflict := false
		for i := range existingA {
			if existingA[i].id == id {
				conflict = true
				break
			}
		}
		if !conflict {
			for i := range existingB {
				if existingB[i].id == id {
					conflict = true
					break
				}
			}
		}
		if !conflict {
			return id
		}
		id = nextPlacementID(id)
	}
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

type tintCacheEntry struct {
	pb    *Framebuffer
	hash  uint64
	stamp uint64
}

const (
	tintCacheMaxEntries = 2048
	tintCacheMaxBytes   = 96 << 20
)

var tintCache = struct {
	sync.Mutex
	m                    map[tintCacheKey]*tintCacheEntry
	bytes                int
	clock                uint64
	maxEntries, maxBytes int
}{m: make(map[tintCacheKey]*tintCacheEntry, 64), maxEntries: tintCacheMaxEntries, maxBytes: tintCacheMaxBytes}

func tintedPixels(src *Framebuffer, srcHash uint64, region pixelRect, tr, tg, tb, ta uint8) (*Framebuffer, uint64) {
	key := tintCacheKey{hash: srcHash, w: src.Width, h: src.Height, region: region, r: tr, g: tg, b: tb, a: ta}

	tintCache.Lock()
	tintCache.clock++
	if e, ok := tintCache.m[key]; ok {
		e.stamp = tintCache.clock
		pb, hash := e.pb, e.hash
		tintCache.Unlock()
		return pb, hash
	}
	tintCache.Unlock()

	pw, ph := src.Width, src.Height
	cp := NewFramebuffer(pw, ph)

	sa := uint32(ta)
	invSA := 255 - sa
	sR := uint32(tr)*sa + 127
	sG := uint32(tg)*sa + 127
	sB := uint32(tb)*sa + 127
	srcPix := src.Pix[:pw*ph*4]
	pix := cp.Pix[:pw*ph*4]
	if region.X == 0 && region.Y == 0 && region.W == pw && region.H == ph {
		for off := 0; off < len(srcPix); off += 4 {
			a := srcPix[off+3]
			if a == 0 {
				continue
			}
			pix[off+0] = uint8((sR + uint32(srcPix[off+0])*invSA) / 255)
			pix[off+1] = uint8((sG + uint32(srcPix[off+1])*invSA) / 255)
			pix[off+2] = uint8((sB + uint32(srcPix[off+2])*invSA) / 255)
			pix[off+3] = a
		}
	} else {
		copy(pix, srcPix)
		for py := region.Y; py < region.Y+region.H; py++ {
			rowOff := py * pw * 4
			for px := region.X; px < region.X+region.W; px++ {
				off := rowOff + px*4
				if pix[off+3] == 0 {
					continue
				}
				pix[off+0] = uint8((sR + uint32(pix[off+0])*invSA) / 255)
				pix[off+1] = uint8((sG + uint32(pix[off+1])*invSA) / 255)
				pix[off+2] = uint8((sB + uint32(pix[off+2])*invSA) / 255)
			}
		}
	}

	h := fnv64Offset
	h = fnv64Mix(h, srcHash)
	h = fnv64Mix(h, uint64(src.Width)<<32|uint64(uint32(src.Height)))
	h = fnv64Mix(h, uint64(uint32(region.X))<<32|uint64(uint32(region.Y)))
	h = fnv64Mix(h, uint64(uint32(region.W))<<32|uint64(uint32(region.H)))
	h = fnv64Mix(h, uint64(tr)<<24|uint64(tg)<<16|uint64(tb)<<8|uint64(ta))
	h = fnv64Mix(h, 0x74696E74)

	tintCache.Lock()
	if e, ok := tintCache.m[key]; ok {
		e.stamp = tintCache.clock
		pb, hash := e.pb, e.hash
		tintCache.Unlock()
		return pb, hash
	}
	if len(cp.Pix) > tintCache.maxBytes {
		tintCache.Unlock()
		return cp, h
	}
	tintCache.m[key] = &tintCacheEntry{pb: cp, hash: h, stamp: tintCache.clock}
	tintCache.bytes += len(cp.Pix)
	if len(tintCache.m) > tintCache.maxEntries || tintCache.bytes > tintCache.maxBytes {
		evictTintCacheLocked(key)
	}
	tintCache.Unlock()
	return cp, h
}

func evictTintCacheLocked(keep tintCacheKey) {
	type aged struct {
		key   tintCacheKey
		stamp uint64
	}
	order := make([]aged, 0, len(tintCache.m))
	for k, e := range tintCache.m {
		if k != keep {
			order = append(order, aged{key: k, stamp: e.stamp})
		}
	}
	slices.SortFunc(order, func(a, b aged) int { return cmp.Compare(a.stamp, b.stamp) })
	for _, o := range order {
		if len(tintCache.m) <= tintCache.maxEntries/2 && tintCache.bytes <= tintCache.maxBytes/2 {
			break
		}
		tintCache.bytes -= len(tintCache.m[o.key].pb.Pix)
		delete(tintCache.m, o.key)
	}
}

func (b *Buffer) tintImagesInRect(r Rect, tint Color) {
	if len(b.images) == 0 || r.Empty() || !tint.IsSet() || tint.IsOpaque() {
		return
	}
	sr, sg, sb := tint.ResolveRGB()
	sa := tint.A
	if sa == 0 {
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
		img.pixels, img.hash = tintedPixels(img.pixels, img.hash, region, sr, sg, sb, sa)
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
			art.paintCells(b, n.contentRect, &n.theme)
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

func (b *Buffer) occludeProtocolImagesMasked(r, opaqueFill Rect, proto GraphicsMode) {
	b.occludeImagesMasked(r, opaqueFill, proto)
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
	if cov == inter {
		return
	}
	strips := [4]Rect{
		{X: inter.X, Y: inter.Y, W: inter.W, H: cov.Y - inter.Y},
		{X: inter.X, Y: cov.Y + cov.H, W: inter.W, H: (inter.Y + inter.H) - (cov.Y + cov.H)},
		{X: inter.X, Y: cov.Y, W: cov.X - inter.X, H: cov.H},
		{X: cov.X + cov.W, Y: cov.Y, W: (inter.X + inter.W) - (cov.X + cov.W), H: cov.H},
	}
	for _, s := range strips {
		if !s.Empty() {
			b.blitPlacementCells(img, s)
		}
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
		pieces := [4]Rect{
			{X: orig.X, Y: orig.Y, W: orig.W, H: inter.Y - orig.Y},
			{X: orig.X, Y: inter.Y + inter.H, W: orig.W, H: (orig.Y + orig.H) - (inter.Y + inter.H)},
			{X: orig.X, Y: inter.Y, W: inter.X - orig.X, H: inter.H},
			{X: inter.X + inter.W, Y: inter.Y, W: (orig.X + orig.W) - (inter.X + inter.W), H: inter.H},
		}
		for pi, sub := range pieces {
			if sub.Empty() {
				continue
			}
			subID := deriveSubPlacementID(img.id, uint32(pi+1), sub)
			subID = ensureUniqueImageID(subID, next, b.images[idx+1:])
			part := img
			part.id, part.rect = subID, sub
			part.src = normalizeSourceRect(img.pixels, subSourceRect(src, orig, sub))
			next = append(next, part)
		}
	}
	if next != nil {
		b.images = next
		b.imgIdx.n = -1
	}
}
