package matrix

import (
	"math"
	"slices"
)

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

// newPixelCompositor creates a unified RGBA compositor using the given cell
// dimensions in physical pixels (defaulting to 10x20 when <= 0).
func newPixelCompositor(cellW, cellH int) *pixelCompositor {
	if cellW <= 0 {
		cellW = 10
	}
	if cellH <= 0 {
		cellH = 20
	}
	return &pixelCompositor{
		atlas: getSharedFontAtlas(),
		cellW: cellW,
		cellH: cellH,
	}
}

// CellSize returns the physical pixel dimensions of one logical layout cell.
func (pc *pixelCompositor) CellSize() (int, int) {
	return pc.cellW, pc.cellH
}

// SetCellSize updates the physical pixel dimensions per logical layout cell.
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
					pix[off] = r
					pix[off+1] = g
					pix[off+2] = b
					pix[off+3] = 255
					off += 4
				}
			}
		}
	}

	// 2. Sort native image placements by z-index.
	imgs := buf.images
	var ordered []placement
	if len(imgs) > 0 {
		ordered = append(ordered[:0], imgs...)
		slices.SortStableFunc(ordered, func(a, b placement) int {
			if a.zIndex != b.zIndex {
				if a.zIndex < b.zIndex {
					return -1
				}
				return 1
			}
			return 0
		})
	}

	compositeImages := func(pred func(z int32) bool) {
		for i := range ordered {
			im := &ordered[i]
			if !pred(im.zIndex) || im.pixels == nil || im.pixels.Width <= 0 || im.pixels.Height <= 0 {
				continue
			}
			dstX, dstY := im.rect.X*cw, im.rect.Y*ch
			dstW, dstH := im.rect.W*cw, im.rect.H*ch
			blitFramebufferAlpha(fb, im.pixels, dstX, dstY, dstW, dstH, im.src, im.rect)
		}
	}

	// Under-text SDF borders, shadows, rounded pill caps, 3D scenes, plots, and controls.
	compositeImages(func(z int32) bool { return z < 0 })

	// 3. Anti-aliased OpenType glyphs + crisp geometric vector lines/blocks/braille.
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
				fillRectRGBA(fb, px0, py0+ch-max(1, ch/10), cellSpanW, max(1, ch/14), ur, ug, ub, 220)
			}
			if c.Attrs.Has(AttrStrikethrough) {
				fillRectRGBA(fb, px0, py0+ch/2, cellSpanW, max(1, ch/14), fr, fg, fbCol, 220)
			}
		}
	}

	// 4. Over-text native images (z >= 0).
	compositeImages(func(z int32) bool { return z >= 0 })

	// 5. Crisp cursor indicator for active text inputs/editors.
	if cursor.Visible && cursor.X >= 0 && cursor.X < buf.Width && cursor.Y >= 0 && cursor.Y < buf.Height {
		cr, cg, cb := defFG[0], defFG[1], defFG[2]
		if cursor.Color.IsSet() && !cursor.Color.IsDefault() {
			cr, cg, cb = cursor.Color.R, cursor.Color.G, cursor.Color.B
		}
		cx, cy := cursor.X*cw, cursor.Y*ch
		switch cursor.Shape {
		case CursorBar:
			barW := max(2, cw/5)
			fillRectRGBA(fb, cx, cy+ch/10, barW, ch-ch/5, cr, cg, cb, 235)
		case CursorUnderline:
			barH := max(2, ch/10)
			fillRectRGBA(fb, cx, cy+ch-barH, cw, barH, cr, cg, cb, 235)
		default:
			fillRectRGBA(fb, cx, cy+ch/12, cw, ch-ch/6, cr, cg, cb, 140)
		}
	}

	return fb
}

