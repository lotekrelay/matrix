package style

import "github.com/lotekrelay/matrix/internal/pack"

// Point represents a cell coordinate or offset.
type Point struct {
	X int // Column offset to the right.
	Y int // Row offset downward.
}

// Add translates p by o.
func (p Point) Add(o Point) Point {
	return Point{X: p.X + o.X, Y: p.Y + o.Y}
}

// Size represents dimensions in terminal cells.
type Size struct {
	W int // Width in columns.
	H int // Height in rows.
}

// Empty reports whether s has zero or negative area.
func (s Size) Empty() bool {
	return s.W <= 0 || s.H <= 0
}

// Rect represents a rectangle of terminal cells defined by its top-left corner and size.
type Rect struct {
	Point
	Size
}

// Right returns the exclusive right column boundary (r.X + r.W).
func (r Rect) Right() int {
	return r.X + r.W
}

// Bottom returns the exclusive bottom row boundary (r.Y + r.H).
func (r Rect) Bottom() int {
	return r.Y + r.H
}

// Add translates r by o.
func (r Rect) Add(o Point) Rect {
	return Rect{Point: r.Point.Add(o), Size: r.Size}
}

// Contains reports whether p lies within r.
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X < r.Right() && p.Y >= r.Y && p.Y < r.Bottom()
}

// Intersect returns the overlapping region of r and o, or a zero Rect if they do not overlap.
func (r Rect) Intersect(o Rect) Rect {
	x, y := max(r.X, o.X), max(r.Y, o.Y)
	overlap := Size{W: min(r.Right(), o.Right()) - x, H: min(r.Bottom(), o.Bottom()) - y}
	if overlap.Empty() {
		return Rect{}
	}
	return Rect{Point: Point{X: x, Y: y}, Size: overlap}
}

// Union returns the smallest Rect enclosing both r and o, ignoring empty rectangles.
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

// Inset shrinks r on each side by the resolved edge lengths in e.
func (r Rect) Inset(e Edges) Rect {
	r.X, r.Y, r.W, r.H = pack.Inset(r.X, r.Y, r.W, r.H, int64(e.Top), int64(e.Right), int64(e.Bottom), int64(e.Left))
	return r
}

// Edges specifies per-side lengths for a box. Unset sides preserve component defaults, so Edges{Top: 1} overrides only
// the top edge.
type Edges struct {
	Top    Dimension
	Right  Dimension
	Bottom Dimension
	Left   Dimension
}

// All returns Edges set to n cells on all four sides. All(0) sets every side to [Zero], not unset.
func All(n int) Edges {
	return XY(n, n)
}

// XY returns Edges with x cells horizontally and y cells vertically, mapping 0 to [Zero].
func XY(x, y int) Edges {
	return Edges{Top: Cells(y), Right: Cells(x), Bottom: Cells(y), Left: Cells(x)}
}

// Side is a bitmask of box sides combined with |. Adjacent sides identify a corner.
//
// Side is used across Matrix for border edges, dialog slide-in directions, toast anchors, light direction, and focus
// navigation.
type Side uint8

// Box sides.
const (
	Top Side = 1 << iota
	Right
	Bottom
	Left
)

// Has reports whether s contains all sides in o.
func (s Side) Has(o Side) bool {
	return s&o == o
}
