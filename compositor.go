package matrix

import (
	"cmp"
	"math"
	"slices"
	"unicode/utf8"
)

// RenderFramebuffer composites the current mounted UI tree directly into a
// HiDPI RGBA [Framebuffer] using Matrix's unified pixel renderer, regardless
// of the host terminal's display capabilities. The image is the caller's to
// keep. Called from another goroutine while [Root.Run] is active, it waits for
// the loop to draw the image between frames, and returns nil if the root stops first.
func (e *Root) RenderFramebuffer(cellW, cellH int) (fb *Framebuffer) {
	if e == nil {
		return nil
	}
	_ = e.onLoop(func() error {
		fb = e.renderFramebuffer(cellW, cellH)
		return nil
	}, nil)
	return fb
}

func (e *Root) renderFramebuffer(cellW, cellH int) *Framebuffer {
	e.flushSync()
	e.mu.Lock()
	w, h := e.width, e.height
	th := e.theme
	e.mu.Unlock()
	if cellW <= 0 {
		cellW = defaultCellW
	}
	if cellH <= 0 {
		cellH = defaultCellH
	}
	baseBG, baseFG := themeBaseColors(th, false)
	fb := e.ensureCompositor(cellW, cellH).CompositeTree(e.host.Root, e.host.Portals, w, h, baseBG, baseFG, e.drawCaps())
	// The compositor draws every frame into the same buffer: hand back a copy.
	return fb.SubImage(0, 0, fb.Width, fb.Height)
}

func (e *Root) ensureCompositor(cellW, cellH int) *pixelCompositor {
	if e.compositor == nil {
		e.compositor = newPixelCompositor(cellW, cellH)
	} else {
		e.compositor.SetCellSize(cellW, cellH)
	}
	return e.compositor
}

func themeBaseColors(th Theme, inline bool) (baseBG, baseFG Color) {
	baseBG, baseFG = DefaultColor, DefaultColor
	if th.initialized {
		if th.FG.IsSet() {
			baseFG = th.FG
		}
		if th.BG.IsSet() && !inline {
			baseBG = th.BG
		}
	}
	return baseBG, baseFG
}

// shouldUseFullPixelFrame reports whether the whole screen is drawn as one image.
//
// That replaces the terminal's own text with a picture of text: it cannot be selected,
// searched or read by a screen reader, it is set in a font found on the machine the program
// runs on rather than the user's, every frame costs a full image, and a terminal that turns
// out not to draw the image shows nothing at all. So it is never chosen for the application:
// only [RenderPixels] asks for it, and only where the terminal has no way to put pixels
// under its text. Kitty graphics always can, so it never needs it.
func shouldUseFullPixelFrame(inline bool, mode SurfaceRenderMode, caps Capabilities, root *HostNode, portals []*HostNode) bool {
	if inline || mode != RenderPixels || caps.ColorProfile == ProfilePlain || caps.KittyGraphics {
		return false
	}
	if caps.ITerm2Graphics {
		return true
	}
	return caps.Sixel && treeHasMorphSurface(root, portals)
}

func fullPixelCellSize(caps Capabilities, cols int) (int, int) {
	cw, ch := cellPixels(caps)
	if caps.ITerm2Graphics && cols > 0 && cols*cw <= 1100 && cw <= 12 {
		cw *= 2
		ch *= 2
	}
	return cw, ch
}

func nodeHasMorphSurface(n *HostNode) bool {
	if n == nil {
		return false
	}
	if n.style.Morph {
		return true
	}
	for _, c := range n.children {
		if nodeHasMorphSurface(c) {
			return true
		}
	}
	return false
}

func treeHasMorphSurface(root *HostNode, portals []*HostNode) bool {
	if nodeHasMorphSurface(root) {
		return true
	}
	for _, p := range portals {
		if nodeHasMorphSurface(p) {
			return true
		}
	}
	return false
}

// mirrorFront makes Front show the cells of src, which reached the terminal as pixels.
func (d *diffRenderer) mirrorFront(src *Buffer) {
	if src == nil || src.Width <= 0 || src.Height <= 0 {
		return
	}
	d.frontMu.Lock()
	defer d.frontMu.Unlock()
	dst := d.Front
	total := src.Width * src.Height
	if cap(dst.Cells) >= total {
		dst.Cells = dst.Cells[:total]
	} else {
		dst.Cells = make([]Cell, total)
	}
	if cap(dst.dirtyRows) >= src.Height {
		dst.dirtyRows = dst.dirtyRows[:src.Height]
	} else {
		dst.dirtyRows = make([]bool, src.Height)
	}
	dst.Width, dst.Height = src.Width, src.Height
	copy(dst.Cells, src.Cells)
}

