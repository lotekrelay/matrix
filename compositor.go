package matrix

import (
	"cmp"
	"math"
	"slices"
)

// RenderFramebuffer composites the current mounted UI tree directly into a
// HiDPI RGBA [Framebuffer] using Matrix's unified pixel renderer, regardless
// of the host terminal's display capabilities.
func (e *Root) RenderFramebuffer(cellW, cellH int) *Framebuffer {
	if e == nil {
		return nil
	}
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
	fb := e.ensureCompositor(cellW, cellH).CompositeTree(e.host.Root, e.host.Portals, w, h, baseBG, baseFG)
	return fb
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

func mirrorBufferCells(dst, src *Buffer) {
	if dst == nil || src == nil || src.Width <= 0 || src.Height <= 0 {
		return
	}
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

	defBG := resolveDefaultRGB(baseBG, RGB(21, 24, 32))
	defFG := resolveDefaultRGB(baseFG, RGB(236, 239, 244))

	// 1. Paint solid cell backgrounds.
	pix := fb.Pix
	stride := pw * 4
	for y := range buf.Height {
		rowIdx := y * buf.Width
		py0 := y * ch
		for x := range buf.Width {
			c := buf.Cells[rowIdx+x]
			r, g, b := defBG[0], defBG[1], defBG[2]
			if c.BG.IsSet() && !c.BG.IsDefault() {
				r, g, b = c.BG.R, c.BG.G, c.BG.B
			}
			px0 := x * cw
			for dy := range ch {
				off := (py0+dy)*stride + px0*4
				for range cw {
					pix[off], pix[off+1], pix[off+2], pix[off+3] = r, g, b, 255
					off += 4
				}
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
		rowIdx := y * buf.Width
		py0 := y * ch
		for x := range buf.Width {
			c := buf.Cells[rowIdx+x]
			if c.Width == 0 {
				continue
			}
			r := c.Rune
			if r == 0 || r == ' ' {
				if c.Grapheme == "" {
					continue
				}
				for _, gr := range c.Grapheme {
					r = gr
					break
				}
			}
			fr, fg, fbCol := defFG[0], defFG[1], defFG[2]
			if c.FG.IsSet() && !c.FG.IsDefault() {
				fr, fg, fbCol = c.FG.R, c.FG.G, c.FG.B
			}
			if c.Attrs.Has(AttrDim) {
				br, bg, bb := defBG[0], defBG[1], defBG[2]
				if c.BG.IsSet() && !c.BG.IsDefault() {
					br, bg, bb = c.BG.R, c.BG.G, c.BG.B
				}
				fr = uint8((int(fr)*6 + int(br)*4) / 10)
				fg = uint8((int(fg)*6 + int(bg)*4) / 10)
				fbCol = uint8((int(fbCol)*6 + int(bb)*4) / 10)
			}
			px0 := x * cw
			cellSpanW := cw * max(1, int(c.Width))

			if drawVectorGlyph(fb, px0, py0, cellSpanW, ch, r, fr, fg, fbCol) {
				continue
			}
			pc.drawGlyph(fb, px0, py0, cellSpanW, ch, r, c.Attrs.Has(AttrBold), fr, fg, fbCol)

			if c.Attrs.Has(AttrUnderline) {
				ur, ug, ub := fr, fg, fbCol
				if c.UnderlineColor.IsSet() && !c.UnderlineColor.IsDefault() {
					ur, ug, ub = c.UnderlineColor.R, c.UnderlineColor.G, c.UnderlineColor.B
				}
				fb.FillRect(px0, py0+ch-max(1, ch/10), cellSpanW, max(1, ch/14), RGBA(ur, ug, ub, 220))
			}
			if c.Attrs.Has(AttrStrikethrough) {
				fb.FillRect(px0, py0+ch/2, cellSpanW, max(1, ch/14), RGBA(fr, fg, fbCol, 220))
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
		cr, cg, cb := defFG[0], defFG[1], defFG[2]
		if cursor.Color.IsSet() && !cursor.Color.IsDefault() {
			cr, cg, cb = cursor.Color.R, cursor.Color.G, cursor.Color.B
		}
		cx, cy := cursor.X*cw, cursor.Y*ch
		switch cursor.Shape {
		case CursorBar:
			fb.FillRect(cx, cy+ch/10, max(2, cw/5), ch-ch/5, RGBA(cr, cg, cb, 235))
		case CursorUnderline:
			barH := max(2, ch/10)
			fb.FillRect(cx, cy+ch-barH, cw, barH, RGBA(cr, cg, cb, 235))
		default:
			fb.FillRect(cx, cy+ch/12, cw, ch-ch/6, RGBA(cr, cg, cb, 140))
		}
	}

	return fb
}

// CompositeTree paints a Matrix host tree with unified pixel capabilities enabled
// and composites the complete scene into a single RGBA [Framebuffer].
func (pc *pixelCompositor) CompositeTree(root *HostNode, portals []*HostNode, cols, rows int, baseBG, baseFG Color) *Framebuffer {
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
	pc.workBG.externalDirty = true
	res := paintTree(root, portals, pc.workBG, baseBG, baseFG)
	return pc.CompositeBuffer(pc.workBG, baseBG, baseFG, res.Cursor)
}

func (pc *pixelCompositor) drawGlyph(fb *Framebuffer, px0, py0, cellW, cellH int, r rune, bold bool, fr, fg, fbCol uint8) {
	if pc.atlas == nil {
		return
	}
	cg, fm := pc.atlas.glyph(r, bold, cellW, cellH)
	if !cg.ok || cg.w <= 0 || cg.h <= 0 {
		return
	}
	// Symmetrical vertical centering using font ascent/descent metrics.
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
		srcRow := sy * cg.w
		dstRow := dy * stride
		for sx := range cg.w {
			a := alpha[srcRow+sx]
			if a == 0 {
				continue
			}
			dx := dstX0 + sx
			if dx < 0 || dx >= fw {
				continue
			}
			blendOverOpaque(pix, dstRow+dx*4, fr, fg, fbCol, a)
		}
	}
}

func resolveDefaultRGB(c, fallback Color) [3]uint8 {
	if c.IsSet() && !c.IsDefault() {
		return [3]uint8{c.R, c.G, c.B}
	}
	return [3]uint8{fallback.R, fallback.G, fallback.B}
}

func blitFramebufferAlpha(dst, src *Framebuffer, dstX, dstY, dstW, dstH int, srcClip pixelRect) {
	if dstW <= 0 || dstH <= 0 || !src.valid() {
		return
	}
	sx0, sy0, sw, sh := 0, 0, src.Width, src.Height
	if !srcClip.empty() {
		sx0 = clampInt(srcClip.X, 0, src.Width)
		sy0 = clampInt(srcClip.Y, 0, src.Height)
		sw = clampInt(srcClip.W, 0, src.Width-sx0)
		sh = clampInt(srcClip.H, 0, src.Height-sy0)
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

	dstPix := dst.Pix
	srcPix := src.Pix
	dstStride := dst.Width * 4
	srcStride := src.Width * 4

	// Fast 1:1 path (the common case for native HiDPI compositor frames).
	if sw == dstW && sh == dstH {
		for y := yStart; y < yEnd; y++ {
			sy := sy0 + (y - dstY)
			sOff := sy*srcStride + (sx0+(xStart-dstX))*4
			dOff := y*dstStride + xStart*4
			for x := xStart; x < xEnd; x++ {
				blendOverOpaque(dstPix, dOff, srcPix[sOff], srcPix[sOff+1], srcPix[sOff+2], srcPix[sOff+3])
				sOff += 4
				dOff += 4
			}
		}
		return
	}

	// Premultiplied area/bilinear scaling when physical image size differs from cell span.
	scaleX := float64(sw) / float64(dstW)
	scaleY := float64(sh) / float64(dstH)
	for y := yStart; y < yEnd; y++ {
		dy := y - dstY
		dOff := y*dstStride + xStart*4
		for x := xStart; x < xEnd; x++ {
			sr, sg, sb, sa := src.sampleRectAreaOrBilinear(sx0, sy0, sw, sh, x-dstX, dy, scaleX, scaleY)
			blendOverOpaque(dstPix, dOff, sr, sg, sb, sa)
			dOff += 4
		}
	}
}

func fillCircleAA(fb *Framebuffer, cx, cy, rad float64, r, g, b uint8) {
	x0 := max(0, int(math.Floor(cx-rad-1)))
	y0 := max(0, int(math.Floor(cy-rad-1)))
	x1 := min(fb.Width-1, int(math.Ceil(cx+rad+1)))
	y1 := min(fb.Height-1, int(math.Ceil(cy+rad+1)))
	pix := fb.Pix
	stride := fb.Width * 4
	for y := y0; y <= y1; y++ {
		dy := float64(y) + 0.5 - cy
		off := y*stride + x0*4
		for x := x0; x <= x1; x++ {
			dx := float64(x) + 0.5 - cx
			if cov := clamp01(0.5 - (math.Hypot(dx, dy) - rad)); cov > 0 {
				blendOverOpaque(pix, off, r, g, b, clampByte(cov*255))
			}
			off += 4
		}
	}
}

func drawVectorGlyph(fb *Framebuffer, px, py, cw, ch int, r rune, cr, cg, cb uint8) bool {
	solid := RGB(cr, cg, cb)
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
		fillCircleAA(fb, float64(px)+float64(cw)*0.5, float64(py)+float64(ch)*0.5, rad, cr, cg, cb)
		return true
	case '\uE0B6', '\uE0B4':
		rad := float64(ch) * 0.5
		cx := float64(px + cw)
		if r == '\uE0B4' {
			cx = float64(px)
		}
		cy := float64(py) + rad
		kx := rad / max(1.0, float64(cw))
		pix := fb.Pix
		stride := fb.Width * 4
		for dy := range ch {
			y := py + dy
			if y < 0 || y >= fb.Height {
				continue
			}
			fy := float64(y) + 0.5 - cy
			off := y*stride + px*4
			for dx := range cw {
				x := px + dx
				if x >= 0 && x < fb.Width {
					fx := (float64(x) + 0.5 - cx) * kx
					if cov := clamp01(0.5 - (math.Hypot(fx, fy) - rad)); cov > 0 {
						blendOverOpaque(pix, off, cr, cg, cb, clampByte(cov*255))
					}
				}
				off += 4
			}
		}
		return true
	}
	if idx := slices.Index(quadrantGlyphs[1:], r); idx >= 0 {
		mask := idx + 1
		hw, hh := cw/2, ch/2
		if mask&0x01 != 0 {
			fb.FillRect(px, py, hw, hh, solid)
		}
		if mask&0x02 != 0 {
			fb.FillRect(px+hw, py, cw-hw, hh, solid)
		}
		if mask&0x04 != 0 {
			fb.FillRect(px, py+hh, hw, ch-hh, solid)
		}
		if mask&0x08 != 0 {
			fb.FillRect(px+hw, py+hh, cw-hw, ch-hh, solid)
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
					fillCircleAA(fb, cx, cy, rad, cr, cg, cb)
				}
			}
		}
		return true
	}
	return false
}
