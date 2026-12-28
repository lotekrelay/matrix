package style

// Rect is an axis-aligned rectangle in terminal cell coordinates.
type Rect struct {
	X int // Left column.
	Y int // Top row.
	W int // Width in cells.
	H int // Height in cells.
}

// Empty reports whether r has zero or negative width or height.
func (r Rect) Empty() bool {
	panic("not implemented")
}

// Right returns the exclusive right edge of r.
func (r Rect) Right() int {
	panic("not implemented")
}

// Bottom returns the exclusive bottom edge of r.
func (r Rect) Bottom() int {
	panic("not implemented")
}

// Contains reports whether (x, y) lies inside r.
func (r Rect) Contains(x, y int) bool {
	panic("not implemented")
}

// Intersect returns the overlap between r and o, or a zero Rect if disjoint.
func (r Rect) Intersect(o Rect) Rect {
	panic("not implemented")
}

// Union returns the smallest Rect containing both r and o.
func (r Rect) Union(o Rect) Rect {
	panic("not implemented")
}

// Inset shrinks r inward by e, clamping width and height to zero.
func (r Rect) Inset(e Edges) Rect {
	panic("not implemented")
}

// InsetAll shrinks r uniformly by n cells on all four sides.
func (r Rect) InsetAll(n int) Rect {
	panic("not implemented")
}

// Edges holds four-sided cell spacing for padding, margin, and insets.
type Edges struct {
	Top    int // Top edge spacing.
	Right  int // Right edge spacing.
	Bottom int // Bottom edge spacing.
	Left   int // Left edge spacing.
}

// All returns Edges with n on all four sides.
func All(n int) Edges {
	panic("not implemented")
}

// XY returns symmetric horizontal and vertical Edges.
func XY(x, y int) Edges {
	panic("not implemented")
}

// TRBL returns Edges with explicit top, right, bottom, and left values.
func TRBL(t, r, b, l int) Edges {
	panic("not implemented")
}

// Horizontal returns the sum of Left and Right.
func (e Edges) Horizontal() int {
	panic("not implemented")
}

// Vertical returns the sum of Top and Bottom.
func (e Edges) Vertical() int {
	panic("not implemented")
}

// Dimension represents an auto, fixed-cell, percentage, or clamped layout length.
type Dimension struct{}

// Auto returns an unconstrained automatic Dimension.
func Auto() Dimension {
	panic("not implemented")
}

// Cells returns a fixed-cell Dimension clamped to zero or greater.
func Cells(n int) Dimension {
	panic("not implemented")
}

// Pct returns a parent-relative percentage Dimension.
func Pct(p float64) Dimension {
	panic("not implemented")
}

// Clamp returns a Dimension bounded between minDim and maxDim around preferred.
func Clamp(minDim, preferred, maxDim Dimension) Dimension {
	panic("not implemented")
}

// IsAuto reports whether d is unconstrained.
func (d Dimension) IsAuto() bool {
	panic("not implemented")
}

// Resolve computes d in whole cells against parent, returning false when auto.
func (d Dimension) Resolve(parent int) (int, bool) {
	panic("not implemented")
}

// Opt holds an optional value that distinguishes an explicit zero from unset.
type Opt[T any] struct {
	Val T    // Stored value when Set is true.
	Set bool // Reports whether Val was explicitly assigned.
}

// Some returns an Opt with Val set to v.
func Some[T any](v T) Opt[T] {
	panic("not implemented")
}

// OptInt is an optional integer value.
type OptInt = Opt[int]

// Int returns an OptInt set to v.
func Int(v int) OptInt {
	panic("not implemented")
}