// coverWithSixel puts frame, an image of the whole screen, over the cells of Back as a Sixel placement like
// any other, and in place of those in Back. The last row shows its cells; see
// [diffRenderer.keepSixelOffLastRow].
func (d *diffRenderer) coverWithSixel(frame *Framebuffer) {
	d.keepSixelOffLastRow()
	rows := d.Back.Height - 1
	d.Cursor.Visible = d.Cursor.Visible && d.Cursor.Y >= rows
	if rows < 1 {
		return
	}
	d.frontMu.Lock()
	defer d.frontMu.Unlock()
	// Changes to covered cells need not be sent.
	d.syncFrontLinks()
	copy(d.Front.Cells, d.Back.Cells[:rows*d.Back.Width])
	top := &Framebuffer{Width: frame.Width, Height: frame.Height / d.Back.Height * rows, Pix: frame.Pix}
	clear(d.Back.images)
	d.Back.images = append(d.Back.images[:0], placement{
		id:       1,
		rect:     Rect{W: d.Back.Width, H: rows},
		protocol: GraphicsSixel,
		pixels:   top,
		hash:     top.ContentHash(),
		opaque:   true,
	})
	d.Back.imgIdx.n = -1
}

// pixelCompositor rasterizes an entire Matrix scene (OKLCH analytic SDF cards,
// Gaussian drop shadows, frosted glass blur, native vector controls, 3D scenes,
// charts, and anti-aliased OpenType typography) into a unified RGBA [Framebuffer].
type pixelCompositor struct {
	atlas  *fontAtlas
	fb     *Framebuffer
	cellW  int
	cellH  int
	workBG *Buffer
}

func newPixelCompositor(cellW, cellH int) *pixelCompositor {
	if cellW <= 0 {
		cellW = defaultCellW
	}
	if cellH <= 0 {
		cellH = defaultCellH
	}
	return &pixelCompositor{
		atlas: getSharedFontAtlas(),
		cellW: cellW,
		cellH: cellH,
	}
}

func (pc *pixelCompositor) SetCellSize(cellW, cellH int) {
	if cellW > 0 {
		pc.cellW = cellW
	}
	if cellH > 0 {
		pc.cellH = cellH
	}
}

