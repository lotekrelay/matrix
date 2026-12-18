package matrix

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"math/bits"
	"slices"
)

// GraphicsMode selects how a declarative [Pixels] or [Framebuffer] element is rasterized to the terminal.
type GraphicsMode uint8

// GraphicsMode constants choose native pixel protocols or Unicode subcell blitters.
const (
	// GraphicsAuto negotiates the highest-fidelity protocol supported by the terminal:
	// Kitty Graphics -> DEC Sixel -> HalfBlock 1x2.
	GraphicsAuto GraphicsMode = iota
	// GraphicsHalfBlock renders 1x2 24-bit RGBA subpixels per cell using U+2580 / U+2584 (universal).
	GraphicsHalfBlock
	// GraphicsQuadrant renders 2x2 subpixels per cell using Unicode block quadrants with 2-color clustering.
	GraphicsQuadrant
	// GraphicsSextant renders 2x3 subpixels per cell using Unicode 13.0 legacy computing sextants.
	GraphicsSextant
	// GraphicsBraille renders 2x4 subpixels per cell using Unicode Braille patterns (U+2800..U+28FF).
	GraphicsBraille
	// GraphicsASCII renders 1x1 cell luminance glyphs for plain ASCII fallbacks.
	GraphicsASCII
	// GraphicsSixel renders native DEC Sixel graphics (falling back to HalfBlock if unsupported).
	GraphicsSixel
	// GraphicsKitty renders native Kitty Graphics Protocol RGBA images (falling back to Sixel -> HalfBlock).
	GraphicsKitty
)

// String returns the lowercase name of the graphics mode.
func (m GraphicsMode) String() string {
	switch m {
	case GraphicsAuto:
		return "auto"
	case GraphicsHalfBlock:
		return "halfblock"
	case GraphicsQuadrant:
		return "quadrant"
	case GraphicsSextant:
		return "sextant"
	case GraphicsBraille:
		return "braille"
	case GraphicsASCII:
		return "ascii"
	case GraphicsSixel:
		return "sixel"
	case GraphicsKitty:
		return "kitty"
	default:
		return "unknown"
	}
}

// Framebuffer is a straight-RGBA software pixel buffer passed to declarative [Pixels] elements,
// supporting 2D raster primitives, Porter-Duff alpha compositing, box/bilinear scaling, and
// stdlib [image.Image] interoperability.
type Framebuffer struct {
	Width  int    // Width in pixels.
	Height int    // Height in pixels.
	Pix    []byte // Straight-alpha RGBA bytes of length Width * Height * 4.
}

// NewFramebuffer allocates a transparent Width x Height RGBA [Framebuffer].
func NewFramebuffer(w, h int) *Framebuffer {
	need, ok := framebufferBytes(w, h)
	if !ok {
		return &Framebuffer{}
	}
	return &Framebuffer{
		Width:  w,
		Height: h,
		Pix:    make([]byte, need),
	}
}

// FramebufferFromImage converts any Go [image.Image] into a straight-RGBA [*Framebuffer].
func FramebufferFromImage(img image.Image) *Framebuffer {
	if img == nil {
		return NewFramebuffer(0, 0)
	}
	if pb, ok := img.(*Framebuffer); ok {
		if !pb.valid() {
			return NewFramebuffer(0, 0)
		}
		cp := NewFramebuffer(pb.Width, pb.Height)
		copy(cp.Pix, pb.Pix)
		return cp
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if b.Empty() || w <= 0 || h <= 0 {
		return NewFramebuffer(0, 0)
	}
	pb := NewFramebuffer(w, h)
	if !pb.valid() {
		return pb
	}

	switch src := img.(type) {
	case *image.NRGBA:
		for y := range h {
			sOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dOff := y * w * 4
			copy(pb.Pix[dOff:dOff+w*4], src.Pix[sOff:sOff+w*4])
		}
		return pb
	case *image.RGBA:
		for y := range h {
			sOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dOff := y * w * 4
			for x := range w {
				si := sOff + x*4
				di := dOff + x*4
				a := src.Pix[si+3]
				if a == 255 || a == 0 {
					pb.Pix[di+0] = src.Pix[si+0]
					pb.Pix[di+1] = src.Pix[si+1]
					pb.Pix[di+2] = src.Pix[si+2]
					pb.Pix[di+3] = a
				} else {
					r := (uint32(src.Pix[si+0]) * 255) / uint32(a)
					g := (uint32(src.Pix[si+1]) * 255) / uint32(a)
					bl := (uint32(src.Pix[si+2]) * 255) / uint32(a)
					pb.Pix[di+0] = uint8(min(r, 255))
					pb.Pix[di+1] = uint8(min(g, 255))
					pb.Pix[di+2] = uint8(min(bl, 255))
					pb.Pix[di+3] = a
				}
			}
		}
		return pb
	case *image.YCbCr:
		for y := range h {
			sy := b.Min.Y + y
			dOff := y * w * 4
			for x := range w {
				sx := b.Min.X + x
				yi := src.YOffset(sx, sy)
				ci := src.COffset(sx, sy)
				r, g, bl := color.YCbCrToRGB(src.Y[yi], src.Cb[ci], src.Cr[ci])
				di := dOff + x*4
				pb.Pix[di+0] = r
				pb.Pix[di+1] = g
				pb.Pix[di+2] = bl
				pb.Pix[di+3] = 255
			}
		}
		return pb
	}

	for y := range h {
		dOff := y * w * 4
		for x := range w {
			nc := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			di := dOff + x*4
			pb.Pix[di+0] = nc.R
			pb.Pix[di+1] = nc.G
			pb.Pix[di+2] = nc.B
			pb.Pix[di+3] = nc.A
		}
	}
	return pb
}

// ColorModel implements [image.Image], returning [color.NRGBAModel].
func (fb *Framebuffer) ColorModel() color.Model { return color.NRGBAModel }

// Bounds implements [image.Image].
func (fb *Framebuffer) Bounds() image.Rectangle { return image.Rect(0, 0, fb.Width, fb.Height) }

// At implements [image.Image].
func (fb *Framebuffer) At(x, y int) color.Color {
	if x < 0 || y < 0 || x >= fb.Width || y >= fb.Height {
		return color.NRGBA{}
	}
	off := (y*fb.Width + x) * 4
	return color.NRGBA{
		R: fb.Pix[off+0],
		G: fb.Pix[off+1],
		B: fb.Pix[off+2],
		A: fb.Pix[off+3],
	}
}

// Resize resizes fb, reusing backing memory when possible, and clears to transparent.
func (fb *Framebuffer) Resize(w, h int) {
	if fb == nil {
		return
	}
	need, ok := framebufferBytes(w, h)
	if !ok {
		fb.Width = 0
		fb.Height = 0
		fb.Pix = fb.Pix[:0]
		return
	}
	if cap(fb.Pix) >= need {
		fb.Pix = fb.Pix[:need]
		clear(fb.Pix)
	} else {
		fb.Pix = make([]byte, need)
	}
	fb.Width = w
	fb.Height = h
}

// Clear fills every pixel with c ([NoColor] clears to transparent black).
func (fb *Framebuffer) Clear(c Color) {
	if !c.IsSet() {
		clear(fb.Pix)
		return
	}
	if len(fb.Pix) < 4 {
		return
	}
	r, g, b := c.ResolveRGB()
	a := c.A
	if r == 0 && g == 0 && b == 0 && a == 0 {
		clear(fb.Pix)
		return
	}
	fb.Pix[0] = r
	fb.Pix[1] = g
	fb.Pix[2] = b
	fb.Pix[3] = a
	for filled := 4; filled < len(fb.Pix); filled *= 2 {
		copy(fb.Pix[filled:], fb.Pix[:filled])
	}
}

// Pixel returns the RGBA [Color] at (x, y), or [NoColor] if out of bounds or transparent.
func (fb *Framebuffer) Pixel(x, y int) Color {
	if x < 0 || y < 0 || x >= fb.Width || y >= fb.Height {
		return NoColor
	}
	off := (y*fb.Width + x) * 4
	a := fb.Pix[off+3]
	if a == 0 {
		return NoColor
	}
	return RGBA(fb.Pix[off+0], fb.Pix[off+1], fb.Pix[off+2], a)
}

// SetRGBA writes raw straight-RGBA bytes directly at (x, y) without alpha blending.
func (fb *Framebuffer) SetRGBA(x, y int, r, g, b, a uint8) {
	if x < 0 || y < 0 || x >= fb.Width || y >= fb.Height {
		return
	}
	off := (y*fb.Width + x) * 4
	fb.Pix[off+0] = r
	fb.Pix[off+1] = g
	fb.Pix[off+2] = b
	fb.Pix[off+3] = a
}

// SetPixel writes c at (x, y) using Porter-Duff source-over compositing for translucent colors.
func (fb *Framebuffer) SetPixel(x, y int, c Color) {
	if x < 0 || y < 0 || x >= fb.Width || y >= fb.Height || !c.IsSet() {
		return
	}
	sr, sg, sb := c.ResolveRGB()
	blendStraightOver(fb.Pix, (y*fb.Width+x)*4, sr, sg, sb, c.A)
}

// FillRect fills an axis-aligned pixel rectangle (x, y, w, h) with c.
func (fb *Framebuffer) FillRect(x, y, w, h int, c Color) {
	if !fb.valid() || w <= 0 || h <= 0 || !c.IsSet() {
		return
	}
	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(fb.Width, x+w)
	y1 := min(fb.Height, y+h)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	sa := c.A
	if sa == 0 {
		return
	}
	if sa == 255 {
		sr, sg, sb := c.ResolveRGB()
		rowBytes := (x1 - x0) * 4
		stride := fb.Width * 4
		firstOff := y0*stride + x0*4
		firstRow := fb.Pix[firstOff : firstOff+rowBytes]
		firstRow[0] = sr
		firstRow[1] = sg
		firstRow[2] = sb
		firstRow[3] = 255
		for filled := 4; filled < rowBytes; filled *= 2 {
			copy(firstRow[filled:], firstRow[:filled])
		}
		for py := y0 + 1; py < y1; py++ {
			off := py*stride + x0*4
			copy(fb.Pix[off:off+rowBytes], firstRow)
		}
		return
	}
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			fb.SetPixel(px, py, c)
		}
	}
}