// CompositeTree paints a Matrix host tree with unified pixel capabilities enabled
// and composites the complete scene into a single RGBA [Framebuffer].
func (pc *pixelCompositor) CompositeTree(root *HostNode, portals []*HostNode, cols, rows int, baseBG, baseFG Color, highlight *Rect) (*Framebuffer, paintResult) {
	if cols <= 0 || rows <= 0 {
		return nil, paintResult{}
	}
	if pc.workBG == nil {
		pc.workBG = NewBuffer(cols, rows)
	} else if pc.workBG.Width != cols || pc.workBG.Height != rows {
		pc.workBG.Resize(cols, rows)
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
	res := paintTree(root, portals, pc.workBG, baseBG, baseFG, highlight)
	fb := pc.CompositeBuffer(pc.workBG, baseBG, baseFG, res.Cursor)
	return fb, res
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
			off := dstRow + dx*4
			if a == 255 {
				pix[off] = fr
				pix[off+1] = fg
				pix[off+2] = fbCol
				pix[off+3] = 255
				continue
			}
			ia := uint32(255 - a)
			au := uint32(a)
			pix[off] = uint8((uint32(fr)*au + uint32(pix[off])*ia + 127) / 255)
			pix[off+1] = uint8((uint32(fg)*au + uint32(pix[off+1])*ia + 127) / 255)
			pix[off+2] = uint8((uint32(fbCol)*au + uint32(pix[off+2])*ia + 127) / 255)
			pix[off+3] = 255
		}
	}
}

func resolveDefaultRGB(c, fallback Color) [3]uint8 {
	if c.IsSet() && !c.IsDefault() {
		return [3]uint8{c.R, c.G, c.B}
	}
	return [3]uint8{fallback.R, fallback.G, fallback.B}
}

func blitFramebufferAlpha(dst, src *Framebuffer, dstX, dstY, dstW, dstH int, srcClip pixelRect, cellRect Rect) {
	if dstW <= 0 || dstH <= 0 || src.Width <= 0 || src.Height <= 0 {
		return
	}
	sx0, sy0, sw, sh := 0, 0, src.Width, src.Height
	if !srcClip.empty() {
		sx0 = max(0, min(src.Width, srcClip.X))
		sy0 = max(0, min(src.Height, srcClip.Y))
		sw = max(0, min(src.Width-sx0, srcClip.W))
		sh = max(0, min(src.Height-sy0, srcClip.H))
	}
	_ = cellRect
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
				a := srcPix[sOff+3]
				if a == 255 {
					dstPix[dOff] = srcPix[sOff]
					dstPix[dOff+1] = srcPix[sOff+1]
					dstPix[dOff+2] = srcPix[sOff+2]
					dstPix[dOff+3] = 255
				} else if a > 0 {
					au := uint32(a)
					ia := uint32(255 - a)
					dstPix[dOff] = uint8((uint32(srcPix[sOff])*au + uint32(dstPix[dOff])*ia + 127) / 255)
					dstPix[dOff+1] = uint8((uint32(srcPix[sOff+1])*au + uint32(dstPix[dOff+1])*ia + 127) / 255)
					dstPix[dOff+2] = uint8((uint32(srcPix[sOff+2])*au + uint32(dstPix[dOff+2])*ia + 127) / 255)
					dstPix[dOff+3] = 255
				}
				sOff += 4
				dOff += 4
			}
		}
		return
	}

	// Bilinear-sampled scaling path when physical image size differs from cell span.
	scaleX := float64(sw) / float64(dstW)
	scaleY := float64(sh) / float64(dstH)
	for y := yStart; y < yEnd; y++ {
		fy := float64(sy0) + (float64(y-dstY)+0.5)*scaleY - 0.5
		iy := max(sy0, min(sy0+sh-1, int(math.Floor(fy))))
		iy2 := min(sy0+sh-1, iy+1)
		wy := clamp01(fy - float64(iy))
		dOff := y*dstStride + xStart*4
		for x := xStart; x < xEnd; x++ {
			fx := float64(sx0) + (float64(x-dstX)+0.5)*scaleX - 0.5
			ix := max(sx0, min(sx0+sw-1, int(math.Floor(fx))))
			ix2 := min(sx0+sw-1, ix+1)
			wx := clamp01(fx - float64(ix))

			o00 := iy*srcStride + ix*4
			o10 := iy*srcStride + ix2*4
			o01 := iy2*srcStride + ix*4
			o11 := iy2*srcStride + ix2*4

			w00 := (1 - wx) * (1 - wy)
			w10 := wx * (1 - wy)
			w01 := (1 - wx) * wy
			w11 := wx * wy

			a := uint8(math.Round(float64(srcPix[o00+3])*w00 + float64(srcPix[o10+3])*w10 + float64(srcPix[o01+3])*w01 + float64(srcPix[o11+3])*w11))
			if a > 0 {
				sr := uint8(math.Round(float64(srcPix[o00])*w00 + float64(srcPix[o10])*w10 + float64(srcPix[o01])*w01 + float64(srcPix[o11])*w11))
				sg := uint8(math.Round(float64(srcPix[o00+1])*w00 + float64(srcPix[o10+1])*w10 + float64(srcPix[o01+1])*w01 + float64(srcPix[o11+1])*w11))
				sb := uint8(math.Round(float64(srcPix[o00+2])*w00 + float64(srcPix[o10+2])*w10 + float64(srcPix[o01+2])*w01 + float64(srcPix[o11+2])*w11))
				if a == 255 {
					dstPix[dOff], dstPix[dOff+1], dstPix[dOff+2], dstPix[dOff+3] = sr, sg, sb, 255
				} else {
					au, ia := uint32(a), uint32(255-a)
					dstPix[dOff] = uint8((uint32(sr)*au + uint32(dstPix[dOff])*ia + 127) / 255)
					dstPix[dOff+1] = uint8((uint32(sg)*au + uint32(dstPix[dOff+1])*ia + 127) / 255)
					dstPix[dOff+2] = uint8((uint32(sb)*au + uint32(dstPix[dOff+2])*ia + 127) / 255)
					dstPix[dOff+3] = 255
				}
			}
			dOff += 4
		}
	}
}