// CompositeBuffer renders an already-painted [Buffer] (containing cells and
// pixel image placements) into a unified RGBA [Framebuffer].
func (pc *pixelCompositor) CompositeBuffer(buf *Buffer, baseBG, baseFG Color, cursor cursorState) *Framebuffer {
	if buf == nil || buf.Width <= 0 || buf.Height <= 0 {
		return nil
	}
	cw, ch := pc.cellW, pc.cellH
	pw, ph := buf.Width*cw, buf.Height*ch
	if pc.fb == nil {
		pc.fb = NewFramebuffer(pw, ph)
	} else if pc.fb.Width != pw || pc.fb.Height != ph {
		pc.fb.Resize(pw, ph)
	}
	fb := pc.fb

	defBG := concreteRGB(baseBG, buf.Caps.defaultBackdrop())
	defFG := concreteRGB(baseFG, buf.Caps.defaultForeground())

	// 1. Paint solid cell backgrounds.
	fb.Clear(defBG)
	for y := range buf.Height {
		for x := range buf.Width {
			if _, bg := cellRGB(&buf.Cells[y*buf.Width+x], defFG, defBG); bg != defBG {
				fb.FillRect(x*cw, y*ch, cw, ch, bg)
			}
		}
	}

	// 1.5. Underlay image placements (z < 0: above cell backgrounds, beneath glyphs).
	var ordered []placement
	overlayStart := 0
	if len(buf.images) > 0 {
		ordered = slices.Clone(buf.images)
		slices.SortStableFunc(ordered, func(a, b placement) int {
			return cmp.Compare(a.zIndex, b.zIndex)
		})
		for overlayStart < len(ordered) && ordered[overlayStart].zIndex < 0 {
			im := &ordered[overlayStart]
			overlayStart++
			if !im.pixels.valid() {
				continue
			}
			blitFramebufferAlpha(fb, im.pixels, im.rect.X*cw, im.rect.Y*ch, im.rect.W*cw, im.rect.H*ch, im.src)
		}
	}

	// 2. Anti-aliased OpenType glyphs + crisp geometric vector lines/blocks/braille.
	for y := range buf.Height {
		for x := range buf.Width {
			c := &buf.Cells[y*buf.Width+x]
			if c.Width == 0 {
				continue
			}
			r := c.Rune
			if (r == 0 || r == ' ') && c.Grapheme != "" {
				r, _ = utf8.DecodeRuneInString(c.Grapheme)
			}
			fg, _ := cellRGB(c, defFG, defBG)
			px, py, w := x*cw, y*ch, cw*int(c.Width)
			if r != 0 && r != ' ' && !drawVectorGlyph(fb, px, py, w, ch, r, fg) {
				pc.drawGlyph(fb, px, py, w, ch, r, c.Attrs, fg)
			}
			if c.Attrs&underlineAttrs != 0 {
				drawUnderline(fb, px, py, w, cw, ch, c.Attrs, concreteRGB(c.UnderlineColor, fg))
			}
			if c.Attrs.Has(AttrStrikethrough) {
				fb.FillRect(px, py+ch/2, w, max(1, ch/14), fg.Alpha(ruleAlpha))
			}
		}
	}

	// 3. Overlay image placements (z >= 0) sorted by z-index.
	for i := overlayStart; i < len(ordered); i++ {
		im := &ordered[i]
		if !im.pixels.valid() {
			continue
		}
		blitFramebufferAlpha(fb, im.pixels, im.rect.X*cw, im.rect.Y*ch, im.rect.W*cw, im.rect.H*ch, im.src)
	}

	// 4. Crisp cursor indicator for active text inputs/editors.
	if cursor.Visible && cursor.X >= 0 && cursor.X < buf.Width && cursor.Y >= 0 && cursor.Y < buf.Height {
		c := concreteRGB(cursor.Color, defFG)
		cx, cy := cursor.X*cw, cursor.Y*ch
		switch cursor.Shape {
		case CursorBar:
			fb.FillRect(cx, cy+ch/10, max(2, cw/5), ch-ch/5, RGBA(c.R, c.G, c.B, 235))
		case CursorUnderline:
			barH := max(2, ch/10)
			fb.FillRect(cx, cy+ch-barH, cw, barH, RGBA(c.R, c.G, c.B, 235))
		default:
			fb.FillRect(cx, cy+ch/12, cw, ch-ch/6, RGBA(c.R, c.G, c.B, 140))
		}
	}

	return fb
}

// CompositeTree paints a Matrix host tree with unified pixel capabilities enabled
// and composites the complete scene into a single RGBA [Framebuffer]. Cells that set no color get the
// default ones of the terminal that host describes.
func (pc *pixelCompositor) CompositeTree(root *HostNode, portals []*HostNode, cols, rows int, baseBG, baseFG Color, host Capabilities) *Framebuffer {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	if pc.workBG == nil {
		pc.workBG = newBuffer(cols, rows)
	} else if pc.workBG.Width != cols || pc.workBG.Height != rows {
		pc.workBG.resize(cols, rows)
	}
	pc.workBG.Caps = Capabilities{
		ColorProfile:  ProfileTrueColor,
		SyncOutput:    true,
		KittyGraphics: true,
		RoundedCaps:   true,
		MouseSGR:      true,
		CellWidthPx:   pc.cellW,
		CellHeightPx:  pc.cellH,
	}
	pc.workBG.Caps.setDefaultColors(host)
	pc.workBG.externalDirty = true
	res := paintTree(root, portals, pc.workBG, baseBG, baseFG)
	return pc.CompositeBuffer(pc.workBG, baseBG, baseFG, res.Cursor)
}

func (pc *pixelCompositor) drawGlyph(fb *Framebuffer, px0, py0, cellW, cellH int, r rune, attrs TextAttr, c Color) {
	if pc.atlas == nil {
		return
	}
	cg := pc.atlas.glyph(r, attrs.Has(AttrBold), cellW, cellH)
	if !cg.ok || cg.w <= 0 || cg.h <= 0 {
		return
	}
	// Symmetrical vertical centering using font ascent/descent metrics.
	fm := cg.fm
	baselineY := py0 + (cellH+fm.ascent-fm.descent)/2
	dstX0 := px0 + cg.ox
	dstY0 := baselineY + cg.oy

	pix := fb.Pix
	fw, fh := fb.Width, fb.Height
	stride := fw * 4
	alpha := cg.alpha

	for sy := range cg.h {
		dy := dstY0 + sy
		if dy < 0 || dy >= fh {
			continue
		}
		row := alpha[sy*cg.w : (sy+1)*cg.w]
		x0, frac := dstX0, 0
		if attrs.Has(AttrItalic) {
			// Slant the upright glyph by a fifth around half its cap height, in 1/256 pixels.
			shift := (2*(baselineY-dy) - fm.ascent*2/3) * 256 / 10
			x0, frac = x0+shift>>8, shift&0xFF
		}
		prev := 0
		for sx := range cg.w + 1 {
			cur := 0
			if sx < cg.w {
				cur = int(row[sx])
			}
			a := uint8((cur*(256-frac) + prev*frac) >> 8)
			prev = cur
			if dx := x0 + sx; dx >= 0 && dx < fw {
				blendOverOpaque(pix, dy*stride+dx*4, c.R, c.G, c.B, a)
			}
		}
	}
}

