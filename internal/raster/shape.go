package raster

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/lotekrelay/matrix/style"
)

// Vec is a point in pixels, which may lie between them. Whole numbers are the corners of pixels.
type Vec struct {
	X float64
	Y float64
}

// Shape is an outline to [Fill] or [Stroke].
type Shape struct {
	kind    shapeKind
	a, b    Vec // The ends of a line, two corners of a rectangle, or the center of a circle in a.
	radius  float64
	corners []Vec
}

type shapeKind uint8

const (
	shapeLine shapeKind = iota + 1
	shapeRect
	shapeCircle
	shapePolygon
)

// Line returns the line from a to b.
func Line(a, b Vec) Shape {
	return Shape{kind: shapeLine, a: a, b: b}
}

// Rect returns the rectangle with the corners a and b.
func Rect(a, b Vec) Shape {
	return Shape{kind: shapeRect, a: a, b: b}
}

// Circle returns the circle around center.
func Circle(center Vec, radius float64) Shape {
	return Shape{kind: shapeCircle, a: center, radius: radius}
}

// Polygon returns the closed shape with the given corners.
func Polygon[V ~struct {
	X float64
	Y float64
}](corners []V) Shape {
	s := Shape{kind: shapePolygon, corners: slices.Grow([]Vec(nil), len(corners))}
	for _, v := range corners {
		s.corners = append(s.corners, Vec(v))
	}
	return s
}

// Fill lays c over the inside of shape. A line has none, and what a polygon encloses twice is outside of it.
func Fill(fb *image.NRGBA, shape Shape, c style.Color) {
	px := channels(c)
	if px.A == 0 || !shape.sane() {
		return
	}
	switch shape.kind {
	case shapeRect:
		fillRect(fb, shape.a, shape.b, px)
	case shapeCircle:
		if shape.radius <= 0 {
			return
		}
		r := beginRaster(fb.Rect, shape.radius, shape.a)
		defer r.release()
		r.circle(shape.a, shape.radius, 1)
		r.paint(fb, px, false)
	case shapePolygon:
		if len(shape.corners) < 3 {
			return
		}
		r := beginRaster(fb.Rect, 0, shape.corners...)
		defer r.release()
		r.ring(shape.corners, 1)
		r.paint(fb, px, true)
	}
}

// Stroke lays c over the outline of shape, width pixels wide. Lines have round ends.
func Stroke(fb *image.NRGBA, shape Shape, width float64, c style.Color) {
	px := channels(c)
	if px.A == 0 || !(width > 0) || !shape.sane() {
		return
	}
	half := min(width, maxCoordinate) / 2
	switch shape.kind {
	case shapeLine:
		strokeLine(fb, shape.a, shape.b, half, px)
	case shapeRect:
		r := beginRaster(fb.Rect, half, shape.a, shape.b)
		defer r.release()
		r.rect(shape.a, shape.b, half, 1)
		if min(math.Abs(shape.b.X-shape.a.X), math.Abs(shape.b.Y-shape.a.Y)) > 2*half {
			r.rect(shape.a, shape.b, -half, -1)
		}
		r.paint(fb, px, false)
	case shapeCircle:
		if shape.radius < 0 {
			return
		}
		r := beginRaster(fb.Rect, shape.radius+half, shape.a)
		defer r.release()
		r.circle(shape.a, shape.radius+half, 1)
		if shape.radius > half {
			r.circle(shape.a, shape.radius-half, -1)
		}
		r.paint(fb, px, false)
	case shapePolygon:
		corners := distinct(shape.corners)
		switch len(corners) {
		case 0:
		case 1, 2:
			strokeLine(fb, corners[0], corners[len(corners)-1], half, px)
		default:
			r := beginRaster(fb.Rect, half*miterLimit, corners...)
			defer r.release()
			r.outline(corners, half)
			r.paint(fb, px, false)
		}
	}
}

// sane reports whether the coordinates of s are numbers in the range that can be drawn.
func (s *Shape) sane() bool {
	for _, v := range [...]float64{s.a.X, s.a.Y, s.b.X, s.b.Y, s.radius} {
		if !(math.Abs(v) <= maxCoordinate) {
			return false
		}
	}
	for _, v := range s.corners {
		if !(math.Abs(v.X) <= maxCoordinate && math.Abs(v.Y) <= maxCoordinate) {
			return false
		}
	}
	return true
}

// distinct returns corners without those that repeat the one before them.
func distinct(corners []Vec) []Vec {
	out := make([]Vec, 0, len(corners))
	for _, v := range corners {
		if len(out) == 0 || v != out[len(out)-1] {
			out = append(out, v)
		}
	}
	for len(out) > 1 && out[0] == out[len(out)-1] {
		out = out[:len(out)-1]
	}
	return out
}

// fillRect lays c over the rectangle with the corners a and b.
func fillRect(fb *image.NRGBA, a, b Vec, c color.NRGBA) {
	lo := Vec{max(min(a.X, b.X), float64(fb.Rect.Min.X)), max(min(a.Y, b.Y), float64(fb.Rect.Min.Y))}
	hi := Vec{min(max(a.X, b.X), float64(fb.Rect.Max.X)), min(max(a.Y, b.Y), float64(fb.Rect.Max.Y))}
	if lo.X >= hi.X || lo.Y >= hi.Y {
		return
	}
	x0, x1 := int(math.Floor(lo.X)), int(math.Ceil(hi.X))
	// The columns that are covered all the way are those from in0 to in1. There are none of them if in0 >= in1.
	in0, in1 := int(math.Ceil(lo.X)), int(math.Floor(hi.X))
	for y := int(math.Floor(lo.Y)); float64(y) < hi.Y; y++ {
		tall := min(hi.Y, float64(y+1)) - max(lo.Y, float64(y))
		row := run(fb, x0, x1, y)
		if in0 > in1 { // Both sides are in the same column.
			over(row, faded(c, tall*(hi.X-lo.X)))
			continue
		}
		if x0 < in0 {
			over(row, faded(c, tall*(float64(in0)-lo.X)))
		}
		if in1 < x1 {
			over(row[(in1-x0)*4:], faded(c, tall*(hi.X-float64(in1))))
		}
		overRun(row[(in0-x0)*4:(in1-x0)*4], faded(c, tall))
	}
}

// strokeLine lays c over the line from a to b with round ends, half a pixel width to each side of it.
func strokeLine(fb *image.NRGBA, a, b Vec, half float64, c color.NRGBA) {
	r := beginRaster(fb.Rect, half, a, b)
	defer r.release()
	if a == b {
		r.circle(a, half, 1)
	} else {
		r.capsule(a, b, half)
	}
	r.paint(fb, c, false)
}

// faded returns c with the alpha of a pixel that it covers a share of.
func faded(c color.NRGBA, share float64) color.NRGBA {
	c.A = uint8(float64(c.A)*min(share, 1) + 0.5)
	return c
}
