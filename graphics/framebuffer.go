package graphics

import (
	"image"
	"image/draw"

	"github.com/lotekrelay/matrix/internal/raster"
	"github.com/lotekrelay/matrix/style"
)

// Framebuffer is an image to draw on.
type Framebuffer struct {
	image.NRGBA
}

var _ draw.Image = (*Framebuffer)(nil)

// NewFramebuffer returns a transparent framebuffer of w by h pixels.
func NewFramebuffer(w, h int) *Framebuffer {
	fb := new(Framebuffer)
	fb.Resize(w, h)
	return fb
}

// FromImage returns a copy of img.
func FromImage(img image.Image) *Framebuffer {
	if src, ok := img.(*Framebuffer); ok {
		img = &src.NRGBA
	}
	fb := new(Framebuffer)
	raster.Copy(&fb.NRGBA, img)
	return fb
}

// Resize makes fb w by h pixels and transparent.
func (fb *Framebuffer) Resize(w, h int) {
	raster.Resize(&fb.NRGBA, w, h)
}

// Clear sets every pixel to c.
func (fb *Framebuffer) Clear(c style.Color) {
	raster.Clear(&fb.NRGBA, c)
}

// Blend lays c over the pixel at (x, y). Set replaces it.
func (fb *Framebuffer) Blend(x, y int, c style.Color) {
	raster.Blend(&fb.NRGBA, x, y, c)
}

// Fill lays c over the inside of shape.
func (fb *Framebuffer) Fill(shape Shape, c style.Color) {
	raster.Fill(&fb.NRGBA, shape.s, c)
}

// Stroke lays c over the outline of shape, width pixels wide.
func (fb *Framebuffer) Stroke(shape Shape, width float64, c style.Color) {
	raster.Stroke(&fb.NRGBA, shape.s, width, c)
}

// DrawImage lays img over fb, scaled to its size.
func (fb *Framebuffer) DrawImage(img image.Image, fit Fit) {
	if src, ok := img.(*Framebuffer); ok {
		img = &src.NRGBA
	}
	raster.DrawImage(&fb.NRGBA, img, raster.Fit(fit))
}

// Vec is a point in pixels, which may lie between them.
type Vec struct {
	X float64
	Y float64
}

// Shape is an outline for [Framebuffer.Fill] and [Framebuffer.Stroke]. Edges are smoothed where they cross a pixel.
type Shape struct {
	s raster.Shape
}

// Line returns the line from a to b.
func Line(a, b Vec) Shape {
	return Shape{raster.Line(raster.Vec(a), raster.Vec(b))}
}

// Rect returns the rectangle with the corners a and b.
func Rect(a, b Vec) Shape {
	return Shape{raster.Rect(raster.Vec(a), raster.Vec(b))}
}

// Circle returns the circle around center.
func Circle(center Vec, radius float64) Shape {
	return Shape{raster.Circle(raster.Vec(center), radius)}
}

// Polygon returns the closed shape with the given corners.
func Polygon(corners ...Vec) Shape {
	return Shape{raster.Polygon(corners)}
}

// Fit is how an image fills a space of another shape.
type Fit uint8

// Ways to fit an image.
const (
	FitContain Fit = iota // All of it shows, with space left over on two sides.
	FitCover              // It fills the space, cut off on two sides.
	FitFill               // It fills the space, stretched.
)

// CellSize returns the most cells within room that show an image of the given size in pixels undistorted, for cells of
// cell pixels.
func CellSize(size, cell image.Point, room style.Size) style.Size {
	return raster.CellSize(size, cell, room)
}

// Detail is what Text Mode favors when it has to show pixels with characters. Pixel Mode shows them as they are.
type Detail uint8

// Kinds of detail, from the truest color to the finest shape.
const (
	DetailAuto     Detail = iota // Whatever suits the component and the terminal.
	DetailColor                  // Every color, in coarse shapes. For photos and gradients.
	DetailBalanced               // Two colors per cell, in finer shapes.
	DetailShape                  // One color per cell, in the finest shapes. For lines and plots.
	DetailASCII                  // Plain letters by brightness. For fonts with nothing else.
)
