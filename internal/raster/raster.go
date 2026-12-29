package raster

import (
	"image"
	"image/color"
	"math"
	"sync"
)

const (
	// maxCoordinate caps shape coordinates to avoid arithmetic overflow while
	// staying far beyond any framebuffer size.
	maxCoordinate = 1 << 30
	// miterLimit is the maximum ratio of miter length to half stroke width before
	// a corner falls back to a bevel join.
	miterLimit = 4
	// flatness is the maximum chord error in pixels when flattening curves.
	flatness = 0.02
	// maxPieces caps the number of segments used to approximate a full circle.
	maxPieces = 4096
)

// raster computes analytical anti-aliased pixel coverage for vector outlines.
//
// Each cell in deltas stores the difference in pixel-averaged winding number
// relative to the pixel on its left. Edges update only the pixels they cross,
// so prefix-summing each row yields exact pixel coverage in time proportional
// to perimeter.
type raster struct {
	win    image.Rectangle // Clipped destination bounds in framebuffer coordinates.
	stride int             // Row stride in deltas: win.Dx()+2 to absorb right-edge spill.
	deltas []float32       // Winding deltas; zeroed between uses.
	marks  []mark          // Active column range per row.
	path   []Vec
}

// mark tracks the half-open column range [from, to) modified on a row.
type mark struct{ from, to int }

var rasters = sync.Pool{New: func() any { return new(raster) }}

