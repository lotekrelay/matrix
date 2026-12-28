package graphics

import (
	"image"
	"image/color"
	"io"

	"github.com/lotekrelay/matrix/style"
)

// Framebuffer is a straight-alpha RGBA pixel surface that implements [image.Image].
type Framebuffer struct {
	Width  int    // Width in pixels.
	Height int    // Height in pixels.
	Pix    []byte // Row-major straight RGBA pixels (length Width*Height*4).
}

// NewFramebuffer allocates a transparent w by h Framebuffer.
func NewFramebuffer(w, h int) *Framebuffer {
	panic("not implemented")
}

// FromImage copies img into a straight-alpha RGBA Framebuffer.
func FromImage(img image.Image) *Framebuffer {
	panic("not implemented")
}

// ColorModel returns [color.NRGBAModel].
func (fb *Framebuffer) ColorModel() color.Model {
	panic("not implemented")
}

// Bounds returns the pixel rectangle of fb.
func (fb *Framebuffer) Bounds() image.Rectangle {
	panic("not implemented")
}

// At returns the [color.NRGBA] pixel at (x, y), or zero if out of bounds.
func (fb *Framebuffer) At(x, y int) color.Color {
	panic("not implemented")
}

// Resize resizes fb to w by h pixels and clears its contents to transparent.
func (fb *Framebuffer) Resize(w, h int) {
	panic("not implemented")
}

// Clear fills every pixel with c, or clears to transparent when c is unset.
func (fb *Framebuffer) Clear(c style.Color) {
	panic("not implemented")
}

// Pixel returns the color at (x, y), or [style.NoColor] if out of bounds or transparent.
func (fb *Framebuffer) Pixel(x, y int) style.Color {
	panic("not implemented")
}

// SetRGBA overwrites the raw RGBA bytes at (x, y) without alpha blending.
func (fb *Framebuffer) SetRGBA(x, y int, r, g, b, a uint8) {
	panic("not implemented")
}

// SetPixel alpha-blends c onto (x, y) using source-over compositing.
func (fb *Framebuffer) SetPixel(x, y int, c style.Color) {
	panic("not implemented")
}

// FillRect fills the clipped rectangle (x, y, w, h) with c.
func (fb *Framebuffer) FillRect(x, y, w, h int, c style.Color) {
	panic("not implemented")
}

// StrokeRect draws a 1-pixel outline around (x, y, w, h) with c.
func (fb *Framebuffer) StrokeRect(x, y, w, h int, c style.Color) {
	panic("not implemented")
}

// DrawLine draws an integer Bresenham line from (x0, y0) to (x1, y1).
func (fb *Framebuffer) DrawLine(x0, y0, x1, y1 int, c style.Color) {
	panic("not implemented")
}

// DrawLineAA draws an anti-aliased line from (x0, y0) to (x1, y1).
func (fb *Framebuffer) DrawLineAA(x0, y0, x1, y1 float64, c style.Color) {
	panic("not implemented")
}

// DrawCircle draws a 1-pixel circle outline centered at (cx, cy) with radius r.
func (fb *Framebuffer) DrawCircle(cx, cy, r int, c style.Color) {
	panic("not implemented")
}

// FillCircle draws an anti-aliased filled circle centered at (cx, cy) with radius r.
func (fb *Framebuffer) FillCircle(cx, cy, r int, c style.Color) {
	panic("not implemented")
}

// FillTriangle rasterizes a filled triangle defined by three vertices.
func (fb *Framebuffer) FillTriangle(x0, y0, x1, y1, x2, y2 int, c style.Color) {
	panic("not implemented")
}

// FillPolygon rasterizes a filled simple polygon using scanline even-odd fill.
func (fb *Framebuffer) FillPolygon(pts [][2]int, c style.Color) {
	panic("not implemented")
}

// SubImage copies the clamped sub-rectangle (x, y, w, h) into a new Framebuffer.
func (fb *Framebuffer) SubImage(x, y, w, h int) *Framebuffer {
	panic("not implemented")
}

// BlitScaled resamples src to fill the current dimensions of fb.
func (fb *Framebuffer) BlitScaled(src *Framebuffer) {
	panic("not implemented")
}

// ScaleTo returns a new dstW by dstH Framebuffer resampled from fb.
func (fb *Framebuffer) ScaleTo(dstW, dstH int) *Framebuffer {
	panic("not implemented")
}

// ScaleInto resamples fb into dst at dstW by dstH, reusing dst's backing slice.
func (fb *Framebuffer) ScaleInto(dst *Framebuffer, dstW, dstH int) {
	panic("not implemented")
}

// EncodePNG writes fb to w as a straight-alpha PNG image.
func (fb *Framebuffer) EncodePNG(w io.Writer) error {
	panic("not implemented")
}

// ContentHash returns a 64-bit hash of the dimensions and pixel bytes of fb.
func (fb *Framebuffer) ContentHash() uint64 {
	panic("not implemented")
}
