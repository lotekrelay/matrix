package graphics

import (
	"image"
	"image/draw"

	"github.com/lotekrelay/matrix/internal/raster"
	"github.com/lotekrelay/matrix/style"
)

// Framebuffer is a pixel drawing surface backed by [image.NRGBA].
type Framebuffer struct {
	image.NRGBA
}

var _ draw.Image = (*Framebuffer)(nil)

// NewFramebuffer allocates a transparent w-by-h [Framebuffer].
func NewFramebuffer(w, h int) *Framebuffer {
	fb := new(Framebuffer)
	fb.Resize(w, h)
	return fb
}

// FromImage returns a new [Framebuffer] copied from img.
func FromImage(img image.Image) *Framebuffer {
	if src, ok := img.(*Framebuffer); ok {
		img = &src.NRGBA
	}
	fb := new(Framebuffer)
	raster.Copy(&fb.NRGBA, img)
	return fb
}

// Resize resets fb to w-by-h transparent pixels.
func (fb *Framebuffer) Resize(w, h int) {
	raster.Resize(&fb.NRGBA, w, h)
}

// Clear fills every pixel in fb with c.
func (fb *Framebuffer) Clear(c style.Color) {
	raster.Clear(&fb.NRGBA, c)
}

// Blend alpha-blends c over the pixel at (x, y). Use Set to replace the pixel
// directly.
func (fb *Framebuffer) Blend(x, y int, c style.Color) {
	raster.Blend(&fb.NRGBA, x, y, c)
}

// Fill composites c across the interior of shape.
func (fb *Framebuffer) Fill(shape Shape, c style.Color) {
	raster.Fill(&fb.NRGBA, shape.s, c)
}

// Stroke composites c along the outline of shape with the given pixel width.
func (fb *Framebuffer) Stroke(shape Shape, width float64, c style.Color) {
	raster.Stroke(&fb.NRGBA, shape.s, width, c)
}

// DrawImage scales and composites img onto fb according to fit.
func (fb *Framebuffer) DrawImage(img image.Image, fit Fit) {
	if src, ok := img.(*Framebuffer); ok {
		img = &src.NRGBA
	}
	raster.DrawImage(&fb.NRGBA, img, raster.Fit(fit))
}

// Vec is a 2D point in sub-pixel coordinates.
type Vec struct {
	X float64
	Y float64
}

// Shape represents a geometric path for [Framebuffer.Fill] and
// [Framebuffer.Stroke]. Edges are anti-aliased.
type Shape struct {
	s raster.Shape
}

// Line returns a line segment [Shape] from a to b.
func Line(a, b Vec) Shape {
	return Shape{raster.Line(raster.Vec(a), raster.Vec(b))}
}

// Rect returns an axis-aligned rectangle [Shape] defined by opposite corners a
// and b.
func Rect(a, b Vec) Shape {
	return Shape{raster.Rect(raster.Vec(a), raster.Vec(b))}
}

// Circle returns a circle [Shape] centered at center with the given radius.
func Circle(center Vec, radius float64) Shape {
	return Shape{raster.Circle(raster.Vec(center), radius)}
}

// Polygon returns a closed polygon [Shape] connecting corners in order.
func Polygon(corners ...Vec) Shape {
	return Shape{raster.Polygon(corners)}
}

// Fit controls how an image scales to fill a target rectangle with a different
// aspect ratio.
type Fit uint8

// Image scaling modes.
const (
	FitContain Fit = iota // Scale proportionally to fit entirely inside, letterboxing if needed.
	FitCover              // Scale proportionally to fill the target, cropping overflow.
	FitFill               // Stretch independently on each axis to fill the target.
)

// CellSize returns the largest cell dimensions within room that display a
// size-pixel image without aspect distortion, given cell pixel dimensions.
func CellSize(size, cell image.Point, room style.Size) style.Size {
	return raster.CellSize(size, cell, room)
}

// Detail selects the trade-off between color fidelity and geometric resolution
// when rendering pixel images in Text Mode. Pixel Mode always renders native
// pixels directly.
type Detail uint8

// Text Mode pixel rendering detail levels, ordered from highest color fidelity
// to highest spatial resolution.
const (
	DetailAuto     Detail = iota // Choose automatically for the component and terminal.
	DetailColor                  // Full color with coarse block shapes; suited for photos and gradients.
	DetailBalanced               // Two colors per cell with finer sub-cell shapes.
	DetailShape                  // One color per cell with maximum sub-cell resolution; suited for lines and plots.
	DetailASCII                  // Luminance-mapped ASCII characters for minimal fonts.
)
