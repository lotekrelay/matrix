package paint

import (
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// layer caches the cells before and after painting a node with [style.Style.Layer].
// When the node is unchanged and the underlying cells match, painting replays the
// cached output directly.
type layer struct {
	valid bool // True when under and painted hold valid cached cells.
	drawn bool // True if the node emitted terminal images, disabling replay caching.
	stale bool // True when the node changed since the last frame and must repaint.

	epoch  uint64
	inside around
	outer  style.Color    // Inherited foreground color outside the node.
	page   [2]style.Color // brush.pageNow before and after painting the node.
	size   style.Size     // Node bounds size.
	part   style.Rect     // Visible sub-rectangle in node-local coordinates covered by under and painted.

	under, painted []graphics.Cell
}

// paintLayer replays n's cached layer output when valid, or repaints n and updates the cache.
func (b *brush) paintLayer(n *dom.Node, s *surface, inside around, depth int) {
	data := dataOf(n)
	if s.pictured {
		data.layer = nil
		b.paintParts(n, s, inside, depth)
		return
	}
	l := data.layer
	if l == nil {
		l = new(layer)
		data.layer = l
	}
	bounds := n.Bounds()
	shows := n.Visible()
	area := shows.Intersect(b.region)
	if area.Empty() {
		return
	}
	back := style.Point{X: -bounds.X, Y: -bounds.Y}
	part := shows.Add(back)
	key := inside
	key.ground = b.behindOf(inside)
	fits := l.valid && l.epoch == b.epoch && l.inside == key && l.outer == s.outer &&
		l.page[0] == b.pageNow && l.size == bounds.Size && l.part == part
	if !fits && area != shows {
		l.valid = false
		b.paintParts(n, s, inside, depth)
		return
	}
	if b.isTorn(area) || b.touchesImage(area) || l.drawn && !l.stale {
		// Wide graphemes crossing the boundary or intersecting images prevent safe cell replay.
		l.valid = false
		b.paintParts(n, s, inside, depth)
		return
	}
	if fits && !l.stale && l.isOver(&b.canvas, area, back) {
		l.replay(&b.canvas, area, back)
		b.pageNow = l.page[1]
		return
	}
	if !fits {
		count := part.W * part.H
		l.epoch, l.inside, l.outer, l.size, l.part = b.epoch, key, s.outer, bounds.Size, part
		l.under, l.painted = slices.Grow(l.under[:0], count)[:count], slices.Grow(l.painted[:0], count)[:count]
	}
	l.save(l.under, &b.canvas, area, back)
	images, page := b.changes, b.pageNow
	b.paintParts(n, s, inside, depth)
	l.save(l.painted, &b.canvas, area, back)
	l.page = [2]style.Color{page, b.pageNow}
	l.drawn = b.changes != images
	l.valid = !b.isShort() && !l.drawn // Invalidate if the region needs to expand and retry.
}

// isTorn reports whether any wide grapheme straddles the left or right edge of r.
func (c *canvas) isTorn(r style.Rect) bool {
	for y := r.Y; y < r.Bottom(); y++ {
		if row := c.row(y); reachesAcross(row, r.X) || reachesAcross(row, r.Right()) {
			return true
		}
	}
	return false
}

// index returns the starting offset in l's cell slice for row y of area.
func (l *layer) index(area style.Rect, back style.Point, y int) int {
	return (y+back.Y-l.part.Y)*l.part.W + area.X + back.X - l.part.X
}

// kept slices the row y cells of area from kept, offset by back into node-local coordinates.
func (l *layer) kept(kept []graphics.Cell, area style.Rect, back style.Point, y int) []graphics.Cell {
	from := l.index(area, back, y)
	return kept[from : from+area.W]
}

func (l *layer) save(to []graphics.Cell, c *canvas, area style.Rect, back style.Point) {
	for y := area.Y; y < area.Bottom(); y++ {
		copy(l.kept(to, area, back, y), c.row(y)[area.X:area.Right()])
	}
}

// isOver reports whether c's cells in area match the cached backdrop in l.under.
func (l *layer) isOver(c *canvas, area style.Rect, back style.Point) bool {
	for y := area.Y; y < area.Bottom(); y++ {
		if !slices.Equal(l.kept(l.under, area, back, y), c.row(y)[area.X:area.Right()]) {
			return false
		}
	}
	return true
}

func (l *layer) replay(c *canvas, area style.Rect, back style.Point) {
	for y := area.Y; y < area.Bottom(); y++ {
		row := l.kept(l.painted, area, back, y)
		copy(c.row(y)[area.X:], row)
		// Flag region expansion if a cached wide grapheme straddles the left or right edge of area.
		if from := l.index(area, back, y); area.X+back.X > l.part.X && isWide(&l.painted[from-1]) {
			c.cut |= style.Left
		}
		if area.Right()+back.X < l.part.Right() && isWide(&row[len(row)-1]) {
			c.cut |= style.Right
		}
	}
}