// StrokeRect outlines a 1-pixel rectangle border at (x, y, w, h) in c.
func (fb *Framebuffer) StrokeRect(x, y, w, h int, c Color) {
	if w <= 0 || h <= 0 || !c.IsSet() {
		return
	}
	fb.DrawLine(x, y, x+w-1, y, c)
	if h > 1 {
		fb.DrawLine(x, y+h-1, x+w-1, y+h-1, c)
	}
	if h > 2 {
		fb.DrawLine(x, y+1, x, y+h-2, c)
		if w > 1 {
			fb.DrawLine(x+w-1, y+1, x+w-1, y+h-2, c)
		}
	}
}

// DrawLine draws an integer Bresenham line from (x0, y0) to (x1, y1).
func (fb *Framebuffer) DrawLine(x0, y0, x1, y1 int, c Color) {
	dx := absInt(x1 - x0)
	dy := absInt(y1 - y0)
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy
	for {
		fb.SetPixel(x0, y0, c)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// DrawLineAA draws an anti-aliased line using Xiaolin Wu's algorithm.
func (fb *Framebuffer) DrawLineAA(x0, y0, x1, y1 float64, c Color) {
	if !c.IsSet() || !fb.valid() ||
		math.IsNaN(x0) || math.IsNaN(y0) || math.IsNaN(x1) || math.IsNaN(y1) ||
		math.IsInf(x0, 0) || math.IsInf(y0, 0) || math.IsInf(x1, 0) || math.IsInf(y1, 0) {
		return
	}
	r, g, b := c.ResolveRGB()
	baseA := float64(c.A)
	plot := func(x, y int, cov float64) {
		if cov <= 0 {
			return
		}
		if a := uint8(math.Round(baseA * min(1, cov))); a > 0 {
			fb.SetPixel(x, y, RGBA(r, g, b, a))
		}
	}
	absDX := math.Abs(x1 - x0)
	absDY := math.Abs(y1 - y0)
	if math.IsInf(absDX, 0) || math.IsInf(absDY, 0) {
		absDX = math.Abs(x1*0.5 - x0*0.5)
		absDY = math.Abs(y1*0.5 - y0*0.5)
	}
	steep := absDY > absDX
	if steep {
		x0, y0 = y0, x0
		x1, y1 = y1, x1
	}
	if x0 > x1 {
		x0, x1 = x1, x0
		y0, y1 = y1, y0
	}
	dx := x1 - x0
	dy := y1 - y0
	if math.IsInf(dx, 0) || math.IsInf(dy, 0) {
		dx = x1*0.5 - x0*0.5
		dy = y1*0.5 - y0*0.5
	}
	grad := 1.0
	if dx != 0 {
		grad = dy / dx
	}
	limit, otherLimit := fb.Width, fb.Height
	if steep {
		limit, otherLimit = fb.Height, fb.Width
	}
	fpart := func(v float64) float64 { return v - math.Floor(v) }
	rfpart := func(v float64) float64 { return 1 - fpart(v) }

	xend1 := math.Round(x0)
	yend1 := y0 + grad*(xend1-x0)
	if xend1 >= 0 && xend1 < float64(limit) && yend1 >= -1 && yend1 < float64(otherLimit) {
		xgap := rfpart(x0 + 0.5)
		xpxl1 := int(xend1)
		ypxl1 := int(math.Floor(yend1))
		if steep {
			plot(ypxl1, xpxl1, rfpart(yend1)*xgap)
			plot(ypxl1+1, xpxl1, fpart(yend1)*xgap)
		} else {
			plot(xpxl1, ypxl1, rfpart(yend1)*xgap)
			plot(xpxl1, ypxl1+1, fpart(yend1)*xgap)
		}
	}

	xend2 := math.Round(x1)
	yend2 := y1 + grad*(xend2-x1)
	if xend2 >= 0 && xend2 < float64(limit) && yend2 >= -1 && yend2 < float64(otherLimit) {
		xgap := fpart(x1 + 0.5)
		xpxl2 := int(xend2)
		ypxl2 := int(math.Floor(yend2))
		if steep {
			plot(ypxl2, xpxl2, rfpart(yend2)*xgap)
			plot(ypxl2+1, xpxl2, fpart(yend2)*xgap)
		} else {
			plot(xpxl2, ypxl2, rfpart(yend2)*xgap)
			plot(xpxl2, ypxl2+1, fpart(yend2)*xgap)
		}
	}

	if xend2 <= 0 || xend1+1 >= float64(limit) {
		return
	}
	startX := int(math.Max(0, xend1+1))
	endX := int(math.Min(float64(limit), xend2))
	if startX >= endX {
		return
	}
	intery := yend1 + grad
	if float64(startX) > xend1+1 {
		intery = yend1 + (float64(startX)-xend1)*grad
	}
	if math.IsNaN(intery) || math.IsInf(intery, 0) {
		return
	}

	if steep {
		for x := startX; x < endX; x++ {
			if intery >= -1 && intery < float64(otherLimit) {
				yi := int(math.Floor(intery))
				plot(yi, x, rfpart(intery))
				plot(yi+1, x, fpart(intery))
			}
			intery += grad
		}
	} else {
		for x := startX; x < endX; x++ {
			if intery >= -1 && intery < float64(otherLimit) {
				yi := int(math.Floor(intery))
				plot(x, yi, rfpart(intery))
				plot(x, yi+1, fpart(intery))
			}
			intery += grad
		}
	}
}

// DrawCircle draws a 1-pixel midpoint circle outline centered at (cx, cy).
func (fb *Framebuffer) DrawCircle(cx, cy, r int, c Color) {
	if r < 0 || !c.IsSet() {
		return
	}
	if r == 0 {
		fb.SetPixel(cx, cy, c)
		return
	}
	x, y := r, 0
	err := 1 - r
	for x >= y {
		fb.SetPixel(cx+x, cy+y, c)
		fb.SetPixel(cx+y, cy+x, c)
		fb.SetPixel(cx-y, cy+x, c)
		fb.SetPixel(cx-x, cy+y, c)
		fb.SetPixel(cx-x, cy-y, c)
		fb.SetPixel(cx-y, cy-x, c)
		fb.SetPixel(cx+y, cy-x, c)
		fb.SetPixel(cx+x, cy-y, c)
		y++
		if err < 0 {
			err += 2*y + 1
		} else {
			x--
			err += 2*(y-x) + 1
		}
	}
}

// FillCircle draws a filled circle centered at (cx, cy) with radius r.
func (fb *Framebuffer) FillCircle(cx, cy, r int, c Color) {
	if r < 0 || !c.IsSet() {
		return
	}
	r2 := r * r
	y0 := max(0, cy-r)
	y1 := min(fb.Height-1, cy+r)
	for py := y0; py <= y1; py++ {
		dy := py - cy
		dxMax := int(math.Floor(math.Sqrt(float64(r2 - dy*dy))))
		x0 := max(0, cx-dxMax)
		x1 := min(fb.Width-1, cx+dxMax)
		for px := x0; px <= x1; px++ {
			fb.SetPixel(px, py, c)
		}
	}
}

// FillTriangle rasterizes a filled triangle with vertices (x0, y0), (x1, y1), and (x2, y2).
func (fb *Framebuffer) FillTriangle(x0, y0, x1, y1, x2, y2 int, c Color) {
	fb.FillPolygon([][2]int{{x0, y0}, {x1, y1}, {x2, y2}}, c)
}

// FillPolygon rasterizes a filled simple polygon using scanline even-odd fill.
func (fb *Framebuffer) FillPolygon(pts [][2]int, c Color) {
	n := len(pts)
	if n < 3 || !c.IsSet() {
		return
	}
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts[1:] {
		minY = min(minY, p[1])
		maxY = max(maxY, p[1])
	}
	minY = max(0, minY)
	maxY = min(fb.Height-1, maxY)
	if minY > maxY {
		return
	}

	var xs []int
	for y := minY; y <= maxY; y++ {
		xs = xs[:0]
		fy := float64(y) + 0.5
		j := n - 1
		for i := range n {
			yi := float64(pts[i][1])
			yj := float64(pts[j][1])
			if (yi <= fy && yj > fy) || (yj <= fy && yi > fy) {
				xi := float64(pts[i][0])
				xj := float64(pts[j][0])
				ix := xi + (fy-yi)*(xj-xi)/(yj-yi)
				xs = append(xs, int(math.Round(ix)))
			}
			j = i
		}
		slices.Sort(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			xStart := max(0, xs[i])
			xEnd := min(fb.Width-1, xs[i+1])
			for px := xStart; px <= xEnd; px++ {
				fb.SetPixel(px, y, c)
			}
		}
	}
}

// SubImage returns a copied sub-rectangle of fb clamped to bounds.
func (fb *Framebuffer) SubImage(x, y, w, h int) *Framebuffer {
	if !fb.valid() || w <= 0 || h <= 0 {
		return NewFramebuffer(0, 0)
	}
	x0 := max(0, x)
	y0 := max(0, y)
	x1 := fb.Width
	if x <= fb.Width-w {
		x1 = x + w
	}
	y1 := fb.Height
	if y <= fb.Height-h {
		y1 = y + h
	}
	if x1 <= x0 || y1 <= y0 {
		return NewFramebuffer(0, 0)
	}
	outW, outH := x1-x0, y1-y0
	out := NewFramebuffer(outW, outH)
	for row := range outH {
		sOff := ((y0+row)*fb.Width + x0) * 4
		dOff := row * outW * 4
		copy(out.Pix[dOff:dOff+outW*4], fb.Pix[sOff:sOff+outW*4])
	}
	return out
}

// BlitScaled scales src to fill fb's current Width x Height dimensions.
func (fb *Framebuffer) BlitScaled(src *Framebuffer) {
	if fb == nil || src == nil || fb.Width <= 0 || fb.Height <= 0 {
		return
	}
	src.ScaleInto(fb, fb.Width, fb.Height)
}

// ScaleTo resizes fb to dstW x dstH using area-averaging box filtering when shrinking
// and bilinear interpolation when enlarging.
func (fb *Framebuffer) ScaleTo(dstW, dstH int) *Framebuffer {
	out := NewFramebuffer(dstW, dstH)
	fb.ScaleInto(out, dstW, dstH)
	return out
}

// ScaleInto resizes fb into dst at dstW x dstH, reusing dst's backing slice across frames.
func (fb *Framebuffer) ScaleInto(dst *Framebuffer, dstW, dstH int) {
	if dst == nil {
		return
	}
	need, ok := framebufferBytes(dstW, dstH)
	if !ok {
		dst.Width = 0
		dst.Height = 0
		dst.Pix = dst.Pix[:0]
		return
	}
	if !fb.valid() {
		dst.Resize(dstW, dstH)
		return
	}
	if cap(dst.Pix) >= need {
		dst.Pix = dst.Pix[:need]
	} else {
		dst.Pix = make([]byte, need)
	}
	dst.Width = dstW
	dst.Height = dstH

	if dstW == fb.Width && dstH == fb.Height {
		copy(dst.Pix, fb.Pix[:need])
		return
	}
	scaleX := float64(fb.Width) / float64(dstW)
	scaleY := float64(fb.Height) / float64(dstH)

	for dy := range dstH {
		rowOff := dy * dstW * 4
		for dx := range dstW {
			r, g, b, a := fb.sampleAreaOrBilinear(dx, dy, scaleX, scaleY)
			off := rowOff + dx*4
			dst.Pix[off+0] = r
			dst.Pix[off+1] = g
			dst.Pix[off+2] = b
			dst.Pix[off+3] = a
		}
	}
}

// EncodePNG writes the straight-alpha RGBA framebuffer as a fast-compressed PNG to w.
func (fb *Framebuffer) EncodePNG(w io.Writer) error {
	if !fb.valid() {
		return nil
	}
	return fastPNGEncoder.Encode(w, &image.NRGBA{
		Pix:    fb.Pix[:fb.Width*fb.Height*4],
		Stride: fb.Width * 4,
		Rect:   image.Rect(0, 0, fb.Width, fb.Height),
	})
}

// ContentHash computes a 64-bit XXH64 digest of fb's pixels and dimensions for upload caching.
func (fb *Framebuffer) ContentHash() uint64 {
	h, _ := fb.contentHashAndOpacity()
	return h
}

func resolveGraphicsMode(requested GraphicsMode, caps Capabilities) GraphicsMode {
	switch requested {
	case GraphicsAuto:
		if caps.KittyGraphics {
			return GraphicsKitty
		}
		if caps.Sixel {
			return GraphicsSixel
		}
		return GraphicsHalfBlock
	case GraphicsKitty:
		if caps.KittyGraphics {
			return GraphicsKitty
		}
		if caps.Sixel {
			return GraphicsSixel
		}
		return GraphicsHalfBlock
	case GraphicsSixel:
		if caps.Sixel {
			return GraphicsSixel
		}
		return GraphicsHalfBlock
	default:
		return requested
	}
}

func subcellDimensions(mode GraphicsMode, caps Capabilities) (int, int) {
	switch mode {
	case GraphicsHalfBlock:
		return 1, 2
	case GraphicsQuadrant:
		return 2, 2
	case GraphicsSextant:
		return 2, 3
	case GraphicsBraille:
		return 2, 4
	case GraphicsASCII:
		return 1, 1
	case GraphicsKitty, GraphicsSixel:
		return cellPixels(caps)
	default:
		return 1, 2
	}
}

type pixelRect struct {
	X, Y, W, H int
}

func (p pixelRect) empty() bool { return p.W <= 0 || p.H <= 0 }

type placement struct {
	id       uint32
	rect     Rect
	protocol GraphicsMode
	pixels   *Framebuffer
	hash     uint64
	zIndex   int32
	src      pixelRect
	opaque   bool
	control  *HostNode
}

func (p placement) sourceRect() pixelRect {
	if p.src.W > 0 && p.src.H > 0 {
		return p.src
	}
	if p.pixels == nil {
		return pixelRect{}
	}
	return pixelRect{W: p.pixels.Width, H: p.pixels.Height}
}

func (p placement) resolvePixels(targetW, targetH int) *Framebuffer {
	pb := p.pixels
	if pb == nil {
		return nil
	}
	src := p.sourceRect()
	if src.X != 0 || src.Y != 0 || src.W != pb.Width || src.H != pb.Height {
		pb = pb.SubImage(src.X, src.Y, src.W, src.H)
	}
	if targetW > 0 && targetH > 0 && pb.Width > 0 && pb.Height > 0 && (pb.Width != targetW || pb.Height != targetH) {
		pb = pb.ScaleTo(targetW, targetH)
	}
	return pb
}

func subSourceRect(src pixelRect, full, sub Rect) pixelRect {
	if full.W <= 0 || full.H <= 0 || src.W <= 0 || src.H <= 0 {
		return src
	}
	x0 := clampInt(src.X+(sub.X-full.X)*src.W/full.W, src.X, src.X+src.W)
	x1 := clampInt(src.X+(sub.X+sub.W-full.X)*src.W/full.W, x0, src.X+src.W)
	y0 := clampInt(src.Y+(sub.Y-full.Y)*src.H/full.H, src.Y, src.Y+src.H)
	y1 := clampInt(src.Y+(sub.Y+sub.H-full.Y)*src.H/full.H, y0, src.Y+src.H)
	if x1 <= x0 {
		if x0 >= src.X+src.W {
			x0 = src.X + src.W - 1
		}
		x1 = x0 + 1
	}
	if y1 <= y0 {
		if y0 >= src.Y+src.H {
			y0 = src.Y + src.H - 1
		}
		y1 = y0 + 1
	}
	return pixelRect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func normalizeSourceRect(pb *Framebuffer, src pixelRect) pixelRect {
	if pb == nil || src.empty() || (src.X == 0 && src.Y == 0 && src.W == pb.Width && src.H == pb.Height) {
		return pixelRect{}
	}
	return src
}

func sanitizePlacementID(id uint32) uint32 {
	id &= 0x7FFFFFFF
	if id == 0 {
		return 1
	}
	return id
}

func framebufferBytes(w, h int) (int, bool) {
	if w <= 0 || h <= 0 || w > math.MaxInt/4/h {
		return 0, false
	}
	return w * h * 4, true
}

func (fb *Framebuffer) valid() bool {
	if fb == nil {
		return false
	}
	need, ok := framebufferBytes(fb.Width, fb.Height)
	return ok && len(fb.Pix) >= need
}

var fastPNGEncoder = png.Encoder{CompressionLevel: png.BestSpeed}

func blendOverOpaque(pix []byte, off int, r, g, b, a uint8) {
	if a == 0 {
		return
	}
	if a == 255 {
		pix[off], pix[off+1], pix[off+2], pix[off+3] = r, g, b, 255
		return
	}
	au, ia := uint32(a), uint32(255-a)
	pix[off] = uint8((uint32(r)*au + uint32(pix[off])*ia + 127) / 255)
	pix[off+1] = uint8((uint32(g)*au + uint32(pix[off+1])*ia + 127) / 255)
	pix[off+2] = uint8((uint32(b)*au + uint32(pix[off+2])*ia + 127) / 255)
	pix[off+3] = 255
}

func blendStraightOver(pix []byte, off int, sr, sg, sb, sa uint8) {
	if sa == 0 {
		return
	}
	if sa == 255 || pix[off+3] == 0 {
		pix[off], pix[off+1], pix[off+2], pix[off+3] = sr, sg, sb, sa
		return
	}
	da := uint32(pix[off+3])
	sAlpha := uint32(sa)
	invSA := 255 - sAlpha
	outA := sAlpha + (da*invSA+127)/255
	if outA == 0 {
		return
	}
	denom := outA * 255
	half := denom / 2
	r := (uint32(sr)*sAlpha*255 + uint32(pix[off+0])*da*invSA + half) / denom
	g := (uint32(sg)*sAlpha*255 + uint32(pix[off+1])*da*invSA + half) / denom
	b := (uint32(sb)*sAlpha*255 + uint32(pix[off+2])*da*invSA + half) / denom
	pix[off+0] = uint8(min(r, 255))
	pix[off+1] = uint8(min(g, 255))
	pix[off+2] = uint8(min(b, 255))
	pix[off+3] = uint8(min(outA, 255))
}

func (fb *Framebuffer) sampleAreaOrBilinear(dx, dy int, scaleX, scaleY float64) (uint8, uint8, uint8, uint8) {
	return fb.sampleRectAreaOrBilinear(0, 0, fb.Width, fb.Height, dx, dy, scaleX, scaleY)
}

func (fb *Framebuffer) sampleRectAreaOrBilinear(rx, ry, rw, rh, dx, dy int, scaleX, scaleY float64) (uint8, uint8, uint8, uint8) {
	if scaleX >= 1.0 && scaleY >= 1.0 {
		sx0 := rx + int(float64(dx)*scaleX)
		sy0 := ry + int(float64(dy)*scaleY)
		sx1 := max(sx0+1, rx+int(math.Ceil(float64(dx+1)*scaleX)))
		sy1 := max(sy0+1, ry+int(math.Ceil(float64(dy+1)*scaleY)))
		sx0 = clampInt(sx0, rx, rx+rw-1)
		sy0 = clampInt(sy0, ry, ry+rh-1)
		sx1 = clampInt(sx1, sx0+1, rx+rw)
		sy1 = clampInt(sy1, sy0+1, ry+rh)

		stepX := max(1, (sx1-sx0)/4)
		stepY := max(1, (sy1-sy0)/4)

		var sumR, sumG, sumB, sumA, count uint64
		for sy := sy0; sy < sy1; sy += stepY {
			rowBase := sy * fb.Width * 4
			for sx := sx0; sx < sx1; sx += stepX {
				off := rowBase + sx*4
				a := uint64(fb.Pix[off+3])
				sumR += uint64(fb.Pix[off+0]) * a
				sumG += uint64(fb.Pix[off+1]) * a
				sumB += uint64(fb.Pix[off+2]) * a
				sumA += a
				count++
			}
		}
		if count == 0 || sumA == 0 {
			return 0, 0, 0, 0
		}
		avgA := uint8((sumA + count/2) / count)
		avgR := uint8((sumR + sumA/2) / sumA)
		avgG := uint8((sumG + sumA/2) / sumA)
		avgB := uint8((sumB + sumA/2) / sumA)
		return avgR, avgG, avgB, avgA
	}

	fx := float64(rx) + (float64(dx)+0.5)*scaleX - 0.5
	fy := float64(ry) + (float64(dy)+0.5)*scaleY - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	wx := fx - float64(x0)
	wy := fy - float64(y0)
	x1 := clampInt(x0+1, rx, rx+rw-1)
	y1 := clampInt(y0+1, ry, ry+rh-1)
	x0 = clampInt(x0, rx, rx+rw-1)
	y0 = clampInt(y0, ry, ry+rh-1)

	get := func(px, py int) (float64, float64, float64, float64) {
		off := (py*fb.Width + px) * 4
		a := float64(fb.Pix[off+3])
		return float64(fb.Pix[off+0]) * a, float64(fb.Pix[off+1]) * a, float64(fb.Pix[off+2]) * a, a
	}
	r00, g00, b00, a00 := get(x0, y0)
	r10, g10, b10, a10 := get(x1, y0)
	r01, g01, b01, a01 := get(x0, y1)
	r11, g11, b11, a11 := get(x1, y1)

	w00 := (1 - wx) * (1 - wy)
	w10 := wx * (1 - wy)
	w01 := (1 - wx) * wy
	w11 := wx * wy

	a := a00*w00 + a10*w10 + a01*w01 + a11*w11
	if a < 0.5 {
		return 0, 0, 0, 0
	}
	r := (r00*w00 + r10*w10 + r01*w01 + r11*w11) / a
	g := (g00*w00 + g10*w10 + g01*w01 + g11*w11) / a
	b := (b00*w00 + b10*w10 + b01*w01 + b11*w11) / a
	return clampByte(r), clampByte(g), clampByte(b), clampByte(a)
}

// contentHashAndOpacity computes fb's 64-bit XXH64 digest and reports whether every pixel
// in fb has alpha == 255 in a single pass with zero extra memory traffic.
func (fb *Framebuffer) contentHashAndOpacity() (uint64, bool) {
	if fb == nil {
		return 0, false
	}
	nBytes := fb.Width * fb.Height * 4
	if nBytes <= 0 || len(fb.Pix) < nBytes {
		return xxh64(fb.Pix, uint64(uint32(fb.Width))<<32|uint64(uint32(fb.Height))), false
	}
	return xxh64RGBA(fb.Pix[:nBytes], uint64(uint32(fb.Width))<<32|uint64(uint32(fb.Height)))
}

const (
	xxPrime1    uint64 = 11400714785074694791
	xxPrime2    uint64 = 14029467366897019727
	xxPrime3    uint64 = 1609587929392839161
	xxPrime4    uint64 = 9650029242287828579
	xxPrime5    uint64 = 2870177450012600261
	alphaMask64 uint64 = 0xFF000000FF000000
	alphaMask32 uint32 = 0xFF000000
)

func xxRound(acc, input uint64) uint64 {
	acc += input * xxPrime2
	acc = bits.RotateLeft64(acc, 31)
	return acc * xxPrime1
}

func xxMerge(acc, val uint64) uint64 {
	acc ^= xxRound(0, val)
	return acc*xxPrime1 + xxPrime4
}

func xxh64(b []byte, seed uint64) uint64 {
	h, _ := xxh64RGBA(b, seed)
	return h
}

func xxh64RGBA(b []byte, seed uint64) (uint64, bool) {
	n := len(b)
	alphaAcc := ^uint64(0)
	alphaTail := ^uint32(0)
	var h uint64
	if n >= 32 {
		v1 := seed + xxPrime1 + xxPrime2
		v2 := seed + xxPrime2
		v3 := seed
		v4 := seed - xxPrime1
		for len(b) >= 32 {
			w0 := binary.LittleEndian.Uint64(b[0:8])
			w1 := binary.LittleEndian.Uint64(b[8:16])
			w2 := binary.LittleEndian.Uint64(b[16:24])
			w3 := binary.LittleEndian.Uint64(b[24:32])
			alphaAcc &= w0 & w1 & w2 & w3
			v1 = xxRound(v1, w0)
			v2 = xxRound(v2, w1)
			v3 = xxRound(v3, w2)
			v4 = xxRound(v4, w3)
			b = b[32:]
		}
		h = bits.RotateLeft64(v1, 1) + bits.RotateLeft64(v2, 7) + bits.RotateLeft64(v3, 12) + bits.RotateLeft64(v4, 18)
		h = xxMerge(h, v1)
		h = xxMerge(h, v2)
		h = xxMerge(h, v3)
		h = xxMerge(h, v4)
	} else {
		h = seed + xxPrime5
	}
	h += uint64(n)
	for ; len(b) >= 8; b = b[8:] {
		w0 := binary.LittleEndian.Uint64(b[:8])
		alphaAcc &= w0
		h ^= xxRound(0, w0)
		h = bits.RotateLeft64(h, 27)*xxPrime1 + xxPrime4
	}
	if len(b) >= 4 {
		w32 := binary.LittleEndian.Uint32(b[:4])
		alphaTail &= w32
		h ^= uint64(w32) * xxPrime1
		h = bits.RotateLeft64(h, 23)*xxPrime2 + xxPrime3
		b = b[4:]
	}
	for _, c := range b {
		h ^= uint64(c) * xxPrime5
		h = bits.RotateLeft64(h, 11) * xxPrime1
	}
	h ^= h >> 33
	h *= xxPrime2
	h ^= h >> 29
	h *= xxPrime3
	h ^= h >> 32
	opaque := n > 0 && n&3 == 0 && (alphaAcc&alphaMask64) == alphaMask64 && (alphaTail&alphaMask32) == alphaMask32
	return h, opaque
}

func blendRGBOverCellBG(r, g, b, a uint8, cellBG, backdrop Color) Color {
	if a == 0 {
		return cellBG.toCellColor()
	}
	if a == 255 {
		return RGB(r, g, b)
	}
	dst := cellBG
	if !dst.IsSet() || dst.IsDefault() {
		dst = backdrop
	}
	if !dst.IsSet() || dst.IsDefault() {
		return RGB(r, g, b)
	}
	if dst.kind != colorOKLCH && dst.A == 255 {
		sa := uint32(a)
		inv := 255 - sa
		return RGB(
			uint8((uint32(r)*sa+uint32(dst.R)*inv+127)/255),
			uint8((uint32(g)*sa+uint32(dst.G)*inv+127)/255),
			uint8((uint32(b)*sa+uint32(dst.B)*inv+127)/255),
		)
	}
	return RGBA(r, g, b, a).blendOverToCell(dst, backdrop)
}

func (b *Buffer) writeBlitCell(cellRow []Cell, cx, cy int, ch rune, fg, bg Color) {
	fg = fg.toCellColor()
	bg = bg.toCellColor()
	if dst := &cellRow[cx]; dst.Width == 1 && fg.IsOpaque() && (bg.IsOpaque() || !bg.IsSet()) {
		if !bg.IsSet() {
			bg = dst.BG
		}
		*dst = Cell{Rune: ch, Width: 1, FG: fg, BG: bg}
		return
	}
	b.setRune(cx, cy, ch, fg, bg)
}

// A terminal with a color-keyed glyph cache ([Capabilities.ColorKeyedGlyphs]) rasterizes a
// glyph again for every pair of colors it is drawn in, and only a cell with two colors needs
// a glyph. Its blitters therefore draw a cell whose subpixels are within keyedMergeDistSq of
// each other, a difference too small to see, as their mean on the background alone, and
// round the colors of the cells that keep two to 6 bits per channel so that pairs recur.
// The rounding moves a channel by 2 at most, in a cell that holds an edge of 7 or more.
const keyedMergeDistSq = 108

func keyedChannel(v uint8) uint8 {
	q := (uint16(v)*63 + 127) / 255
	return uint8(q<<2 | q>>4)
}

func keyedRGB(c [3]uint8) [3]uint8 {
	return [3]uint8{keyedChannel(c[0]), keyedChannel(c[1]), keyedChannel(c[2])}
}

func meanRGB(a, c [3]uint8) [3]uint8 {
	return [3]uint8{
		uint8((uint16(a[0]) + uint16(c[0]) + 1) / 2),
		uint8((uint16(a[1]) + uint16(c[1]) + 1) / 2),
		uint8((uint16(a[2]) + uint16(c[2]) + 1) / 2),
	}
}

// keyedPair fits the two colors of a cell to a color-keyed glyph cache. It returns the same
// color twice when the cell should be drawn with one.
func keyedPair(a, c [3]uint8) (qa, qc [3]uint8) {
	if rgbDistSq(a, c) > keyedMergeDistSq {
		if qa, qc = keyedRGB(a), keyedRGB(c); qa != qc {
			return qa, qc
		}
	}
	m := meanRGB(a, c)
	return m, m
}

// meanSamples is the color a cell's subpixels average to.
func meanSamples(samples [][3]uint8) Color {
	var r, g, b uint32
	for _, s := range samples {
		r += uint32(s[0])
		g += uint32(s[1])
		b += uint32(s[2])
	}
	n := uint32(len(samples))
	return RGB(uint8((r+n/2)/n), uint8((g+n/2)/n), uint8((b+n/2)/n))
}

// keyedColor rounds a pixel color that shares its cell with one the blitter did not choose.
func keyedColor(c Color) Color {
	if c.kind != colorRGB || c.A != 255 {
		return c
	}
	return RGB(keyedChannel(c.R), keyedChannel(c.G), keyedChannel(c.B))
}

// keyedColors is [keyedPair] for two opaque RGB colors, and leaves any others alone.
func keyedColors(a, c Color) (Color, Color) {
	if a.kind != colorRGB || c.kind != colorRGB || a.A != 255 || c.A != 255 {
		return a, c
	}
	qa, qc := keyedPair([3]uint8{a.R, a.G, a.B}, [3]uint8{c.R, c.G, c.B})
	return RGB(qa[0], qa[1], qa[2]), RGB(qc[0], qc[1], qc[2])
}

func (b *Buffer) blitHalfBlock(rect Rect, fb *Framebuffer) {
	if b == nil || !fb.valid() || rect.Empty() {
		return
	}
	vis := rect.Intersect(b.clip)
	if vis.Empty() {
		return
	}
	dstPixW := rect.W
	dstPixH := rect.H * 2
	pix := fb.Pix
	exact := fb.Width == dstPixW && fb.Height == dstPixH
	pixStride := fb.Width * 4
	scaleX := float64(fb.Width) / float64(dstPixW)
	scaleY := float64(fb.Height) / float64(dstPixH)
	backdrop := b.Caps.defaultBackdrop()
	keyed := b.Caps.ColorKeyedGlyphs

	for cy := vis.Y; cy < vis.Y+vis.H; cy++ {
		ly := cy - rect.Y
		cellRow := b.Cells[cy*b.Width : (cy+1)*b.Width]
		rowDirty := false
		topRowOff := (ly * 2) * pixStride
		botRowOff := topRowOff + pixStride
		for cx := vis.X; cx < vis.X+vis.W; cx++ {
			lx := cx - rect.X
			var tr, tg, tb, ta, br, bg, bb, ba uint8
			if exact {
				lx4 := lx * 4
				tOff := topRowOff + lx4
				bOff := botRowOff + lx4
				tr, tg, tb, ta = pix[tOff], pix[tOff+1], pix[tOff+2], pix[tOff+3]
				br, bg, bb, ba = pix[bOff], pix[bOff+1], pix[bOff+2], pix[bOff+3]
			} else {
				tr, tg, tb, ta = fb.sampleAreaOrBilinear(lx, ly*2, scaleX, scaleY)
				br, bg, bb, ba = fb.sampleAreaOrBilinear(lx, ly*2+1, scaleX, scaleY)
			}
			if (ta | ba) == 0 {
				continue
			}
			if (ta & ba) == 255 {
				if keyed {
					qa, qc := keyedPair([3]uint8{tr, tg, tb}, [3]uint8{br, bg, bb})
					tr, tg, tb, br, bg, bb = qa[0], qa[1], qa[2], qc[0], qc[1], qc[2]
				}
				topC := RGB(tr, tg, tb)
				botC := RGB(br, bg, bb)
				if topC == botC {
					b.writeBlitCell(cellRow, cx, cy, ' ', topC, topC)
				} else {
					b.writeBlitCell(cellRow, cx, cy, '▀', topC, botC)
				}
				rowDirty = true
				continue
			}
			existingBG := cellRow[cx].BG
			topC := blendRGBOverCellBG(tr, tg, tb, ta, existingBG, backdrop)
			botC := blendRGBOverCellBG(br, bg, bb, ba, existingBG, backdrop)
			if keyed {
				switch {
				case ta == 0:
					botC = keyedColor(botC)
				case ba == 0:
					topC = keyedColor(topC)
				default:
					topC, botC = keyedColors(topC, botC)
				}
			}
			switch {
			case ta == 0 && ba > 0:
				b.writeBlitCell(cellRow, cx, cy, '▄', botC, existingBG)
			case ba == 0 && ta > 0:
				b.writeBlitCell(cellRow, cx, cy, '▀', topC, existingBG)
			case topC == botC:
				b.writeBlitCell(cellRow, cx, cy, ' ', topC, topC)
			default:
				b.writeBlitCell(cellRow, cx, cy, '▀', topC, botC)
			}
			rowDirty = true
		}
		if rowDirty {
			b.dirtyRows[cy] = true
		}
	}
}

var quadrantGlyphs = [16]rune{
	' ', '▘', '▝', '▀',
	'▖', '▌', '▞', '▛',
	'▗', '▚', '▐', '▜',
	'▄', '▙', '▟', '█',
}

func quadrantRune(mask uint8) rune { return quadrantGlyphs[mask&0x0F] }

func sextantRune(mask uint8) rune {
	switch mask & 0x3F {
	case 0:
		return ' '
	case 0x15:
		return '▌'
	case 0x2A:
		return '▐'
	case 0x3F:
		return '█'
	default:
		m := int(mask & 0x3F)
		idx := m - 1
		if m > 0x15 {
			idx--
		}
		if m > 0x2A {
			idx--
		}
		return rune(0x1FB00 + idx)
	}
}

func (b *Buffer) blitQuadrant(rect Rect, fb *Framebuffer) {
	b.blitSubcell2xN(rect, fb, 2, quadrantRune)
}

func (b *Buffer) blitSextant(rect Rect, fb *Framebuffer) {
	b.blitSubcell2xN(rect, fb, 3, sextantRune)
}

func (b *Buffer) blitSubcell2xN(rect Rect, fb *Framebuffer, subH int, glyph func(uint8) rune) {
	if b == nil || !fb.valid() || rect.Empty() {
		return
	}
	vis := rect.Intersect(b.clip)
	if vis.Empty() {
		return
	}
	dstPixW := rect.W * 2
	dstPixH := rect.H * subH
	pix := fb.Pix
	exact := fb.Width == dstPixW && fb.Height == dstPixH
	pixStride := fb.Width * 4
	scaleX := float64(fb.Width) / float64(dstPixW)
	scaleY := float64(fb.Height) / float64(dstPixH)
	backdrop := b.Caps.defaultBackdrop()
	keyed := b.Caps.ColorKeyedGlyphs
	n := subH * 2

	var samplesBuf [6][3]uint8
	var rawBuf [6][4]uint8
	samples := samplesBuf[:n]
	raw := rawBuf[:n]

	for cy := vis.Y; cy < vis.Y+vis.H; cy++ {
		ly := cy - rect.Y
		cellRow := b.Cells[cy*b.Width : (cy+1)*b.Width]
		rowDirty := false
		rBase := (ly * subH) * pixStride
		for cx := vis.X; cx < vis.X+vis.W; cx++ {
			lx := cx - rect.X
			if exact {
				lx8 := lx * 8
				for row := range subH {
					o := rBase + row*pixStride + lx8
					raw[row*2] = [4]uint8{pix[o], pix[o+1], pix[o+2], pix[o+3]}
					raw[row*2+1] = [4]uint8{pix[o+4], pix[o+5], pix[o+6], pix[o+7]}
				}
			} else {
				px0, py0 := lx*2, ly*subH
				for row := range subH {
					i := row * 2
					raw[i][0], raw[i][1], raw[i][2], raw[i][3] = fb.sampleAreaOrBilinear(px0, py0+row, scaleX, scaleY)
					raw[i+1][0], raw[i+1][1], raw[i+1][2], raw[i+1][3] = fb.sampleAreaOrBilinear(px0+1, py0+row, scaleX, scaleY)
				}
			}
			allOpaque := uint8(255)
			anyOpaque := uint8(0)
			for i := range n {
				allOpaque &= raw[i][3]
				anyOpaque |= raw[i][3]
			}
			if anyOpaque == 0 {
				continue
			}

			var mask uint8
			var fg, bg Color
			if allOpaque == 255 {
				for i := range n {
					samples[i] = [3]uint8{raw[i][0], raw[i][1], raw[i][2]}
				}
				mask, fg, bg = partitionTwoColors(samples)
				if keyed && fg != bg {
					if fg, bg = keyedColors(fg, bg); fg == bg {
						mask, bg = 0, meanSamples(samples)
					}
				}
			} else {
				existingBG := cellRow[cx].BG
				var clearMask uint8
				for i := range n {
					p := raw[i]
					c := blendRGBOverCellBG(p[0], p[1], p[2], p[3], existingBG, backdrop)
					if p[3] == 0 {
						clearMask |= 1 << uint(i)
						if !c.IsSet() || c.IsDefault() {
							c = backdrop
						}
					}
					cr, cg, cb := c.ResolveRGB()
					samples[i] = [3]uint8{cr, cg, cb}
				}
				mask, fg, bg = subpixelColors(samples, clearMask, existingBG)
				if keyed {
					// The background can be the cell's own, which has to stay as it is.
					if fg = keyedColor(fg); bg != existingBG {
						bg = keyedColor(bg)
					}
				}
			}
			r := glyph(mask)
			switch r {
			case ' ':
				b.writeBlitCell(cellRow, cx, cy, ' ', bg, bg)
			case '█':
				b.writeBlitCell(cellRow, cx, cy, ' ', fg, fg)
			default:
				b.writeBlitCell(cellRow, cx, cy, r, fg, bg)
			}
			rowDirty = true
		}
		if rowDirty {
			b.dirtyRows[cy] = true
		}
	}
}

var brailleBit = [4][2]uint8{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

func (b *Buffer) blitBraille(rect Rect, fb *Framebuffer) {
	if b == nil || !fb.valid() || rect.Empty() {
		return
	}
	vis := rect.Intersect(b.clip)
	if vis.Empty() {
		return
	}
	dstPixW := rect.W * 2
	dstPixH := rect.H * 4
	pix := fb.Pix
	exact := fb.Width == dstPixW && fb.Height == dstPixH
	pixStride := fb.Width * 4
	scaleX := float64(fb.Width) / float64(dstPixW)
	scaleY := float64(fb.Height) / float64(dstPixH)
	keyed := b.Caps.ColorKeyedGlyphs

	for cy := vis.Y; cy < vis.Y+vis.H; cy++ {
		ly := cy - rect.Y
		cellRow := b.Cells[cy*b.Width : (cy+1)*b.Width]
		rowDirty := false
		rowBase := (ly * 4) * pixStride
		for cx := vis.X; cx < vis.X+vis.W; cx++ {
			lx := cx - rect.X
			existingBG := cellRow[cx].BG
			bgR, bgG, bgB := existingBG.ResolveRGB()
			bgRGB := [3]uint8{bgR, bgG, bgB}
			bgUnset := !existingBG.IsSet() || existingBG.IsDefault()

			var mask uint8
			var sumR, sumG, sumB, litCount uint32
			var samples [8][3]uint8
			opaque := 0
			for sy := range 4 {
				syOff := rowBase + sy*pixStride + lx*8
				for sx := range 2 {
					var r, g, bl, a uint8
					if exact {
						off := syOff + sx*4
						r, g, bl, a = pix[off], pix[off+1], pix[off+2], pix[off+3]
					} else {
						r, g, bl, a = fb.sampleAreaOrBilinear(lx*2+sx, ly*4+sy, scaleX, scaleY)
					}
					rgb := [3]uint8{r, g, bl}
					samples[sy*2+sx] = rgb
					if a == 255 {
						opaque++
					}
					if a < 64 {
						continue
					}
					if bgUnset || rgbDistSq(rgb, bgRGB) >= 400 {
						mask |= brailleBit[sy][sx]
						sumR += uint32(r)
						sumG += uint32(g)
						sumB += uint32(bl)
						litCount++
					}
				}
			}
			if bgUnset && opaque == len(samples) {
				// Over the terminal's own background every opaque pixel differs
				// from it, so lighting them all would lose the shape. Split the
				// cell into its two colors instead: dots for the smaller group.
				b.writeBrailleTwoColor(cellRow, cx, cy, samples[:], keyed)
				rowDirty = true
				continue
			}
			if mask == 0 {
				continue
			}
			fr := uint8((sumR + litCount/2) / litCount)
			fgC := uint8((sumG + litCount/2) / litCount)
			fbl := uint8((sumB + litCount/2) / litCount)
			ink := RGB(fr, fgC, fbl)
			if keyed {
				ink = keyedColor(ink)
			}
			b.writeBlitCell(cellRow, cx, cy, rune(0x2800+int(mask)), ink, NoColor)
			rowDirty = true
		}
		if rowDirty {
			b.dirtyRows[cy] = true
		}
	}
}

func (b *Buffer) writeBrailleTwoColor(cellRow []Cell, cx, cy int, samples [][3]uint8, keyed bool) {
	split, fg, bg := partitionTwoColors(samples)
	if keyed && fg != bg {
		if fg, bg = keyedColors(fg, bg); fg == bg {
			bg = meanSamples(samples)
		}
	}
	if fg == bg {
		b.writeBlitCell(cellRow, cx, cy, ' ', bg, bg)
		return
	}
	if bits.OnesCount8(split) > len(samples)/2 {
		split, fg, bg = ^split, bg, fg
	}
	var mask uint8
	for i := range samples {
		if split&(1<<uint(i)) != 0 {
			mask |= brailleBit[i/2][i%2]
		}
	}
	b.writeBlitCell(cellRow, cx, cy, rune(0x2800+int(mask)), fg, bg)
}

const asciiRamp = " .:-=+*#%@"

func (b *Buffer) blitASCII(rect Rect, fb *Framebuffer) {
	if b == nil || !fb.valid() || rect.Empty() {
		return
	}
	vis := rect.Intersect(b.clip)
	if vis.Empty() {
		return
	}
	pix := fb.Pix
	exact := fb.Width == rect.W && fb.Height == rect.H
	pixStride := fb.Width * 4
	scaleX := float64(fb.Width) / float64(rect.W)
	scaleY := float64(fb.Height) / float64(rect.H)
	backdrop := b.Caps.defaultBackdrop()
	keyed := b.Caps.ColorKeyedGlyphs

	for cy := vis.Y; cy < vis.Y+vis.H; cy++ {
		ly := cy - rect.Y
		cellRow := b.Cells[cy*b.Width : (cy+1)*b.Width]
		rowDirty := false
		rowOff := ly * pixStride
		for cx := vis.X; cx < vis.X+vis.W; cx++ {
			lx := cx - rect.X
			var r, g, bl, a uint8
			if exact {
				off := rowOff + lx*4
				r, g, bl, a = pix[off], pix[off+1], pix[off+2], pix[off+3]
			} else {
				r, g, bl, a = fb.sampleAreaOrBilinear(lx, ly, scaleX, scaleY)
			}
			if a < 64 {
				continue
			}
			c := blendRGBOverCellBG(r, g, bl, a, cellRow[cx].BG, backdrop)
			if keyed {
				c = keyedColor(c)
			}
			cr, cg, cb := c.ResolveRGB()
			lum := (299*int(cr) + 587*int(cg) + 114*int(cb)) / 1000
			idx := lum * (len(asciiRamp) - 1) / 255
			b.writeBlitCell(cellRow, cx, cy, rune(asciiRamp[idx]), c, NoColor)
			rowDirty = true
		}
		if rowDirty {
			b.dirtyRows[cy] = true
		}
	}
}

func partitionTwoColors(samples [][3]uint8) (mask uint8, fg, bg Color) {
	n := len(samples)
	if n == 0 {
		return 0, DefaultColor, DefaultColor
	}
	bestDist := -1
	iA, iB := 0, 0
	for i := range n {
		for j := i + 1; j < n; j++ {
			if d := rgbDistSq(samples[i], samples[j]); d > bestDist {
				bestDist = d
				iA, iB = i, j
			}
		}
	}
	if bestDist <= 6 {
		if bestDist <= 0 {
			c := RGB(samples[0][0], samples[0][1], samples[0][2])
			return 0, c, c
		}
		c := meanSamples(samples)
		return 0, c, c
	}

	cA := samples[iA]
	cB := samples[iB]
	var sumAR, sumAG, sumAB, cntA uint32
	var sumBR, sumBG, sumBB, cntB uint32
	for i, s := range samples {
		if rgbDistSq(s, cB) < rgbDistSq(s, cA) {
			mask |= 1 << uint(i)
			sumBR += uint32(s[0])
			sumBG += uint32(s[1])
			sumBB += uint32(s[2])
			cntB++
		} else {
			sumAR += uint32(s[0])
			sumAG += uint32(s[1])
			sumAB += uint32(s[2])
			cntA++
		}
	}
	if cntA == 0 {
		c := RGB(uint8(sumBR/cntB), uint8(sumBG/cntB), uint8(sumBB/cntB))
		return (1 << uint(n)) - 1, c, c
	}
	if cntB == 0 {
		c := RGB(uint8(sumAR/cntA), uint8(sumAG/cntA), uint8(sumAB/cntA))
		return 0, c, c
	}
	bg = RGB(uint8((sumAR+cntA/2)/cntA), uint8((sumAG+cntA/2)/cntA), uint8((sumAB+cntA/2)/cntA))
	fg = RGB(uint8((sumBR+cntB/2)/cntB), uint8((sumBG+cntB/2)/cntB), uint8((sumBB+cntB/2)/cntB))
	return mask, fg, bg
}

func subpixelColors(samples [][3]uint8, clearMask uint8, cellBG Color) (mask uint8, fg, bg Color) {
	mask, fg, bg = partitionTwoColors(samples)
	all := uint8(1)<<uint(len(samples)) - 1
	switch background := ^mask & all; {
	case clearMask == 0:
	case fg == bg:
		mask, bg = all&^clearMask, cellBG
	case background&^clearMask == 0:
		bg = cellBG
	case mask&^clearMask == 0:
		mask, fg, bg = background, bg, cellBG
	}
	return mask, fg, bg
}

func rgbDistSq(a, b [3]uint8) int {
	dr := int(a[0]) - int(b[0])
	dg := int(a[1]) - int(b[1])
	db := int(a[2]) - int(b[2])
	return dr*dr + dg*dg + db*db
}
