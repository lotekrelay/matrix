package raster

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sync"

	"github.com/lotekrelay/matrix/style"
)

// Fit is how an image fills a space of another shape.
type Fit uint8

// Ways to fit an image.
const (
	FitContain Fit = iota // All of it shows, with space left over on two sides.
	FitCover              // It fills the space, cut off on two sides.
	FitFill               // It fills the space, stretched.
)

// DrawImage lays img over fb, scaled to its size.
func DrawImage(fb *image.NRGBA, img image.Image, fit Fit) {
	if img == nil || fb.Rect.Empty() {
		return
	}
	s := scalers.Get().(*scaler)
	defer scalers.Put(s)
	src := s.source(img, fb)
	if src.Rect.Empty() {
		return
	}
	size := fitted(src.Rect.Size(), fb.Rect.Size(), fit)
	at := fb.Rect.Min.Add(fb.Rect.Size().Sub(size).Div(2))
	win := image.Rectangle{Min: at, Max: at.Add(size)}.Intersect(fb.Rect)
	if size != src.Rect.Size() {
		s.draw(fb, src, size, win, win.Min.Sub(at))
		return
	}
	from := src.Rect.Min.Add(win.Min.Sub(at))
	for y := range win.Dy() {
		overRow(run(fb, win.Min.X, win.Max.X, win.Min.Y+y), src.Pix[src.PixOffset(from.X, from.Y+y):])
	}
}

// CellSize returns the most cells within room that show an image of the given size in pixels undistorted, for cells of
// cell pixels, or twice as tall as wide if that is not known.
func CellSize(size, cell image.Point, room style.Size) style.Size {
	if size.X <= 0 || size.Y <= 0 || room.W <= 0 || room.H <= 0 {
		return style.Size{}
	}
	if cell.X <= 0 || cell.Y <= 0 {
		cell = image.Pt(1, 2)
	}
	// The size of the image in cells, up to a scale.
	w, h := float64(size.X)/float64(cell.X), float64(size.Y)/float64(cell.Y)
	scale := min(float64(room.W)/w, float64(room.H)/h)
	return style.Size{W: roundWithin(w*scale, room.W), H: roundWithin(h*scale, room.H)}
}

// roundWithin returns v rounded to a whole number between 1 and limit.
func roundWithin(v float64, limit int) int {
	if v >= float64(limit) {
		return limit
	}
	return min(max(int(math.Round(v)), 1), limit)
}

// scaler holds the memory that drawing an image takes.
type scaler struct {
	copied image.NRGBA // The image to draw, where it cannot be read as it is.
	cols   []scaleSpan
	lines  [2][]uint64 // The last source rows, scaled horizontally.
	sum    []uint64
}

var scalers = sync.Pool{New: func() any { return new(scaler) }}

// source returns the pixels of img, in the memory of img if it has them in the right form and is no part of dst.
func (s *scaler) source(img image.Image, dst *image.NRGBA) *image.NRGBA {
	if src, ok := img.(*image.NRGBA); ok && !sameMemory(src.Pix, dst.Pix) {
		return src
	}
	Copy(&s.copied, img)
	return &s.copied
}

// sameMemory reports whether a and b are parts of one allocation, as the pixels of an image and of its SubImage are.
func sameMemory(a, b []uint8) bool {
	return cap(a) > 0 && cap(b) > 0 && &a[:cap(a)][cap(a)-1] == &b[:cap(b)][cap(b)-1]
}

// fitted returns the size in which an image of size src shows in a space of size room.
func fitted(src, room image.Point, fit Fit) image.Point {
	if fit == FitFill {
		return room
	}
	x, y := float64(room.X)/float64(src.X), float64(room.Y)/float64(src.Y)
	if (x < y) == (fit == FitContain) {
		return image.Pt(room.X, max(1, int(math.Round(float64(src.Y)*x))))
	}
	return image.Pt(max(1, int(math.Round(float64(src.X)*y))), room.Y)
}

// scaleSpan is the source pixels from first to last that one scaled pixel is made of on one axis, and the weights of
// the first, of the last, and of each between them.
type scaleSpan struct {
	first, last     int
	head, tail, mid uint64
}

// scaleSpanAt returns the span of pixel i of an axis that is scaled from n to m pixels. An axis that shrinks averages
// the area that each new pixel covers, one that grows interpolates linearly. The weights of a span add up to
// [spanWeight].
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

// spanWeight returns the weight of all source pixels of a [scaleSpan] together.
func spanWeight(n, m int) uint64 {
	if n >= m {
		return uint64(n)
	}
	return 2 * uint64(m)
}

// draw scales src to size and lays a part of the result over win in fb: the one that begins at from.
func (s *scaler) draw(fb *image.NRGBA, src *image.NRGBA, size image.Point, win image.Rectangle, from image.Point) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	s.cols = s.cols[:0]
	for x := range win.Dx() {
		s.cols = append(s.cols, scaleSpanAt(from.X+x, w, size.X))
	}
	n := win.Dx() * 4
	s.sum = slices.Grow(s.sum[:0], n)[:n]
	for i := range s.lines {
		s.lines[i] = slices.Grow(s.lines[i][:0], n)[:n]
	}
	held := [2]int{-1, -1}
	total := spanWeight(w, size.X) * spanWeight(h, size.Y)
	for y := range win.Dy() {
		clear(s.sum)
		span := scaleSpanAt(from.Y+y, h, size.Y)
		for sy := span.first; sy <= span.last; sy++ {
			line := s.lines[sy&1]
			if held[sy&1] != sy {
				held[sy&1] = sy
				s.scaleLine(line, src.Pix[src.PixOffset(src.Rect.Min.X, src.Rect.Min.Y+sy):][:w*4])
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
		s.drawSum(run(fb, win.Min.X, win.Max.X, win.Min.Y+y), total)
	}
}

// scaleLine sums the pixels of a source row, multiplied by their alpha, for each scaled column.
func (s *scaler) scaleLine(line []uint64, row []uint8) {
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

// drawSum lays the row of pixels in s.sum over pix, where total is the weight that went into each.
func (s *scaler) drawSum(pix []uint8, total uint64) {
	perPixel := 1 / float64(total)
	for sum := s.sum; len(sum) >= 4 && len(pix) >= 4; sum, pix = sum[4:], pix[4:] {
		alpha := float64(sum[3])
		a := uint8(alpha*perPixel + 0.5)
		if a == 0 {
			continue
		}
		perAlpha := 1 / alpha
		over(pix, color.NRGBA{
			R: uint8(float64(sum[0])*perAlpha + 0.5),
			G: uint8(float64(sum[1])*perAlpha + 0.5),
			B: uint8(float64(sum[2])*perAlpha + 0.5),
			A: a,
		})
	}
}
