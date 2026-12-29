package paint

import (
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

const (
	acrossSides = style.Left | style.Right
	downSides   = style.Top | style.Bottom
	allSides    = acrossSides | downSides
)

// quadrants is a set of quarters of a cell.
type quadrants uint8

const (
	topLeft quadrants = 1 << iota
	topRight
	bottomLeft
	bottomRight
)

// count returns how many quarters there are in q.
func (q quadrants) count() (n int) {
	for ; q != 0; q &= q - 1 {
		n++
	}
	return n
}

// lineQuadrants returns the quarters of a cell in which glyph leans on a side or a corner, and none for a glyph that
// runs through the middle, as the lines of box drawing do.
func lineQuadrants(glyph string) quadrants {
	switch glyph {
	case "▁", "▂", "▃", "▅", "▆", "▇":
		return bottomLeft | bottomRight
	case "▔":
		return topLeft | topRight
	case "▏", "▎", "▍", "▋", "▊", "▉":
		return topLeft | bottomLeft
	case "▕":
		return topRight | bottomRight
	}
	return blockQuadrants(glyph)
}

// blockQuadrants returns the quarters of a cell that glyph fills, if it fills quarters.
func blockQuadrants(glyph string) quadrants {
	switch glyph {
	case "▘":
		return topLeft
	case "▝":
		return topRight
	case "▀":
		return topLeft | topRight
	case "▖":
		return bottomLeft
	case "▌":
		return topLeft | bottomLeft
	case "▞":
		return topRight | bottomLeft
	case "▛":
		return topLeft | topRight | bottomLeft
	case "▗":
		return bottomRight
	case "▚":
		return topLeft | bottomRight
	case "▐":
		return topRight | bottomRight
	case "▜":
		return topLeft | topRight | bottomRight
	case "▄":
		return bottomLeft | bottomRight
	case "▙":
		return topLeft | bottomLeft | bottomRight
	case "▟":
		return topRight | bottomLeft | bottomRight
	case "█":
		return topLeft | topRight | bottomLeft | bottomRight
	}
	return 0
}

// outerQuadrants returns the quarters of a cell that are furthest out on a side or in a corner of a box.
func outerQuadrants(side style.Side) quadrants {
	q := topLeft | topRight | bottomLeft | bottomRight
	if side&style.Top != 0 {
		q &= topLeft | topRight
	}
	if side&style.Bottom != 0 {
		q &= bottomLeft | bottomRight
	}
	if side&style.Left != 0 {
		q &= topLeft | bottomLeft
	}
	if side&style.Right != 0 {
		q &= topRight | bottomRight
	}
	return q
}

// frameLines are the [lineQuadrants] of a frame, by the side or the corner that its characters are for.
type frameLines [allSides]quadrants

// linesOf returns the lines of frame.
func (b *brush) linesOf(frame style.Frame) *frameLines {
	if lines := b.frames[frame]; lines != nil {
		return lines
	}
	lines := new(frameLines)
	rest, state := string(frame), -1
	for _, side := range [...]style.Side{
		style.Top | style.Left, style.Top, style.Top | style.Right,
		style.Left, style.Right,
		style.Bottom | style.Left, style.Bottom, style.Bottom | style.Right,
	} {
		if rest == "" {
			break
		}
		var glyph string
		glyph, rest, _, state = uni.NextCluster(rest, state)
		lines[side] = lineQuadrants(glyph)
	}
	if b.frames == nil {
		b.frames = make(map[style.Frame]*frameLines)
	}
	b.frames[frame] = lines
	return lines
}

// rim is the outermost cells of a surface that has a border.
type rim struct {
	sides style.Side // Sides that have the border.

	// behind tells for each side and corner whether the surface ends at the inside of the line there. What the line
	// leaves of such a cell shows what is behind the surface, and elsewhere what the surface is filled with.
	behind [allSides + 1]bool
}

// rimOf returns the rim that border has.
func (b *brush) rimOf(border *style.Border) (r rim) {
	if border.Frame == "" || border.Frame == style.FrameNone {
		return r
	}
	if r.sides = border.Sides & allSides; border.Sides == 0 {
		r.sides = allSides
	}
	lines := b.linesOf(border.Frame)
	for side := style.Side(1); side < allSides; side++ {
		q := lines[side]
		if q == 0 {
			// A line through the middle of the cells is a part of the surface if it closes a box. A mere rule above or
			// below stands apart from it, as the surface would end halfway beyond the rule otherwise.
			r.behind[side] = side&downSides != 0 && r.sides&acrossSides != acrossSides
			continue
		}
		r.behind[side] = q&outerQuadrants(side) == 0
	}
	return r
}

// at returns the side or the corner of the border that the cell at (x, y) of box belongs to, or none.
func (r *rim) at(box style.Rect, x, y int) (side style.Side) {
	if y == box.Y {
		side |= style.Top
	}
	if y == box.Bottom()-1 {
		side |= style.Bottom
	}
	if x == box.X {
		side |= style.Left
	}
	if x == box.Right()-1 {
		side |= style.Right
	}
	side &= r.sides
	// A cell of a box that is a single row or column is on opposite sides at once.
	if side&style.Top != 0 {
		side &^= style.Bottom
	}
	if side&style.Left != 0 {
		side &^= style.Right
	}
	return side
}

// drawBorder draws the border of s and its title.
func (b *brush) drawBorder(s *surface) {
	r := s.bounds
	visible := r.Intersect(b.clip)
	if s.rim.sides == 0 || visible.Empty() {
		return
	}
	border := s.style.Border
	border.Color, border.Colors = s.line, s.lines
	if border.Title != "" && border.TitleInset == style.Auto {
		border.TitleInset = titleInset(s)
	}
	if s.rim.sides&style.Top != 0 && visible.Y == r.Y {
		b.drawTopLine(s, &border, visible)
	}
	if s.pictured {
		return // The rest of it is in the picture.
	}
	border.Title = ""
	if last := r.Bottom() - 1; s.rim.sides&style.Bottom != 0 && visible.Bottom() > last && last != r.Y {
		b.drawLine(s, &border, style.Rect{
			Point: style.Point{X: visible.X, Y: last}, Size: style.Size{W: visible.W, H: 1},
		})
	}
	column := visible
	column.W = 1
	if s.rim.sides&style.Top != 0 && column.Y == r.Y {
		column.Y, column.H = column.Y+1, column.H-1
	}
	if s.rim.sides&style.Bottom != 0 && column.Bottom() == r.Bottom() {
		column.H--
	}
	if column.H <= 0 {
		return
	}
	if s.rim.sides&style.Left != 0 && visible.X == r.X {
		b.drawLine(s, &border, column)
	}
	if last := r.Right() - 1; s.rim.sides&style.Right != 0 && visible.Right() > last && last != r.X {
		column.X = last
		b.drawLine(s, &border, column)
	}
}

// titleInset returns how far from the side of its frame the title of s is where its style does not say: as far as what
// is in the frame, so that the two start in one column. A title is never up against the corner.
func titleInset(s *surface) style.Dimension {
	side := s.style.Padding.Left
	if s.style.Border.TitleAlign == style.End {
		side = s.style.Padding.Right
	}
	cells, _ := side.Resolve(s.bounds.W)
	return style.Cells(max(cells, 1))
}

// drawLine draws the part of border that is in the row or column at line.
func (b *brush) drawLine(s *surface, border *style.Border, line style.Rect) {
	b.setLine(s, border, line)
	b.stampLine(s, &b.strip, line, line.Point)
}

// setLine makes the strip of b the part of border that is in the row or column at line.
func (b *brush) setLine(s *surface, border *style.Border, line style.Rect) {
	resize(&b.strip, line.Size)
	clear(b.strip.Cells)
	b.strip.Border(s.bounds.Add(style.Point{X: -line.X, Y: -line.Y}), *border)
}

// topLine is the top side of a border with its title in it.
type topLine struct {
	border style.Border
	size   style.Size
	cells  graphics.Buffer
}

func sameBorder(a, b *style.Border) bool {
	return a.Frame == b.Frame && a.Sides == b.Sides && a.Color == b.Color && a.Colors == b.Colors &&
		a.Title == b.Title && a.TitleAlign == b.TitleAlign && a.TitleInset == b.TitleInset &&
		a.GradientOffset == b.GradientOffset &&
		slices.Equal(a.Gradient, b.Gradient)
}

// maxTopLine is how many columns of a border with a title are kept.
const maxTopLine = 1024

// drawTopLine draws the part of the top side of border that is in visible. A title takes some work to set, so the line
// is kept with the node.
func (b *brush) drawTopLine(s *surface, border *style.Border, visible style.Rect) {
	line := visible
	line.H = 1
	if border.Title == "" {
		b.drawLine(s, border, line)
		return
	}
	if s.data == nil || s.bounds.W > maxTopLine {
		// A column more on either side has wide characters whole that are cut off at the sides of line.
		strip := style.Rect{
			Point: style.Point{X: line.X - 1, Y: line.Y}, Size: style.Size{W: line.W + 2, H: 1},
		}
		b.setLine(s, border, strip)
		b.stampLine(s, &b.strip, line, strip.Point)
		return
	}
	top := s.data.top
	if top == nil {
		top = new(topLine)
		s.data.top = top
	}
	if top.size != s.bounds.Size || !sameBorder(&top.border, border) {
		top.border, top.size = *border, s.bounds.Size
		top.cells = *graphics.NewBuffer(style.Size{W: s.bounds.W, H: 1})
		top.cells.Border(style.Rect{Size: s.bounds.Size}, *border)
	}
	b.stampLine(s, &top.cells, line, s.bounds.Point)
}

// stampLine draws the cells of a border that are in line, where those of drawn begin at the point at.
func (b *brush) stampLine(s *surface, drawn *graphics.Buffer, line style.Rect, at style.Point) {
	solid := isOpaque(s.fill)
	for y := line.Y; y < line.Bottom(); y++ {
		x := line.X
		if before := drawn.At(style.Point{X: x - at.X - 1, Y: y - at.Y}); isWide(&before) {
			x-- // Its second half is the first cell of the line.
		}
		for ; x < line.Right(); x++ {
			side := s.rim.at(s.bounds, x, y)
			if side == 0 {
				continue
			}
			cell := drawn.At(style.Point{X: x - at.X, Y: y - at.Y})
			glyph, width := cell.Text, 1
			switch {
			case glyph == "":
				glyph = " "
			case cell.Width == 2:
				width = 2
			}
			ink := cell.Ink
			behind := s.rim.behind[side]
			title := ink.Attrs.Has(style.Bold) // Nothing else in a border is.
			if s.fill == style.NoColor && s.style.Border.Frame == style.FramePad && blockQuadrants(glyph) != 0 {
				continue // The half cells are a part of the fill, and there is none.
			}
			if s.pictured {
				if !title {
					continue
				}
				// In front of the edge of the surface, it stands on a tab of the same color.
				behind, ink.BG = false, s.fill
			}
			if title && !s.lined {
				// The color of the lines is too faint to read, so the title has that of text.
				if ink.FG = s.ink; behind {
					ink.FG = s.outer
				}
			}
			ink.FG = b.ink(ink.FG, s.dark)
			if solid && !title {
				ink.FG = b.over(ink.FG, s.fill, b.bg) // All around the same, whatever is behind the surface.
			}
			if behind {
				ink.BG = b.beside(x, y, glyph)
				if !title && s.fill != style.NoColor && blockQuadrants(glyph) != 0 && s.fillsBlocks(side) {
					ink.FG = b.over(s.fill, ink.BG, b.bg) // It is the part of the surface that reaches into the cell.
					if b.colorless {
						glyph = edgeOf(glyph) // A fill does not show, so its edge does.
					}
				}
			}
			b.put(x, y, glyph, width, &ink)
			if width == 2 {
				x++
			}
		}
	}
}

// edgeOf returns the line that stands in for a half cell of a fill where colors do not show: one along the side of the
// cell that the fill is on. A corner has none, as the lines of the sides end there.
func edgeOf(glyph string) string {
	switch glyph {
	case "▄":
		return "▁"
	case "▀":
		return "▔"
	case "▐":
		return "▕"
	case "▌":
		return "▏"
	}
	return " "
}

// fillsBlocks reports whether the half cells of the border of s on side are a part of what s is filled with. Those of
// [style.FramePad] always are, as it has no lines that a color could be for. Those of another frame are a line if the
// border has a color there.
func (s *surface) fillsBlocks(side style.Side) bool {
	return s.style.Border.Frame == style.FramePad || !s.isLined(side)
}

// isLined reports whether the style of s gives the border a color on side. A corner belongs to its row.
func (s *surface) isLined(side style.Side) bool {
	border := &s.style.Border
	if border.Color != style.NoColor || len(border.Gradient) > 0 {
		return true
	}
	if side&downSides != 0 {
		side &= downSides
	}
	for i, c := range border.Colors {
		if side&(1<<i) != 0 && c != style.NoColor {
			return true
		}
	}
	return false
}

// beside returns the background for glyph at (x, y) that goes with what is there now. The edge of a surface may run
// through the cell already, which has two colors then, and glyph leaves room for one: that which there is more of.
func (b *brush) beside(x, y int, glyph string) style.Color {
	cell := &b.row(y)[max(x, b.clip.X)]
	bg := cell.BG
	if cell.FG == style.NoColor {
		return bg
	}
	edge := blockQuadrants(cell.Text)
	open := ^blockQuadrants(glyph) & (topLeft | topRight | bottomLeft | bottomRight)
	if edge != 0 && (open&edge).count() > (open&^edge).count() {
		return cell.FG
	}
	return bg
}