// concreteRGB is c as opaque RGB, or fallback if c leaves the color to the terminal.
func concreteRGB(c, fallback Color) Color {
	if !c.IsSet() || c.IsDefault() {
		c = fallback
	}
	return RGB(c.R, c.G, c.B)
}

// cellRGB returns the colors c is drawn in, with reverse video and dimming applied.
func cellRGB(c *Cell, defFG, defBG Color) (fg, bg Color) {
	fg, bg = concreteRGB(c.FG, defFG), concreteRGB(c.BG, defBG)
	if c.Attrs.Has(AttrReverse) {
		fg, bg = bg, fg
	}
	if c.Attrs.Has(AttrDim) {
		dim := func(f, b uint8) uint8 { return uint8((int(f)*6 + int(b)*4) / 10) }
		fg = RGB(dim(fg.R, bg.R), dim(fg.G, bg.G), dim(fg.B, bg.B))
	}
	return fg, bg
}

// ruleAlpha is the opacity of the lines under and through text.
const ruleAlpha = 0.86

// drawUnderline draws the underline of a cell that is w pixels wide. Its pattern follows the position in
// fb and not in the cell, so it runs on from one cell to the next.
func drawUnderline(fb *Framebuffer, x, y, w, cw, ch int, attrs TextAttr, c Color) {
	thick := max(1, ch/14)
	period, on := 1, 1
	switch {
	case attrs.Has(AttrCurlyUnderline):
		amp, half := max(1, float64(ch)/16), max(1, float64(ch)/14)/2
		mid := float64(y+ch) - amp - half
		h := int(math.Ceil(2 * (amp + half)))
		fillShape(fb, x, y+ch-h, w, h, c, func(px, py float64) float64 {
			return math.Abs(py-mid-amp*math.Sin(2*math.Pi*px/float64(cw))) - half
		})
		return
	case attrs.Has(AttrDottedUnderline):
		period, on = 2*thick, thick
	case attrs.Has(AttrDashedUnderline):
		period, on = cw, max(1, cw*3/5)
	}
	for px := x; px < x+w; px++ {
		if px%period < on {
			fb.FillRect(px, y+ch-max(1, ch/10), 1, thick, c.Alpha(ruleAlpha))
		}
	}
}

// fillShape fills with c what a shape covers of a pixel rectangle, with smooth edges. dist gives the
// distance of a point from the edge of the shape, negative inside it.
func fillShape(fb *Framebuffer, x, y, w, h int, c Color, dist func(px, py float64) float64) {
	for py := max(0, y); py < min(fb.Height, y+h); py++ {
		for px := max(0, x); px < min(fb.Width, x+w); px++ {
			if cov := clamp01(0.5 - dist(float64(px)+0.5, float64(py)+0.5)); cov > 0 {
				blendStraightOver(fb.Pix, (py*fb.Width+px)*4, c.R, c.G, c.B, clampByte(cov*float64(c.A)))
			}
		}
	}
}