// beginRaster borrows a pooled raster clipped to bounds around points expanded by reach.
func beginRaster(bounds image.Rectangle, reach float64, points ...Vec) *raster {
	lo, hi := points[0], points[0]
	for _, p := range points[1:] {
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	r := rasters.Get().(*raster)
	r.win = image.Rect(
		int(math.Floor(lo.X-reach)), int(math.Floor(lo.Y-reach)),
		int(math.Ceil(hi.X+reach)), int(math.Ceil(hi.Y+reach)),
	).Intersect(bounds)
	r.stride = r.win.Dx() + 2
	if n := r.stride * r.win.Dy(); cap(r.deltas) < n {
		r.deltas = make([]float32, n)
	} else {
		r.deltas = r.deltas[:n]
	}
	r.marks = r.marks[:0]
	for range r.win.Dy() {
		r.marks = append(r.marks, mark{from: r.stride})
	}
	return r
}

func (r *raster) release() {
	rasters.Put(r)
}

// ring rasterizes the closed polygon defined by points with winding sign turn (+1 or -1).
func (r *raster) ring(points []Vec, turn float64) {
	from := points[len(points)-1]
	for _, to := range points {
		r.edge(from, to, turn)
		from = to
	}
}

// solid rasterizes a simple closed polygon normalized to positive winding so
// overlapping pieces combine into their union.
func (r *raster) solid(points ...Vec) {
	area, from := 0.0, points[len(points)-1]
	for _, to := range points {
		// Shift relative to points[0] to avoid cancellation at large coordinates.
		area += (from.X-points[0].X)*(to.Y-points[0].Y) - (to.X-points[0].X)*(from.Y-points[0].Y)
		from = to
	}
	r.ring(points, math.Copysign(1, area))
}

// rect rasterizes the axis-aligned rectangle between a and b, expanded by grow on each side.
func (r *raster) rect(a, b Vec, grow, turn float64) {
	x0, x1 := min(a.X, b.X)-grow, max(a.X, b.X)+grow
	y0, y1 := min(a.Y, b.Y)-grow, max(a.Y, b.Y)+grow
	r.path = append(r.path[:0], Vec{x0, y0}, Vec{x1, y0}, Vec{x1, y1}, Vec{x0, y1})
	r.ring(r.path, turn)
}

// circle rasterizes a circle centered at center with winding sign turn.
func (r *raster) circle(center Vec, radius, turn float64) {
	r.path = r.path[:0]
	r.arc(center, radius, 0, 2*math.Pi)
	r.ring(r.path, turn)
}

// capsule rasterizes a round-capped segment from a to b with the given radius.
func (r *raster) capsule(a, b Vec, radius float64) {
	along := math.Atan2(b.Y-a.Y, b.X-a.X)
	r.path = r.path[:0]
	r.arc(b, radius, along-math.Pi/2, math.Pi)
	r.arc(a, radius, along+math.Pi/2, math.Pi)
	r.ring(r.path, 1)
}

// arc appends flattened circular-arc vertices to r.path starting at angle from
// through sweep radians, omitting the duplicate closing point on full circles.
func (r *raster) arc(center Vec, radius, from, sweep float64) {
	pieces := float64(maxPieces)
	if ratio := flatness / radius; ratio > 1e-9 {
		pieces = math.Pi / math.Acos(max(1-ratio, 0))
	}
	n := int(math.Ceil(min(max(pieces, 8), maxPieces) * sweep / (2 * math.Pi)))
	step := sweep / float64(n)
	last := n
	if sweep >= 2*math.Pi {
		last--
	}
	for i := range last + 1 {
		sin, cos := math.Sincos(from + float64(i)*step)
		r.path = append(r.path, Vec{center.X + radius*cos, center.Y + radius*sin})
	}
}

// outline rasterizes the closed stroke around corners with half-width half.
// corners must contain at least three points with no consecutive duplicates.
func (r *raster) outline(corners []Vec, half float64) {
	n := len(corners)
	before, reach := direction(corners[n-1], corners[0])
	for i, p := range corners {
		q := corners[(i+1)%n]
		d, length := direction(p, q)
		after, far := direction(q, corners[(i+2)%n])
		pl, pr := sides(p, d, before, d, half, min(reach, length))
		ql, qr := sides(q, d, d, after, half, min(length, far))
		r.solid(pl, ql, q, qr, pr, p)
		r.join(p, before, d, half)
		before, reach = d, length
	}
}

// sides returns the left and right stroke offsets at vertex p for a segment
// with unit direction d where the path turns from in to out. On the inner side
// of the turn it computes the miter intersection to avoid overlap unless the
// shorter adjacent edge (length room) cannot accommodate it.
func sides(p, d, in, out Vec, half, room float64) (left, right Vec) {
	left, right = Vec{p.X - d.Y*half, p.Y + d.X*half}, Vec{p.X + d.Y*half, p.Y - d.X*half}
	turn, widen := in.X*out.Y-in.Y*out.X, 1+in.X*out.X+in.Y*out.Y
	if math.Abs(turn)*half*2 > room*widen {
		return left, right
	}
	x, y := -(in.Y+out.Y)*half/widen, (in.X+out.X)*half/widen
	switch {
	case turn > 0:
		left = Vec{p.X + x, p.Y + y}
	case turn < 0:
		right = Vec{p.X - x, p.Y - y}
	}
	return left, right
}

// join fills the outer corner join at vertex p (miter within miterLimit, bevel otherwise).
func (r *raster) join(p, in, out Vec, half float64) {
	if in.X*out.Y-in.Y*out.X > 0 {
		half = -half
	}
	a := Vec{p.X - in.Y*half, p.Y + in.X*half}
	b := Vec{p.X - out.Y*half, p.Y + out.X*half}
	cos := in.X*out.X + in.Y*out.Y
	if (1+cos)/2 < 1.0/(miterLimit*miterLimit) {
		r.solid(p, a, b)
		return
	}
	reach := half / (1 + cos)
	r.solid(p, a, Vec{p.X - (in.Y+out.Y)*reach, p.Y + (in.X+out.X)*reach}, b)
}

// direction returns the unit vector from a to b and the distance between them.
func direction(a, b Vec) (d Vec, length float64) {
	length = math.Hypot(b.X-a.X, b.Y-a.Y)
	return Vec{(b.X - a.X) / length, (b.Y - a.Y) / length}, length
}

// edge clips the segment from a to b to r.win vertically and accumulates its per-row winding deltas.
func (r *raster) edge(a, b Vec, turn float64) {
	if a.Y == b.Y {
		return
	}
	if a.Y > b.Y {
		a, b, turn = b, a, -turn
	}
	left, top := float64(r.win.Min.X), float64(r.win.Min.Y)
	a.X, a.Y, b.X, b.Y = a.X-left, a.Y-top, b.X-left, b.Y-top
	slope := (b.X - a.X) / (b.Y - a.Y)
	from, to := max(a.Y, 0), min(b.Y, float64(r.win.Dy()))
	x := a.X + (from-a.Y)*slope
	for y := int(from); from < to; y++ {
		end := min(to, float64(y+1))
		next := a.X + (end-a.Y)*slope
		if end == b.Y {
			next = b.X
		}
		r.slab(y, min(x, next), max(x, next), (end-from)*turn)
		from, x = end, next
	}
}

// slab accumulates a single-row edge segment across [x0, x1] with signed height
// rise, clamping out-of-window portions onto the left or right boundary.
func (r *raster) slab(y int, x0, x1, rise float64) {
	right := float64(r.win.Dx())
	switch {
	case x1 <= 0:
		r.deposit(y, 0, 0, rise)
		return
	case x0 >= right:
		r.deposit(y, right, right, rise)
		return
	case x0 < 0 || x1 > right:
		perColumn := rise / (x1 - x0)
		if x0 < 0 {
			r.deposit(y, 0, 0, -x0*perColumn)
			rise += x0 * perColumn
			x0 = 0
		}
		if x1 > right {
			r.deposit(y, right, right, (x1-right)*perColumn)
			rise -= (x1 - right) * perColumn
			x1 = right
		}
	}
	r.deposit(y, x0, x1, rise)
}

// deposit accumulates exact pixel-area winding deltas for an in-window row segment [x0, x1].
func (r *raster) deposit(y int, x0, x1, rise float64) {
	first := int(x0)
	last := max(int(math.Ceil(x1)), first+1) // Exclusive end column crossed by the segment.
	m := &r.marks[y]
	m.from, m.to = min(m.from, first), max(m.to, last+1)
	row := r.deltas[y*r.stride:][:r.stride]
	if last == first+1 {
		// Single-pixel crossing: split coverage between the crossed pixel and full spillover to the next column.
		beyond := rise * ((x0+x1)/2 - float64(first))
		row[first] += float32(rise - beyond)
		row[last] += float32(beyond)
		return
	}
	// Multi-pixel crossing: accumulate cumulative coverage using exact triangle
	// and trapezoid areas across the crossed columns.
	perColumn := rise / (x1 - x0)
	in := float64(first+1) - x0
	covered := in * in / 2 * perColumn
	row[first] += float32(covered)
	before := covered
	for x := first + 1; x < last-1; x++ {
		covered = (in + float64(x-first) - 0.5) * perColumn
		row[x] += float32(covered - before)
		before = covered
	}
	out := x1 - float64(last-1)
	covered = rise - out*out/2*perColumn
	row[last-1] += float32(covered - before)
	row[last] += float32(rise - covered)
}

// paint integrates row deltas, composites c over fb, and clears r.deltas.
// When evenOdd is true, coverage uses the even-odd fill rule; otherwise it uses non-zero winding.
func (r *raster) paint(fb *image.NRGBA, c color.NRGBA, evenOdd bool) {
	width, alpha := r.win.Dx(), float32(c.A)
	for y, m := range r.marks {
		if m.from >= m.to {
			continue
		}
		row := r.deltas[y*r.stride:][:r.stride]
		end := min(m.to, width)
		if m.from < end {
			pix := run(fb, r.win.Min.X+m.from, r.win.Min.X+end, r.win.Min.Y+y)
			sum := float32(0)
			for _, delta := range row[m.from:end] {
				sum += delta
				share := max(sum, -sum)
				if evenOdd && share > 1 {
					if share -= 2 * float32(int(share/2)); share > 1 {
						share = 2 - share
					}
				}
				px := c
				px.A = uint8(min(share, 1)*alpha + 0.5)
				over(pix, px)
				pix = pix[4:]
			}
		}
		clear(row[m.from:m.to])
	}
}
