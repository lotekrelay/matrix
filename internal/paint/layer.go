package paint

import (
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// layer is what painting a node with [style.Style.Layer] did to the cells of its bounds, and what they were before. As
// long as nothing in the node changes, the same can be done without painting where the cells are the same again.
type layer struct {
	valid bool // The cells are those of the last frame, or of the current one where that has been painted.
	drawn bool // There are images in the node, which are not kept, so that it is painted every time.
	stale bool // Something in the node has changed since the last frame, so the cells in the region are not to be used.

	epoch  uint64
	inside around
	outer  style.Color    // Color of the text around it.
	page   [2]style.Color // What brush.pageNow was before and after the node was painted.
	size   style.Size     // Of the node.
	part   style.Rect     // The part of it that showed, from its corner. The cells are those in there.

	under, painted []graphics.Cell
}

// paintLayer paints n as [brush.paintParts] does, or repeats what that did the last time.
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
	// The shadow goes outside of the bounds, or into a border that lets it through.
	b.clipTo(n.Clip())
	b.drawShadow(s)
	s.shadow = style.NoColor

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
		// What a wide character that reaches into the node or an image behind it comes to depends on both.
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
	l.valid = !b.isShort() && !l.drawn // What is cut off at the region is painted once more in a larger one.
}

// isTorn reports whether a wide character reaches across the left or the right side of r.
func (c *canvas) isTorn(r style.Rect) bool {
	for y := r.Y; y < r.Bottom(); y++ {
		if row := c.row(y); reachesAcross(row, r.X) || reachesAcross(row, r.Right()) {
			return true
		}
	}
	return false
}

// index returns where in the cells of l row y of area begins.
func (l *layer) index(area style.Rect, back style.Point, y int) int {
	return (y+back.Y-l.part.Y)*l.part.W + area.X + back.X - l.part.X
}

// kept returns the cells of l in kept for row y of area, which moved by back counts from the corner of the node.
func (l *layer) kept(kept []graphics.Cell, area style.Rect, back style.Point, y int) []graphics.Cell {
	from := l.index(area, back, y)
	return kept[from : from+area.W]
}

func (l *layer) save(to []graphics.Cell, c *canvas, area style.Rect, back style.Point) {
	for y := area.Y; y < area.Bottom(); y++ {
		copy(l.kept(to, area, back, y), c.row(y)[area.X:area.Right()])
	}
}

// isOver reports whether the cells of c in area are what the layer was painted over.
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
		// A wide character of the layer may be on both sides of the region.
		if from := l.index(area, back, y); area.X+back.X > l.part.X && isWide(&l.painted[from-1]) {
			c.cut |= style.Left
		}
		if area.Right()+back.X < l.part.Right() && isWide(&row[len(row)-1]) {
			c.cut |= style.Right
		}
	}
}