func blitFramebufferAlpha(dst, src *Framebuffer, dstX, dstY, dstW, dstH int, srcClip pixelRect) {
	if dstW <= 0 || dstH <= 0 || !src.valid() {
		return
	}
	sx0, sy0, sw, sh := 0, 0, src.Width, src.Height
	if !srcClip.empty() {
		sx0 = clamp(srcClip.X, 0, src.Width)
		sy0 = clamp(srcClip.Y, 0, src.Height)
		sw = clamp(srcClip.W, 0, src.Width-sx0)
		sh = clamp(srcClip.H, 0, src.Height-sy0)
	}
	if sw <= 0 || sh <= 0 {
		return
	}

	xStart := max(0, dstX)
	yStart := max(0, dstY)
	xEnd := min(dst.Width, dstX+dstW)
	yEnd := min(dst.Height, dstY+dstH)
	if xStart >= xEnd || yStart >= yEnd {
		return
	}

	win := pixelRect{X: xStart - dstX, Y: yStart - dstY, W: xEnd - xStart, H: yEnd - yStart}
	if sw == dstW && sh == dstH {
		sx0, sy0 = sx0+win.X, sy0+win.Y
	} else {
		s := scalers.Get().(*scaler)
		defer scalers.Put(s)
		s.scale(&s.out, src, pixelRect{X: sx0, Y: sy0, W: sw, H: sh}, dstW, dstH, win)
		src, sx0, sy0 = &s.out, 0, 0
	}
	for y := range win.H {
		sOff := ((sy0+y)*src.Width + sx0) * 4
		dOff := ((yStart+y)*dst.Width + xStart) * 4
		for range win.W {
			blendOverOpaque(dst.Pix, dOff, src.Pix[sOff], src.Pix[sOff+1], src.Pix[sOff+2], src.Pix[sOff+3])
			sOff += 4
			dOff += 4
		}
	}
}

func drawVectorGlyph(fb *Framebuffer, px, py, cw, ch int, r rune, solid Color) bool {
	switch r {
	case '─':
		lw := max(1, ch/14)
		fb.FillRect(px, py+(ch-lw)/2, cw, lw, solid)
		return true
	case '━':
		lw := max(2, ch/8)
		fb.FillRect(px, py+(ch-lw)/2, cw, lw, solid)
		return true
	case '│':
		lw := max(1, cw/8)
		fb.FillRect(px+(cw-lw)/2, py, lw, ch, solid)
		return true
	case '┃':
		lw := max(2, cw/4)
		fb.FillRect(px+(cw-lw)/2, py, lw, ch, solid)
		return true
	case '▁', '▂', '▃', '▅', '▆', '▇':
		idx := int(r - '▁' + 1)
		bh := max(1, (ch*idx)/8)
		fb.FillRect(px, py+ch-bh, cw, bh, solid)
		return true
	case '▔':
		fb.FillRect(px, py, cw, max(1, ch/8), solid)
		return true
	case '▏', '▎', '▍', '▋', '▊', '▉':
		bw := max(1, (cw*int(0x2590-r))/8)
		fb.FillRect(px, py, bw, ch, solid)
		return true
	case '▕':
		bw := max(1, cw/8)
		fb.FillRect(px+cw-bw, py, bw, ch, solid)
		return true
	case '●':
		rad := max(2.0, float64(min(cw, ch))*0.30)
		fb.fillCircle(float64(px)+float64(cw)*0.5, float64(py)+float64(ch)*0.5, rad, solid)
		return true
	case '\uE0B6', '\uE0B4':
		rad := float64(ch) * 0.5
		cx := float64(px + cw)
		if r == '\uE0B4' {
			cx = float64(px)
		}
		cy := float64(py) + rad
		kx := rad / max(1.0, float64(cw))
		fillShape(fb, px, py, cw, ch, solid, func(x, y float64) float64 { return math.Hypot((x-cx)*kx, y-cy) - rad })
		return true
	}
	mask, rows := slices.Index(quadrantGlyphs[:], r), 2
	if r >= 0x1FB00 && r <= 0x1FB3B { // The inverse of sextantRune.
		mask, rows = int(r-0x1FB00)+1, 3
		if mask >= 0x15 {
			mask++
		}
		if mask >= 0x2A {
			mask++
		}
	}
	if mask > 0 {
		for i := range 2 * rows {
			if mask>>i&1 != 0 {
				x0, x1 := cw*(i%2)/2, cw*(i%2+1)/2
				y0, y1 := ch*(i/2)/rows, ch*(i/2+1)/rows
				fb.FillRect(px+x0, py+y0, x1-x0, y1-y0, solid)
			}
		}
		return true
	}
	if r >= 0x2800 && r <= 0x28FF {
		bits := int(r - 0x2800)
		if bits == 0 {
			return true
		}
		rad := max(1.2, float64(cw)*0.16)
		for sy := range 4 {
			for sx := range 2 {
				if bits&int(brailleBit[sy][sx]) != 0 {
					cx := float64(px) + (float64(sx)+0.5)*float64(cw)*0.5
					cy := float64(py) + (float64(sy)+0.5)*float64(ch)*0.25
					fb.fillCircle(cx, cy, rad, solid)
				}
			}
		}
		return true
	}
	return false
}
