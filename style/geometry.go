package style

import "github.com/lotekrelay/matrix/internal/pack"

// Point is a position or an offset in terminal cells.
type Point struct {
	X int // Columns to the right.
	Y int // Rows down.
}

// Add returns p moved by o.
func (p Point) Add(o Point) Point {
	return Point{X: p.X + o.X, Y: p.Y + o.Y}
}

// Size is an extent in terminal cells.
type Size struct {
	W int // Columns.
	H int // Rows.
}

// Empty reports whether s covers no cells.
func (s Size) Empty() bool {
	return s.W <= 0 || s.H <= 0
}

// Rect is a box of terminal cells: its top-left corner and its extent.
type Rect struct {
	Point
	Size
}

// Right returns the column just past r.
func (r Rect) Right() int {
	return r.X + r.W
}

// Bottom returns the row just past r.
func (r Rect) Bottom() int {
	return r.Y + r.H
}

// Add returns r moved by o.
func (r Rect) Add(o Point) Rect {
	return Rect{Point: r.Point.Add(o), Size: r.Size}
}

// Contains reports whether p lies inside r.
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X < r.Right() && p.Y >= r.Y && p.Y < r.Bottom()
}

// Intersect returns the overlap of r and o, or the zero Rect if there is none.
func (r Rect) Intersect(o Rect) Rect {
	x, y := max(r.X, o.X), max(r.Y, o.Y)
	overlap := Size{W: min(r.Right(), o.Right()) - x, H: min(r.Bottom(), o.Bottom()) - y}
	if overlap.Empty() {
		return Rect{}
	}
	return Rect{Point: Point{X: x, Y: y}, Size: overlap}
}

// Union returns the smallest Rect around both r and o. An empty one does not count.
func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		return o
	}
	if o.Empty() {
		return r
	}
	x, y := min(r.X, o.X), min(r.Y, o.Y)
	around := Size{W: max(r.Right(), o.Right()) - x, H: max(r.Bottom(), o.Bottom()) - y}
	return Rect{Point: Point{X: x, Y: y}, Size: around}
}

// Inset returns r with e taken off its sides.
func (r Rect) Inset(e Edges) Rect {
	r.X, r.Y, r.W, r.H = pack.Inset(r.X, r.Y, r.W, r.H, int64(e.Top), int64(e.Right), int64(e.Bottom), int64(e.Left))
	return r
}

// Edges is a length for each side of a box. A side that is not set is left to the component, so Edges{Top: 1} changes
// the top alone.
type Edges struct {
	Top    Dimension
	Right  Dimension
	Bottom Dimension
	Left   Dimension
}

// All returns Edges of n cells on every side. All(0) is no space at all, not Edges that are not set.
func All(n int) Edges {
	return XY(n, n)
}

// XY returns Edges of x cells left and right and y cells above and below, also where they are 0.
func XY(x, y int) Edges {
	return Edges{Top: Cells(y), Right: Cells(x), Bottom: Cells(y), Left: Cells(x)}
}

// Side is one or more sides of a box, combined with |. Two sides that meet name the corner between them.
//
// It is the one vocabulary for direction: the sides of a border, the side a dialog slides in from, the corner toasts
// gather in, the corner light falls from, and where the focus moves.
type Side uint8

// Sides of a box.
const (
	Top Side = 1 << iota
	Right
	Bottom
	Left
)

// Has reports whether s includes every side in o.
func (s Side) Has(o Side) bool {
	return s&o == o
}
