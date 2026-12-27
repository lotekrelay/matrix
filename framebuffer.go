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
	"sync"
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
	fb.Pix[0], fb.Pix[1], fb.Pix[2], fb.Pix[3] = c.R, c.G, c.B, c.A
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
	blendStraightOver(fb.Pix, (y*fb.Width+x)*4, c.R, c.G, c.B, c.A)
}

// FillRect fills an axis-aligned pixel rectangle (x, y, w, h) with c.
func (fb *Framebuffer) FillRect(x, y, w, h int, c Color) {
	if !fb.valid() || c.A == 0 {
		return
	}
	x0, x1 := clipSpan(x, w, fb.Width)
	y0, y1 := clipSpan(y, h, fb.Height)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	if c.A == 255 {
		rowBytes := (x1 - x0) * 4
		stride := fb.Width * 4
		firstOff := y0*stride + x0*4
		firstRow := fb.Pix[firstOff : firstOff+rowBytes]
		firstRow[0], firstRow[1], firstRow[2], firstRow[3] = c.R, c.G, c.B, 255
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

// clipSpan is the part of the n pixels from start on that lies in [0, limit). It is empty if from >= to.
func clipSpan(start, n, limit int) (from, to int) {
	if n <= 0 {
		return 0, 0
	}
	if start <= limit-n {
		limit = start + n
	}
	return max(0, start), limit
}

// StrokeRect outlines a 1-pixel rectangle border at (x, y, w, h) in c.
func (fb *Framebuffer) StrokeRect(x, y, w, h int, c Color) {
	if w <= 0 || h <= 0 || !c.IsSet() {
		return
	}
	fb.FillRect(x, y, w, 1, c)
	if h > 1 {
		fb.FillRect(x, y+h-1, w, 1, c)
	}
	fb.FillRect(x, y+1, 1, h-2, c)
	if w > 1 {
		fb.FillRect(x+w-1, y+1, 1, h-2, c)
	}
}

// DrawLine draws an integer Bresenham line from (x0, y0) to (x1, y1).
func (fb *Framebuffer) DrawLine(x0, y0, x1, y1 int, c Color) {
	if !fb.valid() || !c.IsSet() {
		return
	}
	distance := func(p, q int) uint64 { return uint64(max(p, q)) - uint64(min(p, q)) }
	// a runs along the axis on which the line is longer, b across it.
	a0, a1, b0, b1, limit := x0, x1, y0, y1, fb.Width
	steep := distance(y0, y1) > distance(x0, x1)
	if steep {
		a0, a1, b0, b1, limit = y0, y1, x0, x1, fb.Height
	}
	if max(a0, a1) < 0 || min(a0, a1) >= limit {
		return
	}
	along, across := distance(a0, a1), distance(b0, b1)
	a, end := clamp(a0, 0, limit-1), clamp(a1, 0, limit-1)
	// At a, the line is steps + rem/along pixels away from b0.
	var steps, rem uint64
	if along > 0 {
		hi, lo := bits.Mul64(distance(a0, a), across)
		steps, rem = bits.Div64(hi, lo, along)
	}
	for {
		off := int(steps)
		if rem > along-rem {
			off++
		}
		if b1 < b0 {
			off = -off
		}
		if steep {
			fb.SetPixel(b0+off, a, c)
		} else {
			fb.SetPixel(a, b0+off, c)
		}
		if a == end {
			return
		}
		if a0 < a1 {
			a++
		} else {
			a--
		}
		if rem >= along-across {
			rem -= along - across
			steps++
		} else {
			rem += across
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
	baseA := float64(c.A)
	plot := func(x, y int, cov float64) {
		if cov <= 0 {
			return
		}
		if a := uint8(math.Round(baseA * min(1, cov))); a > 0 {
			fb.SetPixel(x, y, RGBA(c.R, c.G, c.B, a))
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
	// The four points that quarter turns make of (dx, dy).
	turns := func(dx, dy int) {
		fb.SetPixel(cx+dx, cy+dy, c)
		fb.SetPixel(cx-dy, cy+dx, c)
		fb.SetPixel(cx-dx, cy-dy, c)
		fb.SetPixel(cx+dy, cy-dx, c)
	}
	x, y := r, 0
	err := 1 - r
	for x >= y {
		turns(x, y)
		if y > 0 && x > y { // Otherwise (y, x) is one of the same four.
			turns(y, x)
		}
		y++
		if err < 0 {
			err += 2*y + 1
		} else {
			x--
			err += 2*(y-x) + 1
		}
	}
}

// FillCircle draws a filled circle with smooth edges, centered at (cx, cy). Like the outline of
// [Framebuffer.DrawCircle] it reaches r pixels from the center pixel to each side.
func (fb *Framebuffer) FillCircle(cx, cy, r int, c Color) {
	if r < 0 || !fb.valid() || !c.IsSet() {
		return
	}
	fb.fillCircle(float64(cx)+0.5, float64(cy)+0.5, float64(r)+0.5, c)
}

func (fb *Framebuffer) fillCircle(cx, cy, rad float64, c Color) {
	x0, x1 := int(max(0, cx-rad-1)), int(min(float64(fb.Width), cx+rad+2))
	y0, y1 := int(max(0, cy-rad-1)), int(min(float64(fb.Height), cy+rad+2))
	fillShape(fb, x0, y0, x1-x0, y1-y0, c, func(px, py float64) float64 { return math.Sqrt((px-cx)*(px-cx)+(py-cy)*(py-cy)) - rad })
}

// FillTriangle rasterizes a filled triangle with vertices (x0, y0), (x1, y1), and (x2, y2).
func (fb *Framebuffer) FillTriangle(x0, y0, x1, y1, x2, y2 int, c Color) {
	fb.FillPolygon([][2]int{{x0, y0}, {x1, y1}, {x2, y2}}, c)
}

// FillPolygon rasterizes a filled simple polygon using scanline even-odd fill. It fills the pixels whose
// centers are inside, so polygons that share an edge neither overlap nor leave a gap there.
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
			// From top to bottom, so that a shared edge is the same for both its polygons.
			p, q := pts[i], pts[j]
			if p[1] > q[1] {
				p, q = q, p
			}
			px, py, qx, qy := float64(p[0]), float64(p[1]), float64(q[0]), float64(q[1])
			if py <= fy && qy > fy {
				ix := px + (fy-py)*(qx-px)/(qy-py)
				xs = append(xs, int(math.Ceil(min(max(ix-0.5, 0), float64(fb.Width)))))
			}
			j = i
		}
		slices.Sort(xs)
		for i := 0; i+1 < len(xs); i += 2 {
			fb.FillRect(xs[i], y, xs[i+1]-xs[i], 1, c)
		}
	}
}

// SubImage returns a copied sub-rectangle of fb clamped to bounds.
func (fb *Framebuffer) SubImage(x, y, w, h int) *Framebuffer {
	if !fb.valid() {
		return NewFramebuffer(0, 0)
	}
	x0, x1 := clipSpan(x, w, fb.Width)
	y0, y1 := clipSpan(y, h, fb.Height)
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

// ScaleTo returns fb scaled to dstW x dstH. An axis that shrinks averages the area each new pixel covers,
// one that grows interpolates linearly.
func (fb *Framebuffer) ScaleTo(dstW, dstH int) *Framebuffer {
	out := NewFramebuffer(dstW, dstH)
	fb.ScaleInto(out, dstW, dstH)
	return out
}

// ScaleInto is [Framebuffer.ScaleTo] into dst, reusing dst's backing slice across frames.
func (fb *Framebuffer) ScaleInto(dst *Framebuffer, dstW, dstH int) {
	if dst == nil {
		return
	}
	if dst == fb {
		fb = &Framebuffer{Width: fb.Width, Height: fb.Height, Pix: slices.Clone(fb.Pix)}
	}
	dst.Resize(dstW, dstH)
	if !fb.valid() || !dst.valid() {
		return
	}
	if dstW == fb.Width && dstH == fb.Height {
		copy(dst.Pix, fb.Pix)
		return
	}
	s := scalers.Get().(*scaler)
	defer scalers.Put(s)
	s.scale(dst, fb, pixelRect{W: fb.Width, H: fb.Height}, dstW, dstH, pixelRect{W: dstW, H: dstH})
}

// scaler holds the scratch space of one scaling operation.
type scaler struct {
	out   Framebuffer // For callers that need the result only for a moment.
	cols  []scaleSpan
	lines [2][]uint64 // The last source rows, scaled horizontally.
	sum   []uint64
}

var scalers = sync.Pool{New: func() any { return new(scaler) }}

// scaleSpan is the source pixels [first, last] that one scaled pixel is made of on one axis, and the
// weights of the first, of the last, and of each between them.
type scaleSpan struct {
	first, last     int
	head, tail, mid uint64
}

// scaleSpanAt returns the span of pixel i of an axis that is scaled from n to m pixels. The weights of
// a span add up to n if the axis shrinks, else to 2m.
func scaleSpanAt(i, n, m int) scaleSpan {
	at, n64, m64 := int64(i), int64(n), int64(m)
	if n >= m {
		from, to := at*n64, (at+1)*n64 // In units of 1/m source pixels.
		first, last := from/m64, (to-1)/m64
		if first == last {
			return scaleSpan{first: int(first), last: int(first), head: uint64(n)}
		}
		return scaleSpan{int(first), int(last), uint64((first+1)*m64 - from), uint64(to - last*m64), uint64(m)}
	}
	unit := 2 * m64
	center := max(0, (2*at+1)*n64-m64) // Relative to the center of source pixel 0.
	first, tail := center/unit, center%unit
	if first >= n64-1 {
		return scaleSpan{first: n - 1, last: n - 1, head: uint64(unit)}
	}
	return scaleSpan{first: int(first), last: int(first) + 1, head: uint64(unit - tail), tail: uint64(tail)}
}

// scale scales the rectangle src of fb to w x h pixels and draws the part win of the result into dst,
// which takes the size of win.
func (s *scaler) scale(dst, fb *Framebuffer, src pixelRect, w, h int, win pixelRect) {
	dst.Resize(win.W, win.H)
	s.cols = s.cols[:0]
	for x := range win.W {
		s.cols = append(s.cols, scaleSpanAt(win.X+x, src.W, w))
	}
	n := win.W * 4
	s.sum = slices.Grow(s.sum[:0], n)[:n]
	for i := range s.lines {
		s.lines[i] = slices.Grow(s.lines[i][:0], n)[:n]
	}
	held := [2]int{-1, -1}
	total := uint64(1) // The weight of all source pixels of one scaled pixel.
	for _, axis := range [2][2]int{{src.W, w}, {src.H, h}} {
		if axis[0] >= axis[1] {
			total *= uint64(axis[0])
		} else {
			total *= 2 * uint64(axis[1])
		}
	}
	for y := range win.H {
		clear(s.sum)
		span := scaleSpanAt(win.Y+y, src.H, h)
		for sy := span.first; sy <= span.last; sy++ {
			line := s.lines[sy&1]
			if held[sy&1] != sy {
				held[sy&1] = sy
				off := ((src.Y+sy)*fb.Width + src.X) * 4
				s.scaleLine(line, fb.Pix[off:off+src.W*4])
			}
			weight := span.mid
			switch sy {
			case span.first:
				weight = span.head
			case span.last:
				weight = span.tail
			}
			for i, v := range line {
				s.sum[i] += v * weight
			}
		}
		for off := y * n; off < (y+1)*n; off += 4 {
			sum, px := s.sum[off-y*n:][:4:4], dst.Pix[off:][:4:4]
			if a := (sum[3] + total/2) / total; a > 0 {
				px[0] = uint8((sum[0] + sum[3]/2) / sum[3])
				px[1] = uint8((sum[1] + sum[3]/2) / sum[3])
				px[2] = uint8((sum[2] + sum[3]/2) / sum[3])
				px[3] = uint8(a)
			}
		}
	}
}

// scaleLine sums the premultiplied pixels of a source row for each scaled column.
func (s *scaler) scaleLine(line []uint64, row []byte) {
	for i, span := range s.cols {
		p := row[span.first*4 : span.last*4+4]
		a := uint64(p[3]) * span.head
		r, g, b := uint64(p[0])*a, uint64(p[1])*a, uint64(p[2])*a
		if len(p) > 4 {
			q := p[len(p)-4:]
			w := uint64(q[3]) * span.tail
			r, g, b, a = r+uint64(q[0])*w, g+uint64(q[1])*w, b+uint64(q[2])*w, a+w
			var mr, mg, mb, ma uint64
			for p = p[4 : len(p)-4]; len(p) >= 4; p = p[4:] {
				w := uint64(p[3])
				mr, mg, mb, ma = mr+uint64(p[0])*w, mg+uint64(p[1])*w, mb+uint64(p[2])*w, ma+w
			}
			r, g, b, a = r+mr*span.mid, g+mg*span.mid, b+mb*span.mid, a+ma*span.mid
		}
		out := line[i*4:][:4:4]
		out[0], out[1], out[2], out[3] = r, g, b, a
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
	id       uint32 // base unless another placement has that, see [Buffer.settleImages].
	base     uint32 // Tells what was painted where, whatever else is on the screen.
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
	x0 := clamp(src.X+(sub.X-full.X)*src.W/full.W, src.X, src.X+src.W)
	x1 := clamp(src.X+(sub.X+sub.W-full.X)*src.W/full.W, x0, src.X+src.W)
	y0 := clamp(src.Y+(sub.Y-full.Y)*src.H/full.H, src.Y, src.Y+src.H)
	y1 := clamp(src.Y+(sub.Y+sub.H-full.Y)*src.H/full.H, y0, src.Y+src.H)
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
	pix[off] = over8(r, pix[off], a)
	pix[off+1] = over8(g, pix[off+1], a)
	pix[off+2] = over8(b, pix[off+2], a)
	pix[off+3] = 255
}

func blendStraightOver(pix []byte, off int, sr, sg, sb, sa uint8) {
	d := pix[off : off+4 : off+4]
	d[0], d[1], d[2], d[3] = overStraight(sr, sg, sb, sa, d[0], d[1], d[2], d[3])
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

// subcells are the pixels of one cell, row by row.
type subcells struct {
	rgb   [8][3]uint8
	alpha [8]uint8
}

// over is pixel i on a cell with the background under.
func (px *subcells) over(i int, under, backdrop *Color) Color {
	c := RGBA(px.rgb[i][0], px.rgb[i][1], px.rgb[i][2], px.alpha[i])
	if c.A == 255 {
		return c
	}
	return c.blendOverToCell(under, backdrop)
}

// forEachSubcell calls draw with the subW x subH pixels of each visible cell of rect that shows any of
// fb, which it scales to fill rect.
func (b *Buffer) forEachSubcell(rect Rect, fb *Framebuffer, subW, subH int, draw func(cx, cy int, px *subcells)) {
	vis := rect.Intersect(b.clip)
	if !fb.valid() || vis.Empty() {
		return
	}
	w, h := rect.W*subW, rect.H*subH
	win := pixelRect{X: (vis.X - rect.X) * subW, Y: (vis.Y - rect.Y) * subH, W: vis.W * subW, H: vis.H * subH}
	if fb.Width != w || fb.Height != h {
		s := scalers.Get().(*scaler)
		defer scalers.Put(s)
		s.scale(&s.out, fb, pixelRect{W: fb.Width, H: fb.Height}, w, h, win)
		fb, win.X, win.Y = &s.out, 0, 0
	}
	px := &b.subcells
	for cy := range vis.H {
		for cx := range vis.W {
			i, seen := 0, uint8(0)
			for row := range subH {
				off := ((win.Y+cy*subH+row)*fb.Width + win.X + cx*subW) * 4
				for p := fb.Pix[off : off+subW*4]; len(p) >= 4; p = p[4:] {
					px.rgb[i], px.alpha[i] = [3]uint8{p[0], p[1], p[2]}, p[3]
					seen |= p[3]
					i++
				}
			}
			if seen != 0 {
				draw(vis.X+cx, vis.Y+cy, px)
			}
		}
	}
}

// writeBlitCell is setRune for colors that went through [Color.toCellColor], as those of pixels and cells have.
func (b *Buffer) writeBlitCell(cx, cy int, ch rune, fg, bg Color) {
	dst := &b.Cells[cy*b.Width+cx]
	if dst.Width != 1 || !fg.IsOpaque() || (bg.IsSet() && !bg.IsOpaque()) {
		b.setRune(cx, cy, ch, fg, bg)
		return
	}
	if !bg.IsSet() {
		bg = dst.BG
	}
	*dst = Cell{Rune: ch, Width: 1, FG: fg, BG: bg}
	b.dirtyRows[cy] = true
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

// keyedColors fits the two colors of a cell to a color-keyed glyph cache. It returns the same color twice
// when the cell should be drawn with one, and leaves any but opaque RGB colors alone.
func keyedColors(a, c Color) (Color, Color) {
	if a.kind != colorRGB || c.kind != colorRGB || a.A != 255 || c.A != 255 {
		return a, c
	}
	pair := [2][3]uint8{{a.R, a.G, a.B}, {c.R, c.G, c.B}}
	if rgbDistSq(pair[0], pair[1]) > keyedMergeDistSq {
		if qa, qc := keyedColor(a), keyedColor(c); qa != qc {
			return qa, qc
		}
	}
	m := meanSamples(pair[:])
	return m, m
}

func (b *Buffer) blitHalfBlock(rect Rect, fb *Framebuffer) {
	backdrop, keyed := b.Caps.defaultBackdrop(), b.Caps.ColorKeyedGlyphs
	b.forEachSubcell(rect, fb, 1, 2, func(cx, cy int, px *subcells) {
		under := b.Cells[cy*b.Width+cx].BG
		top, bot := px.over(0, &under, &backdrop), px.over(1, &under, &backdrop)
		switch {
		case px.alpha[0] == 0:
			if keyed {
				bot = keyedColor(bot)
			}
			b.writeBlitCell(cx, cy, '▄', bot, under)
			return
		case px.alpha[1] == 0:
			if keyed {
				top = keyedColor(top)
			}
			b.writeBlitCell(cx, cy, '▀', top, under)
			return
		case keyed:
			top, bot = keyedColors(top, bot)
		}
		if top == bot {
			b.writeBlitCell(cx, cy, ' ', top, top)
		} else {
			b.writeBlitCell(cx, cy, '▀', top, bot)
		}
	})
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

// blitMosaic draws 2 x subH pixels per cell in the two colors that suit them best. glyph gives the
// character for the pixels in the first color.
func (b *Buffer) blitMosaic(rect Rect, fb *Framebuffer, subH int, glyph func(uint8) rune) {
	backdrop, keyed := b.Caps.defaultBackdrop(), b.Caps.ColorKeyedGlyphs
	b.forEachSubcell(rect, fb, 2, subH, func(cx, cy int, px *subcells) {
		under := b.Cells[cy*b.Width+cx].BG
		samples := px.rgb[:2*subH]
		opaque, clearMask := true, uint8(0)
		for i := range samples {
			if px.alpha[i] == 255 {
				continue
			}
			opaque = false
			if px.alpha[i] == 0 {
				clearMask |= 1 << uint(i)
			}
			c := concreteRGB(px.over(i, &under, &backdrop), backdrop)
			samples[i] = [3]uint8{c.R, c.G, c.B}
		}
		var mask uint8
		var fg, bg Color
		if opaque {
			mask, fg, bg = partitionTwoColors(samples, keyed)
		} else if mask, fg, bg = subpixelColors(samples, clearMask, under); keyed {
			// The background can be the cell's own, which has to stay as it is.
			if fg = keyedColor(fg); bg != under {
				bg = keyedColor(bg)
			}
		}
		switch r := glyph(mask); r {
		case ' ':
			b.writeBlitCell(cx, cy, ' ', bg, bg)
		case '█':
			b.writeBlitCell(cx, cy, ' ', fg, fg)
		default:
			b.writeBlitCell(cx, cy, r, fg, bg)
		}
	})
}

var brailleBit = [4][2]uint8{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

// brailleRune is the pattern with a dot for each pixel in mask, which counts them row by row.
func brailleRune(mask uint8) rune {
	r := rune(0x2800)
	for i := range 8 {
		if mask>>i&1 != 0 {
			r |= rune(brailleBit[i/2][i%2])
		}
	}
	return r
}

func (b *Buffer) blitBraille(rect Rect, fb *Framebuffer) {
	keyed := b.Caps.ColorKeyedGlyphs
	b.forEachSubcell(rect, fb, 2, 4, func(cx, cy int, px *subcells) {
		under := b.Cells[cy*b.Width+cx].BG
		unset := !under.IsSet() || under.IsDefault()
		if unset && px.alpha == [8]uint8{255, 255, 255, 255, 255, 255, 255, 255} {
			// Over the terminal's own background every opaque pixel differs
			// from it, so lighting them all would lose the shape. Split the
			// cell into its two colors instead: dots for the smaller group.
			mask, fg, bg := partitionTwoColors(px.rgb[:], keyed)
			if fg == bg {
				b.writeBlitCell(cx, cy, ' ', bg, bg)
				return
			}
			if bits.OnesCount8(mask) > 4 {
				mask, fg, bg = ^mask, bg, fg
			}
			b.writeBlitCell(cx, cy, brailleRune(mask), fg, bg)
			return
		}
		var mask uint8
		lit := px.rgb[:0]
		for i, c := range px.rgb {
			if px.alpha[i] >= 64 && (unset || rgbDistSq(c, [3]uint8{under.R, under.G, under.B}) >= 400) {
				mask |= 1 << uint(i)
				lit = append(lit, c)
			}
		}
		if mask == 0 {
			return
		}
		ink := meanSamples(lit)
		if keyed {
			ink = keyedColor(ink)
		}
		b.writeBlitCell(cx, cy, brailleRune(mask), ink, NoColor)
	})
}

const asciiRamp = " .:-=+*#%@"

func (b *Buffer) blitASCII(rect Rect, fb *Framebuffer) {
	backdrop, keyed := b.Caps.defaultBackdrop(), b.Caps.ColorKeyedGlyphs
	b.forEachSubcell(rect, fb, 1, 1, func(cx, cy int, px *subcells) {
		if px.alpha[0] < 64 {
			return
		}
		c := px.over(0, &b.Cells[cy*b.Width+cx].BG, &backdrop)
		if keyed {
			c = keyedColor(c)
		}
		lum := (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000
		b.writeBlitCell(cx, cy, rune(asciiRamp[lum*(len(asciiRamp)-1)/255]), c, NoColor)
	})
}

// partitionTwoColors sorts samples into those nearer to one and to the other of the two that differ most.
// mask holds the latter, whose mean is fg. The mask is empty and both colors are the mean of all if the
// samples hardly differ, or if the cell should have one color for a color-keyed glyph cache.
func partitionTwoColors(samples [][3]uint8, keyed bool) (mask uint8, fg, bg Color) {
	bestDist := -1
	var a, c [3]uint8
	for i := range samples {
		for j := i + 1; j < len(samples); j++ {
			if d := rgbDistSq(samples[i], samples[j]); d > bestDist {
				bestDist, a, c = d, samples[i], samples[j]
			}
		}
	}
	if bestDist > 6 {
		var sum [2][3]uint32
		var count [2]uint32
		for i, s := range samples {
			group := 0
			if rgbDistSq(s, c) < rgbDistSq(s, a) {
				group = 1
				mask |= 1 << uint(i)
			}
			for ch := range s {
				sum[group][ch] += uint32(s[ch])
			}
			count[group]++
		}
		mean := func(g int) Color {
			n := count[g]
			return RGB(uint8((sum[g][0]+n/2)/n), uint8((sum[g][1]+n/2)/n), uint8((sum[g][2]+n/2)/n))
		}
		if fg, bg = mean(1), mean(0); keyed {
			fg, bg = keyedColors(fg, bg)
		}
		if fg != bg {
			return mask, fg, bg
		}
	}
	m := meanSamples(samples)
	return 0, m, m
}

func subpixelColors(samples [][3]uint8, clearMask uint8, cellBG Color) (mask uint8, fg, bg Color) {
	mask, fg, bg = partitionTwoColors(samples, false)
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