func fillRectRGBA(fb *Framebuffer, x0, y0, w, h int, r, g, b, a uint8) {
	if w <= 0 || h <= 0 || a == 0 {
		return
	}
	xs := max(0, x0)
	ys := max(0, y0)
	xe := min(fb.Width, x0+w)
	ye := min(fb.Height, y0+h)
	if xs >= xe || ys >= ye {
		return
	}
	pix := fb.Pix
	stride := fb.Width * 4
	if a == 255 {
		for y := ys; y < ye; y++ {
			off := y*stride + xs*4
			for x := xs; x < xe; x++ {
				pix[off], pix[off+1], pix[off+2], pix[off+3] = r, g, b, 255
				off += 4
			}
		}
		return
	}
	au, ia := uint32(a), uint32(255-a)
	for y := ys; y < ye; y++ {
		off := y*stride + xs*4
		for x := xs; x < xe; x++ {
			pix[off] = uint8((uint32(r)*au + uint32(pix[off])*ia + 127) / 255)
			pix[off+1] = uint8((uint32(g)*au + uint32(pix[off+1])*ia + 127) / 255)
			pix[off+2] = uint8((uint32(b)*au + uint32(pix[off+2])*ia + 127) / 255)
			pix[off+3] = 255
			off += 4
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
			cov := clamp01(0.5 - (math.Hypot(dx, dy) - rad))
			if cov > 0 {
				a := uint32(math.Round(cov * 255))
				ia := 255 - a
				pix[off] = uint8((uint32(r)*a + uint32(pix[off])*ia + 127) / 255)
				pix[off+1] = uint8((uint32(g)*a + uint32(pix[off+1])*ia + 127) / 255)
				pix[off+2] = uint8((uint32(b)*a + uint32(pix[off+2])*ia + 127) / 255)
				pix[off+3] = 255
			}
			off += 4
		}
	}
}

