package raster

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/lotekrelay/matrix/style"
)

// Vec is a 2D point in pixel coordinates, where integer values fall on pixel corners.
type Vec struct {
	X float64
	Y float64
}

// Shape describes a geometric primitive passed to [Fill] or [Stroke].
type Shape struct {
	kind    shapeKind
	a, b    Vec // Line endpoints, rectangle opposite corners, or circle center (in a).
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

// Line returns a line segment [Shape] from a to b.
func Line(a, b Vec) Shape {
	return Shape{kind: shapeLine, a: a, b: b}
}

// Rect returns an axis-aligned rectangle [Shape] with opposite corners a and b.
func Rect(a, b Vec) Shape {
	return Shape{kind: shapeRect, a: a, b: b}
}

// Circle returns a circle [Shape] with the given center and radius.
func Circle(center Vec, radius float64) Shape {
	return Shape{kind: shapeCircle, a: center, radius: radius}
}

// Polygon returns a closed polygon [Shape] with the given vertices.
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

// Fill composites c over the interior of shape. Lines have no interior, and polygons use the even-odd fill rule.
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

// Stroke composites c along the outline of shape with the given stroke width in pixels. Lines use round caps.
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

// sane reports whether all coordinates and radii of s are finite and within maxCoordinate.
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

// distinct removes consecutive duplicate vertices (including wrap-around duplicates).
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

// fillRect composites c over the axis-aligned rectangle between a and b with analytical edge anti-aliasing.
func fillRect(fb *image.NRGBA, a, b Vec, c color.NRGBA) {
	lo := Vec{max(min(a.X, b.X), float64(fb.Rect.Min.X)), max(min(a.Y, b.Y), float64(fb.Rect.Min.Y))}
	hi := Vec{min(max(a.X, b.X), float64(fb.Rect.Max.X)), min(max(a.Y, b.Y), float64(fb.Rect.Max.Y))}
	if lo.X >= hi.X || lo.Y >= hi.Y {
		return
	}
	x0, x1 := int(math.Floor(lo.X)), int(math.Ceil(hi.X))
	// Columns [in0, in1) have full horizontal coverage (empty when in0 >= in1).
	in0, in1 := int(math.Ceil(lo.X)), int(math.Floor(hi.X))
	for y := int(math.Floor(lo.Y)); float64(y) < hi.Y; y++ {
		tall := min(hi.Y, float64(y+1)) - max(lo.Y, float64(y))
		row := run(fb, x0, x1, y)
		if in0 > in1 { // Left and right edges fall inside the same pixel column.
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

// strokeLine composites a round-capped segment of half-width half from a to b.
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

// faded scales c's alpha by coverage fraction share (clamped to 1).
func faded(c color.NRGBA, share float64) color.NRGBA {
	c.A = uint8(float64(c.A)*min(share, 1) + 0.5)
	return c
}
