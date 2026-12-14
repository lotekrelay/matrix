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
	Rune           rune
	Grapheme       string // Empty in 99.9% of cells (single-rune fast path)
	Width          uint8  // 0 = continuation of wide char, 1 = normal, 2 = wide
	FG             Color
	BG             Color
	UnderlineColor Color
	Attrs          TextAttr
	linkID         uint32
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

// Equal reports whether two [Cell] values from the same [Buffer] have identical glyph, colors,
// attributes, width, and interned hyperlink.
func (c Cell) Equal(o Cell) bool {
	return sameCell(&c, &o)
}

func compositeOver(src, dst, backdrop Color) Color {
	if !src.IsSet() || src.FloatAlpha() <= 1e-7 {
		return dst.toCellColor()
	}
	if src.IsOpaque() {
		return src.toCellColor()
	}
	if !dst.IsSet() {
		return src.toCellColor()
	}
	return src.BlendOverBackdrop(dst, backdrop).toCellColor()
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

// StringWidth computes the exact terminal display column width of s.
func StringWidth(s string) int {
	if w, ok := narrowWidth(s); ok {
		return w
	}
	return uniseg.StringWidth(s)
}

// Truncate clips s to at most maxW display columns, appending ellipsis if truncated.
func Truncate(s string, maxW int, ellipsis string) string {
	if maxW <= 0 {
		return ""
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
func WrapText(s string, maxW int, mode TextWrap) []string {
	if maxW <= 0 {
		return nil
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
		words := strings.FieldsFunc(raw, isBreakingSpace)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		curW := 0
		for _, word := range words {
			ww := StringWidth(word)
			if cur == "" {
				if ww <= maxW {
					cur = word
					curW = ww
				} else {
					parts := wrapChars(word, maxW)
					out = append(out, parts[:len(parts)-1]...)
					cur = parts[len(parts)-1]
					curW = StringWidth(cur)
				}
				continue
			}
			if curW+1+ww <= maxW {
				cur += " " + word
				curW += 1 + ww
			} else {
				out = append(out, cur)
				if ww <= maxW {
					cur = word
					curW = ww
				} else {
					parts := wrapChars(word, maxW)
					out = append(out, parts[:len(parts)-1]...)
					cur = parts[len(parts)-1]
					curW = StringWidth(cur)
				}
			}
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	return out
}

// ExpandTabs replaces every tab in s with spaces reaching the next tabWidth multiple.
func ExpandTabs(s string, tabWidth int) string {
	if strings.IndexByte(s, '\t') < 0 {
		return s
	}
	if tabWidth < 1 {
		tabWidth = 1
	}
	var sb strings.Builder
	sb.Grow(len(s) + 8)
	col := 0
	for len(s) > 0 {
		i := strings.IndexAny(s, "\t\n")
		if i < 0 {
			sb.WriteString(s)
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
	return sb.String()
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
}

// wrapStyledSpans wraps a sequence of inline [Span] runs across maxW columns while preserving
// per-span styles, attributes, and hyperlinks across line breaks.
func wrapStyledSpans(spans []Span, base Style, maxW int, mode TextWrap) []styledLine {
	if maxW <= 0 || len(spans) == 0 {
		return nil
	}
	type graphemeTok struct {
		str   string
		w     int
		space bool
		nl    bool
		st    *Style
	}
	var toks []graphemeTok
	for _, sp := range spans {
		merged := base.Merge(sp.Style)
		expanded := ExpandTabs(sp.Text, 4)
		for idx, part := range strings.Split(expanded, "\n") {
			if idx > 0 {
				toks = append(toks, graphemeTok{nl: true, st: &merged})
			}
			gr := uniseg.NewGraphemes(part)
			for gr.Next() {
				s := gr.Str()
				w := gr.Width()
				if w <= 0 {
					continue
				}
				r, _ := utf8.DecodeRuneInString(s)
				toks = append(toks, graphemeTok{
					str:   s,
					w:     w,
					space: len(s) == 1 && isBreakingSpace(r),
					st:    &merged,
				})
			}
		}
	}

	// Share the merged style across graphemes in a run. Build the text once
	// instead of copying a growing prefix on every character.
	var run strings.Builder
	var current *Style
	appendTok := func(line *styledLine, str string, w int, st *Style) {
		if str == "" {
			return
		}
		if len(line.spans) == 0 || current != st {
			run.Reset()
			current = st
			line.spans = append(line.spans, Span{Style: *st})
		}
		run.WriteString(str)
		line.spans[len(line.spans)-1].Text = run.String()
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

	var lines []styledLine
	for _, para := range rawParagraphs {
		if len(para) == 0 {
			lines = append(lines, styledLine{})
			continue
		}
		switch mode {
		case WrapNone:
			var ln styledLine
			for _, tk := range para {
				appendTok(&ln, tk.str, tk.w, tk.st)
			}
			lines = append(lines, ln)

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
			lines = append(lines, ln)

		case WrapChar:
			var ln styledLine
			for _, tk := range para {
				if ln.width+tk.w > maxW && ln.width > 0 {
					lines = append(lines, ln)
					ln = styledLine{}
				}
				appendTok(&ln, tk.str, tk.w, tk.st)
			}
			if ln.width > 0 || len(ln.spans) > 0 {
				lines = append(lines, ln)
			}

		default: // WrapWord
			var ln styledLine
			i := 0
			for i < len(para) {
				if para[i].space {
					j := i
					for j < len(para) && para[j].space {
						j++
					}
					if ln.width > 0 && j < len(para) {
						// Find next word width to decide whether space fits on this line.
						wordW := 0
						for k := j; k < len(para) && !para[k].space; k++ {
							wordW += para[k].w
						}
						if ln.width+1+wordW <= maxW {
							appendTok(&ln, " ", 1, para[i].st)
						} else {
							lines = append(lines, ln)
							ln = styledLine{}
						}
					}
					i = j
					continue
				}
				j := i
				wordW := 0
				for j < len(para) && !para[j].space {
					wordW += para[j].w
					j++
				}
				if wordW <= maxW {
					if ln.width+wordW > maxW && ln.width > 0 {
						lines = append(lines, ln)
						ln = styledLine{}
					}
					for k := i; k < j; k++ {
						appendTok(&ln, para[k].str, para[k].w, para[k].st)
					}
				} else {
					for k := i; k < j; k++ {
						if ln.width+para[k].w > maxW && ln.width > 0 {
							lines = append(lines, ln)
							ln = styledLine{}
						}
						appendTok(&ln, para[k].str, para[k].w, para[k].st)
					}
				}
				i = j
			}
			if ln.width > 0 || len(ln.spans) > 0 {
				lines = append(lines, ln)
			} else {
				lines = append(lines, styledLine{})
			}
		}
	}
	return lines
}

// Buffer is a 2D terminal cell surface supporting clipping, Porter-Duff alpha compositing,
// wide-character integrity, OSC 8 hyperlinks, and native Kitty/Sixel pixel placements.
type Buffer struct {
	Width  int
	Height int
	Cells  []Cell
	Caps   Capabilities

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

// NewBuffer allocates a [Buffer] of size w x h filled with blank cells.
func NewBuffer(w, h int) *Buffer {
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
	b.Clear(DefaultColor)
	return b
}

// Resize resizes the buffer, reusing backing storage when possible, and clears to [DefaultColor].
func (b *Buffer) Resize(w, h int) {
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
	b.Clear(DefaultColor)
}

// Clear resets the entire buffer to blank cells with the given background color.
func (b *Buffer) Clear(bg Color) {
	cell := blankCell(bg)
	if len(b.Cells) > 0 {
		b.Cells[0] = cell
		for filled := 1; filled < len(b.Cells); filled *= 2 {
			copy(b.Cells[filled:], b.Cells[:filled])
		}
	}
	b.opaque = bg.IsSet() && bg.IsOpaque()
	b.resetFrame()
}

// ClearTransparent resets the entire buffer to transparent sentinel cells for offscreen layer compositing.
func (b *Buffer) ClearTransparent() {
	if len(b.Cells) > 0 {
		b.Cells[0] = transparentCell()
		for filled := 1; filled < len(b.Cells); filled *= 2 {
			copy(b.Cells[filled:], b.Cells[:filled])
		}
	}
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
	blank := blankCell(bg)
	first := b.Cells[r.Y*b.Width+x0 : r.Y*b.Width+x1]
	first[0] = blank
	for filled := 1; filled < len(first); filled *= 2 {
		copy(first[filled:], first[:filled])
	}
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

// BlitRect copies a sub-rectangle region from an opaque same-sized source [Buffer] into b.
func (b *Buffer) BlitRect(src *Buffer, region Rect) {
	if src == nil || !src.opaque || src.Width != b.Width || src.Height != b.Height {
		b.Blit(src, 0, 0)
		return
	}
	vis := region.Intersect(b.clip)
	if vis.Empty() {
		return
	}
	if len(src.images) > 0 {
		b.PushClip(vis)
		b.Blit(src, 0, 0)
		b.PopClip()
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
			left.Rune, left.Grapheme, left.Width = ' ', "", 1
		}
	}
	if x < b.Width {
		if right := &b.Cells[rowBase+x]; right.Width == 0 && !right.isTransparent() && (x == 0 || b.Cells[rowBase+x-1].Width != 2) {
			right.Rune, right.Grapheme, right.Width = ' ', "", 1
		}
	}
}

// Blit composites an offscreen layer [Buffer] src onto b at (dstX, dstY).
func (b *Buffer) Blit(src *Buffer, dstX, dstY int) {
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
			if sc := &src.Cells[srcRow+sx]; sc.Width == 1 && sc.linkID == 0 && sc.BG.IsOpaque() && (!sc.FG.IsSet() || sc.FG.IsOpaque()) {
				if dst := &b.Cells[dstRow+x]; dst.Width == 1 {
					under := dst.FG
					*dst = *sc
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
				dst := &b.Cells[dstRow+x]
				if dst.isTransparent() {
					*dst = Cell{Width: 1, FG: NoColor, BG: c.BG}
				} else {
					dst.BG = compositeOver(c.BG, dst.BG, backdrop)
					if dst.FG.IsSet() {
						dst.FG = compositeOver(c.BG, dst.FG, backdrop)
					}
				}
				continue
			}
			if c.linkID != 0 {
				c.linkID = b.internLink(src.linkURL(c.linkID))
			}
			if c.Width == 1 && c.BG.IsSet() && c.BG.IsOpaque() && (!c.FG.IsSet() || c.FG.IsOpaque()) {
				dstIdx := dstRow + x
				existing := b.Cells[dstIdx]
				if existing.Width == 1 {
					if !c.FG.IsSet() {
						c.FG = existing.FG
					}
					b.Cells[dstIdx] = c
					continue
				}
			}
			b.SetCell(x, y, c)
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
		if clipped != shifted && img.pixels != nil && img.pixels.Width > 0 && img.pixels.Height > 0 {
			cp.src = normalizeSourceRect(img.pixels, subSourceRect(img.sourceRect(), shifted, clipped))
		}
		idx := b.imageIndex()
		cp.id = idx.uniqueID(cp.id)
		cp.zIndex = max(cp.zIndex, idx.nextZIndex(b.images, clipped))
		b.images = append(b.images, cp)
		idx.appended(b.images)
	}
}

// PushClip restricts subsequent drawing operations to the intersection of the active clip and r.
func (b *Buffer) PushClip(r Rect) {
	b.clipStack = append(b.clipStack, b.clip)
	b.clip = b.clip.Intersect(r)
}

// PopClip restores the previous clip rectangle pushed by [Buffer.PushClip].
func (b *Buffer) PopClip() {
	if n := len(b.clipStack); n > 0 {
		b.clip = b.clipStack[n-1]
		b.clipStack = b.clipStack[:n-1]
	}
}

// Clip returns the buffer's currently active clip rectangle.
func (b *Buffer) Clip() Rect { return b.clip }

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
	b.ClearTransparent()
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

// SetCell writes a cell at (x, y) respecting clipping, alpha compositing, and wide-character cleanup.
func (b *Buffer) SetCell(x, y int, c Cell) {
	if !b.clip.Contains(x, y) {
		if b.regionActive && c.Width == 2 && x >= 0 && x == b.region.X-1 && y >= b.region.Y && y < b.region.Y+b.region.H {
			b.regionCut = true
		}
		return
	}
	idx := y*b.Width + x
	existing := b.Cells[idx]

	if existing.Width == 0 && x > 0 {
		leftIdx := idx - 1
		if b.Cells[leftIdx].Width == 2 {
			b.Cells[leftIdx].Rune = ' '
			b.Cells[leftIdx].Grapheme = ""
			b.Cells[leftIdx].Width = 1
		}
	}
	if existing.Width == 2 && x+1 < b.Width {
		rightIdx := idx + 1
		if b.Cells[rightIdx].Width == 0 {
			b.Cells[rightIdx].Rune = ' '
			b.Cells[rightIdx].Grapheme = ""
			b.Cells[rightIdx].Width = 1
		}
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
		c.FG = c.FG.BlendOverBackdrop(c.BG, backdrop).toCellColor()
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
				b.Cells[nextIdx+1].Rune = ' '
				b.Cells[nextIdx+1].Grapheme = ""
				b.Cells[nextIdx+1].Width = 1
			}
			b.Cells[nextIdx] = wideContinuation(c.FG, c.BG, c.UnderlineColor, c.Attrs, c.linkID)
		} else {
			b.Cells[idx].Rune = ' '
			b.Cells[idx].Grapheme = ""
			b.Cells[idx].Width = 1
			if b.regionActive && x+1 == b.region.X+b.region.W && x+1 < b.Width {
				b.regionCut = true
			}
		}
	}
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

func (b *Buffer) setRune(x, y int, ch rune, fg, bg Color) {
	b.SetCell(x, y, Cell{Rune: ch, Width: 1, FG: fg, BG: bg})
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

// FillRect fills r with a background color (alpha-blending if translucent) and optional rune.
// When ch == 0 and bg is translucent, existing glyphs and native images are preserved and tinted.
func (b *Buffer) FillRect(r Rect, bg Color, ch rune) {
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
		firstRow[0] = cell
		for filled := 1; filled < len(firstRow); filled *= 2 {
			copy(firstRow[filled:], firstRow[:filled])
		}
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
	for y := ir.Y; y < ir.Y+ir.H; y++ {
		rowBase := y * b.Width
		b.dirtyRows[y] = true
		if !preserveGlyph {
			b.splitWideAtEdges(rowBase, ir.X, ir.X+ir.W)
		}
		for x := ir.X; x < ir.X+ir.W; x++ {
			idx := rowBase + x
			if preserveGlyph {
				cur := b.Cells[idx]
				if cur.isTransparent() {
					b.Cells[idx] = Cell{Width: 1, FG: NoColor, BG: bg.toCellColor()}
					continue
				}
				cur.BG = compositeOver(bg, cur.BG, backdrop)
				if cur.FG.IsSet() {
					cur.FG = compositeOver(bg, cur.FG, backdrop)
				}
				b.Cells[idx] = cur
				continue
			}
			cell := Cell{
				Rune:  ch,
				Width: 1,
				FG:    DefaultColor,
				BG:    bg.toCellColor(),
			}
			if !bg.IsSet() {
				cell.BG = b.Cells[idx].BG
			} else if !bg.IsOpaque() {
				cell.BG = compositeOver(bg, b.Cells[idx].BG, backdrop)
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
		lead := &b.Cells[rowBase+x0-1]
		lead.Rune, lead.Grapheme, lead.Width = ' ', "", 1
	}
	if x1 > 0 && x1 < b.Width && b.Cells[rowBase+x1].Width == 0 && b.Cells[rowBase+x1-1].Width == 2 {
		cont := &b.Cells[rowBase+x1]
		cont.Rune, cont.Grapheme, cont.Width = ' ', "", 1
	}
}

// DrawShadow renders a subtle translucent drop shadow along the right and bottom edges of r.
func (b *Buffer) DrawShadow(r Rect, shadowColor Color) {
	if r.Empty() || !shadowColor.IsSet() {
		return
	}
	b.FillRect(Rect{X: r.X + r.W, Y: r.Y + 1, W: 1, H: r.H}, shadowColor, 0)
	b.FillRect(Rect{X: r.X + 1, Y: r.Y + r.H, W: r.W - 1, H: 1}, shadowColor, 0)
}

// DrawText renders a single line of text at (x, y) clipped to maxW cells, returning columns drawn.
func (b *Buffer) DrawText(x, y, maxW int, s string, fg, bg, ulColor Color, attrs TextAttr, linkURL string) int {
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

	if isPurePrintableASCII(s) {
		n := min(len(s), maxW)
		for i := max(0, clipX0-x); i < min(n, clipX1-x); i++ {
			if dst := &b.Cells[rowBase+x+i]; direct && dst.Width == 1 {
				under := dst.BG
				*dst = cell
				dst.Rune = rune(s[i])
				if keepBG {
					dst.BG = under
				}
				dirty = true
			} else {
				sc := cell
				sc.FG, sc.BG = fg, bg
				sc.Rune = rune(s[i])
				b.SetCell(x+i, y, sc)
			}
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
				if dst := &b.Cells[rowBase+cx]; direct && dst.Width == 1 {
					under := dst.BG
					*dst = cell
					dst.Rune, dst.Grapheme, dst.Width = r, "", 1
					if keepBG {
						dst.BG = under
					}
					dirty = true
				} else {
					sc := cell
					sc.FG, sc.BG = fg, bg
					sc.Rune, sc.Grapheme, sc.Width = r, "", 1
					b.SetCell(cx, y, sc)
				}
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
			sc.Grapheme = cluster
		}
		b.SetCell(x+col, y, sc)
		col += w
	}
	if dirty {
		b.dirtyRows[y] = true
	}
	return col
}

// DrawGradientText draws a single line of text smoothly interpolating FG in OKLCH space between from and to.
func (b *Buffer) DrawGradientText(x, y, maxW int, s string, from, to, bg, ulColor Color, attrs TextAttr, linkURL string) int {
	totalW := StringWidth(s)
	if totalW <= 0 || maxW <= 0 {
		return 0
	}
	var linkID uint32
	if linkURL != "" {
		linkID = b.internLink(linkURL)
	}
	totalW = min(totalW, maxW)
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
		fg := LerpOKLCH(from, to, t)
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
			cell.Grapheme = cluster
		}
		b.SetCell(x+col, y, cell)
		col += w
	}
	return col
}

// DrawSpansLine renders an already-wrapped sequence of inline [Span] runs consecutively on row y.
func (b *Buffer) DrawSpansLine(x, y, maxW int, spans []Span, fallbackFG, fallbackBG Color) int {
	return b.drawSpansLine(x, y, maxW, spans, nil, fallbackFG, fallbackBG)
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
			col += b.DrawGradientText(x+col, y, rem, sp.Text, gradFrom, gradTo, bg, ul, attrs, link)
		} else {
			col += b.DrawText(x+col, y, rem, sp.Text, fg, bg, ul, attrs, link)
		}
	}
	return col
}

// DrawBorder paints a Unicode box border around r with an optional embedded top-edge title.
func (b *Buffer) DrawBorder(r Rect, kind BorderKind, sides BorderSides, fg, bg Color, title string, titleAlign TextAlign, titleFG Color) {
	if kind == BorderNone || r.W <= 0 || r.H <= 0 {
		return
	}
	g := kind.glyphs()
	const maxExtent = 1 << 30
	r.W, r.H = min(r.W, maxExtent), min(r.H, maxExtent)
	clip := b.Clip()
	clipX0, clipX1 := clip.X, clip.X+clip.W-1
	clipY0, clipY1 := clip.Y, clip.Y+clip.H-1
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W-1, r.Y+r.H-1

	hasTop := sides.HasTop()
	hasBot := sides.HasBottom()
	hasLeft := sides.HasLeft()
	hasRight := sides.HasRight()

	put := func(x, y int, ch rune) {
		b.SetCell(x, y, Cell{Rune: ch, Width: 1, FG: fg, BG: bg})
	}

	if hasTop {
		startX := x0
		endX := x1
		if hasLeft {
			put(x0, y0, g.topLeft)
			startX++
		}
		if hasRight && x1 > x0 {
			put(x1, y0, g.topRight)
			endX--
		}
		for x := max(startX, clipX0); x <= min(endX, clipX1); x++ {
			put(x, y0, g.top)
		}
		if title != "" && endX-startX >= 2 {
			avail := endX - startX + 1
			padded := " " + title + " "
			tw := StringWidth(padded)
			if tw > avail {
				padded = Truncate(padded, avail, "…")
				tw = StringWidth(padded)
			}
			tx := startX + 1
			switch titleAlign {
			case TextCenter:
				tx = startX + (avail-tw)/2
			case TextRight:
				tx = endX - tw
			}
			tx = max(startX, min(tx, endX+1-tw))
			tfg := titleFG
			if !tfg.IsSet() {
				tfg = fg
			}
			b.DrawText(tx, y0, endX-tx+1, padded, tfg, bg, NoColor, AttrBold, "")
		}
	}

	if hasBot && y1 > y0 {
		startX := x0
		endX := x1
		if hasLeft {
			put(x0, y1, g.bottomLeft)
			startX++
		}
		if hasRight && x1 > x0 {
			put(x1, y1, g.botRight)
			endX--
		}
		for x := max(startX, clipX0); x <= min(endX, clipX1); x++ {
			put(x, y1, g.bottom)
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
	for y := max(startY, clipY0); y <= min(endY, clipY1); y++ {
		if hasLeft {
			put(x0, y, g.left)
		}
		if hasRight && x1 > x0 {
			put(x1, y, g.right)
		}
	}
}

// DrawImage renders img into rect using mode, resolving [GraphicsAuto] against b.Caps.
func (b *Buffer) DrawImage(rect Rect, img *Framebuffer, mode GraphicsMode) {
	b.drawImageWithID(0, rect, img, mode)
}

// drawImageWithID renders img into rect with a stable placement ID for zero-retransmit Kitty diffing.
func (b *Buffer) drawImageWithID(id uint32, rect Rect, img *Framebuffer, mode GraphicsMode) {
	b.drawImageInternal(id, rect, img, 0, false, mode)
}

// drawImagePrehashed renders an immutable [Framebuffer] with a precomputed ContentHash.
func (b *Buffer) drawImagePrehashed(id uint32, rect Rect, img *Framebuffer, preHash uint64, mode GraphicsMode) {
	b.drawImageInternal(id, rect, img, preHash, true, mode)
}

func (b *Buffer) drawImageInternal(id uint32, rect Rect, img *Framebuffer, preHash uint64, hasPreHash bool, mode GraphicsMode) {
	if img == nil || img.Width <= 0 || img.Height <= 0 || rect.Empty() {
		return
	}
	vis := rect.Intersect(b.clip)
	if vis.Empty() {
		return
	}

	resolved := resolveGraphicsMode(mode, b.Caps)
	switch resolved {
	case GraphicsHalfBlock:
		b.BlitHalfBlock(rect, img)
		return
	case GraphicsQuadrant:
		b.BlitQuadrant(rect, img)
		return
	case GraphicsSextant:
		b.BlitSextant(rect, img)
		return
	case GraphicsBraille:
		b.BlitBraille(rect, img)
		return
	case GraphicsASCII:
		b.BlitASCII(rect, img)
		return
	}

	b.notePlacement(rect)
	var src pixelRect
	if vis != rect {
		src = normalizeSourceRect(img, subSourceRect(pixelRect{W: img.Width, H: img.Height}, rect, vis))
	}

	if id == 0 {
		h := uint32(2166136261)
		for _, v := range [4]int{vis.X, vis.Y, vis.W, vis.H} {
			h ^= uint32(v)
			h *= 16777619
		}
		id = sanitizePlacementID(h)
	}
	idx := b.imageIndex()
	id = idx.uniqueID(id)
	zIndex := idx.nextZIndex(b.images, vis)

	hash := preHash
	if !hasPreHash {
		hash = img.ContentHash()
	}

	var cover *imageCoverMask
	if resolved == GraphicsKitty {
		cover = imageCoverFor(img, hash, rect.W, rect.H)
	}
	for cy := vis.Y; cy < vis.Y+vis.H; cy++ {
		for cx := vis.X; cx < vis.X+vis.W; cx++ {
			if cover != nil && !cover.opaqueAt(cx-rect.X, cy-rect.Y) {
				continue
			}
			existingBG := b.At(cx, cy).BG
			b.SetCell(cx, cy, blankCell(existingBG))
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

func (idx *imageIndex) appended(images []placement) {
	i := len(images) - 1
	p := &images[i]
	idx.ids[p.id] = struct{}{}
	for y := max(p.rect.Y, 0); y < min(p.rect.Y+p.rect.H, len(idx.rows)); y++ {
		idx.rows[y] = append(idx.rows[y], int32(i))
	}
	idx.n, idx.last = len(images), p.id
}

func (idx *imageIndex) uniqueID(id uint32) uint32 {
	id = sanitizePlacementID(id)
	for {
		if _, taken := idx.ids[id]; !taken {
			return id
		}
		id = sanitizePlacementID(id*1664525 + 1013904223)
	}
}

func (idx *imageIndex) nextZIndex(images []placement, vis Rect) int32 {
	var z int32
	for y := max(vis.Y, 0); y < min(vis.Y+vis.H, len(idx.rows)); y++ {
		for _, i := range idx.rows[y] {
			if p := &images[i]; p.zIndex >= z && p.rect.X < vis.X+vis.W && p.rect.X+p.rect.W > vis.X {
				z = p.zIndex + 1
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

var imageCoverCache = struct {
	sync.Mutex
	m     map[imageCoverKey]*imageCoverMask
	bytes int
}{m: make(map[imageCoverKey]*imageCoverMask, 256)}

var opaqueImageCover = &imageCoverMask{all: true}

func imageCoverCost(m *imageCoverMask) int { return imageCoverEntryOverhead + len(m.cells) }

func imageCoverFor(img *Framebuffer, hash uint64, cols, rows int) *imageCoverMask {
	if img == nil || cols <= 0 || rows <= 0 || img.Width <= 0 || img.Height <= 0 || len(img.Pix) < img.Width*img.Height*4 {
		return opaqueImageCover
	}
	key := imageCoverKey{hash: hash, w: img.Width, h: img.Height, cols: cols, rows: rows}
	imageCoverCache.Lock()
	if m, ok := imageCoverCache.m[key]; ok {
		imageCoverCache.Unlock()
		return m
	}
	imageCoverCache.Unlock()

	mask := computeImageCover(img, cols, rows)

	imageCoverCache.Lock()
	if prev, ok := imageCoverCache.m[key]; ok {
		imageCoverCache.Unlock()
		return prev
	}
	cost := imageCoverCost(mask)
	if len(imageCoverCache.m) >= imageCoverCacheMaxEntries || imageCoverCache.bytes+cost > imageCoverCacheMaxBytes {
		for len(imageCoverCache.m) > 0 &&
			(len(imageCoverCache.m) >= imageCoverCacheMaxEntries/2 || imageCoverCache.bytes+cost > imageCoverCacheMaxBytes/2) {
			n := 0
			for k, m := range imageCoverCache.m {
				if n&1 == 0 {
					imageCoverCache.bytes -= imageCoverCost(m)
					delete(imageCoverCache.m, k)
				}
				n++
			}
		}
	}
	imageCoverCache.m[key] = mask
	imageCoverCache.bytes += cost
	imageCoverCache.Unlock()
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
		id = sanitizePlacementID(id*1664525 + 1013904223)
	}
}

func deriveSubPlacementID(baseID, pieceIdx uint32, sub Rect) uint32 {
	h := uint32(2166136261) ^ baseID
	for _, v := range [5]uint32{pieceIdx, uint32(sub.X), uint32(sub.Y), uint32(sub.W), uint32(sub.H)} {
		h ^= v
		h *= 16777619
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

	pw := src.Width
	cp := NewFramebuffer(pw, src.Height)
	copy(cp.Pix, src.Pix)

	sa := uint32(ta)
	invSA := 255 - sa
	sR := uint32(tr) * sa
	sG := uint32(tg) * sa
	sB := uint32(tb) * sa
	pix := cp.Pix
	for py := region.Y; py < region.Y+region.H; py++ {
		rowOff := py * pw * 4
		for px := region.X; px < region.X+region.W; px++ {
			off := rowOff + px*4
			if pix[off+3] == 0 {
				continue
			}
			pix[off+0] = uint8((sR + uint32(pix[off+0])*invSA + 127) / 255)
			pix[off+1] = uint8((sG + uint32(pix[off+1])*invSA + 127) / 255)
			pix[off+2] = uint8((sB + uint32(pix[off+2])*invSA + 127) / 255)
		}
	}

	h := uint64(14695981039346656037)
	mix := func(v uint64) {
		for range 8 {
			h ^= v & 0xFF
			h *= 1099511628211
			v >>= 8
		}
	}
	mix(srcHash)
	mix(uint64(src.Width)<<32 | uint64(uint32(src.Height)))
	mix(uint64(uint32(region.X))<<32 | uint64(uint32(region.Y)))
	mix(uint64(uint32(region.W))<<32 | uint64(uint32(region.H)))
	mix(uint64(tr)<<24 | uint64(tg)<<16 | uint64(tb)<<8 | uint64(ta))
	mix(0x74696E74)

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
		if img.pixels == nil || img.pixels.Width <= 0 || img.pixels.Height <= 0 || img.rect.Empty() {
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
	if img.pixels == nil || img.pixels.Width <= 0 || img.pixels.Height <= 0 || cells.Empty() {
		return
	}
	sub := subSourceRect(img.sourceRect(), img.rect, cells)
	pb := img.pixels
	if sub.X != 0 || sub.Y != 0 || sub.W != pb.Width || sub.H != pb.Height {
		pb = pb.SubImage(sub.X, sub.Y, sub.W, sub.H)
	}
	savedClip := b.clip
	b.clip = cells.Intersect(Rect{W: b.Width, H: b.Height})
	b.BlitHalfBlock(cells, pb)
	b.clip = savedClip
}

func (b *Buffer) occludeImagesInRect(r Rect) {
	b.occludeImages(r, GraphicsAuto)
}

func (b *Buffer) occludeProtocolImagesInRect(r Rect, proto GraphicsMode) {
	b.occludeImages(r, proto)
}

func (b *Buffer) occludeImages(r Rect, proto GraphicsMode) {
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

		b.blitPlacementCells(img, inter)

		orig := img.rect
		if img.pixels == nil || img.pixels.Width <= 0 || img.pixels.Height <= 0 || orig.Empty() {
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
			next = append(next, placement{
				id:       subID,
				rect:     sub,
				protocol: img.protocol,
				pixels:   img.pixels,
				hash:     img.hash,
				zIndex:   img.zIndex,
				src:      normalizeSourceRect(img.pixels, subSourceRect(src, orig, sub)),
			})
		}
	}
	if next != nil {
		b.images = next
		b.imgIdx.n = -1
	}
}