func drawVectorGlyph(fb *Framebuffer, px, py, cw, ch int, r rune, cr, cg, cb uint8) bool {
	switch r {
	case '─':
		lw := max(1, ch/14)
		fillRectRGBA(fb, px, py+(ch-lw)/2, cw, lw, cr, cg, cb, 255)
		return true
	case '━':
		lw := max(2, ch/8)
		fillRectRGBA(fb, px, py+(ch-lw)/2, cw, lw, cr, cg, cb, 255)
		return true
	case '│':
		lw := max(1, cw/8)
		fillRectRGBA(fb, px+(cw-lw)/2, py, lw, ch, cr, cg, cb, 255)
		return true
	case '┃':
		lw := max(2, cw/4)
		fillRectRGBA(fb, px+(cw-lw)/2, py, lw, ch, cr, cg, cb, 255)
		return true
	case '█':
		fillRectRGBA(fb, px, py, cw, ch, cr, cg, cb, 255)
		return true
	case '▀':
		fillRectRGBA(fb, px, py, cw, ch/2, cr, cg, cb, 255)
		return true
	case '▄':
		fillRectRGBA(fb, px, py+ch/2, cw, ch-ch/2, cr, cg, cb, 255)
		return true
	case '▌':
		fillRectRGBA(fb, px, py, cw/2, ch, cr, cg, cb, 255)
		return true
	case '▐':
		fillRectRGBA(fb, px+cw/2, py, cw-cw/2, ch, cr, cg, cb, 255)
		return true
	case '▁', '▂', '▃', '▅', '▆', '▇':
		idx := int(r - '▁' + 1)
		bh := max(1, (ch*idx)/8)
		fillRectRGBA(fb, px, py+ch-bh, cw, bh, cr, cg, cb, 255)
		return true
	case '▔':
		bh := max(1, ch/8)
		fillRectRGBA(fb, px, py, cw, bh, cr, cg, cb, 255)
		return true
	case '▏', '▎', '▍', '▋', '▊', '▉':
		var num int
		switch r {
		case '▏':
			num = 1
		case '▎':
			num = 2
		case '▍':
			num = 3
		case '▋':
			num = 5
		case '▊':
			num = 6
		case '▉':
			num = 7
		}
		bw := max(1, (cw*num)/8)
		fillRectRGBA(fb, px, py, bw, ch, cr, cg, cb, 255)
		return true
	case '▕':
		bw := max(1, cw/8)
		fillRectRGBA(fb, px+cw-bw, py, bw, ch, cr, cg, cb, 255)
		return true
	case '▖':
		fillRectRGBA(fb, px, py+ch/2, cw/2, ch-ch/2, cr, cg, cb, 255)
		return true
	case '▗':
		fillRectRGBA(fb, px+cw/2, py+ch/2, cw-cw/2, ch-ch/2, cr, cg, cb, 255)
		return true
	case '▘':
		fillRectRGBA(fb, px, py, cw/2, ch/2, cr, cg, cb, 255)
		return true
	case '▝':
		fillRectRGBA(fb, px+cw/2, py, cw-cw/2, ch/2, cr, cg, cb, 255)
		return true
	case '●':
		rad := max(2.0, float64(min(cw, ch))*0.30)
		fillCircleAA(fb, float64(px)+float64(cw)*0.5, float64(py)+float64(ch)*0.5, rad, cr, cg, cb)
		return true
	case '\uE0B6', '\uE0B4':
		isRight := r == '\uE0B4'
		rad := float64(ch) * 0.5
		cx := float64(px + cw)
		if isRight {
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
				if x < 0 || x >= fb.Width {
					off += 4
					continue
				}
				fx := (float64(x) + 0.5 - cx) * kx
				cov := clamp01(0.5 - (math.Hypot(fx, fy) - rad))
				if cov > 0 {
					a := uint32(math.Round(cov * 255))
					ia := 255 - a
					pix[off] = uint8((uint32(cr)*a + uint32(pix[off])*ia + 127) / 255)
					pix[off+1] = uint8((uint32(cg)*a + uint32(pix[off+1])*ia + 127) / 255)
					pix[off+2] = uint8((uint32(cb)*a + uint32(pix[off+2])*ia + 127) / 255)
					pix[off+3] = 255
				}
				off += 4
			}
		}
		return true
	}
	if r >= 0x2800 && r <= 0x28FF {
		bits := int(r - 0x2800)
		if bits == 0 {
			return true
		}
		dots := [8][3]int{{0, 0, 0}, {0, 1, 1}, {0, 2, 2}, {1, 0, 3}, {1, 1, 4}, {1, 2, 5}, {0, 3, 6}, {1, 3, 7}}
		rad := max(1.2, float64(cw)*0.16)
		for _, d := range dots {
			if bits&(1<<d[2]) != 0 {
				cx := float64(px) + (float64(d[0])+0.5)*float64(cw)*0.5
				cy := float64(py) + (float64(d[1])+0.5)*float64(ch)*0.25
				fillCircleAA(fb, cx, cy, rad, cr, cg, cb)
			}
		}
		return true
	}
	return false
}
