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

// quadrants is a bitmask of the four quarters of a terminal cell.
type quadrants uint8

const (
	topLeft quadrants = 1 << iota
	topRight
	bottomLeft
	bottomRight
)

func (q quadrants) count() (n int) {
	for ; q != 0; q &= q - 1 {
		n++
	}
	return n
}

// lineQuadrants returns the cell quadrants occupied by an edge-aligned glyph, or
// 0 for centered glyphs such as box-drawing lines.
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

// blockQuadrants returns the cell quadrants filled by a Unicode quadrant block glyph.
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

// outerQuadrants returns the cell quadrants on the exterior edge or corner for side.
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

// frameLines maps each border side or corner mask to its glyph's [lineQuadrants].
type frameLines [allSides]quadrants

// linesOf returns the cached [frameLines] for frame.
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

// rim describes the border perimeter of a surface.
type rim struct {
	sides style.Side // Active border sides.

	// behind records, per side or corner, whether the unfilled part of a border
	// cell reveals the background behind the surface rather than the surface fill.
	behind [allSides + 1]bool
}

// rimOf computes the [rim] layout for border.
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
			// Centered lines are part of the surface when closing a box. A standalone top or
			// bottom rule sits outside the surface fill so the fill does not bleed past the rule.
			r.behind[side] = side&downSides != 0 && r.sides&acrossSides != acrossSides
			continue
		}
		r.behind[side] = q&outerQuadrants(side) == 0
	}
	return r
}

// at returns the border side or corner mask for (x, y) on box, or 0 if interior.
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
	// On a 1-row or 1-column box, prefer top over bottom and left over right.
	if side&style.Top != 0 {
		side &^= style.Bottom
	}
	if side&style.Left != 0 {
		side &^= style.Right
	}
	return side
}

// drawBorder renders s's border and title.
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
		return // Pixel Mode renders the rest of the border in the surface image.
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

// titleInset computes the default title offset from the edge, aligning the title
// with the surface's horizontal padding and keeping at least one cell from the corner.
func titleInset(s *surface) style.Dimension {
	side := s.style.Padding.Left
	if s.style.Border.TitleAlign == style.End {
		side = s.style.Padding.Right
	}
	cells, _ := side.Resolve(s.bounds.W)
	return style.Cells(max(cells, 1))
}

// drawLine renders the segment of border intersecting line.
func (b *brush) drawLine(s *surface, border *style.Border, line style.Rect) {
	b.setLine(s, border, line)
	b.stampLine(s, &b.strip, line, line.Point)
}

// setLine renders the segment of border intersecting line into b.strip.
func (b *brush) setLine(s *surface, border *style.Border, line style.Rect) {
	resize(&b.strip, line.Size)
	clear(b.strip.Cells)
	b.strip.Border(s.bounds.Add(style.Point{X: -line.X, Y: -line.Y}), *border)
}

// topLine caches a rendered top border row containing a title.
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

// maxTopLine caps the width of a cached titled top border.
const maxTopLine = 1024

// drawTopLine renders the visible segment of the top border, caching titled top
// rows on the node to avoid re-shaping the title each frame.
func (b *brush) drawTopLine(s *surface, border *style.Border, visible style.Rect) {
	line := visible
	line.H = 1
	if border.Title == "" {
		b.drawLine(s, border, line)
		return
	}
	if s.data == nil || s.bounds.W > maxTopLine {
		// Pad one column on each side so wide title glyphs crossing the clip boundary stay intact.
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

// stampLine composites border cells from drawn (anchored at at) into line on the canvas.
func (b *brush) stampLine(s *surface, drawn *graphics.Buffer, line style.Rect, at style.Point) {
	solid := isOpaque(s.fill)
	for y := line.Y; y < line.Bottom(); y++ {
		x := line.X
		if before := drawn.At(style.Point{X: x - at.X - 1, Y: y - at.Y}); isWide(&before) {
			x-- // Include the leading cell of a wide grapheme entering from the left.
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
			title := ink.Attrs.Has(style.Bold) // Border rendering uses bold exclusively for title cells.
			if s.fill == style.NoColor && s.style.Border.Frame == style.FramePad && blockQuadrants(glyph) != 0 {
				continue // FramePad half-blocks extend the surface fill; skip when unfilled.
			}
			if s.pictured {
				if !title {
					continue
				}
				// Draw the title on an opaque tab matching the surface fill over the pixel rim.
				behind, ink.BG = false, s.fill
			}
			if title && !s.lined {
				// Default border colors have low contrast, so use text ink when no explicit border color is set.
				if ink.FG = s.ink; behind {
					ink.FG = s.outer
				}
			}
			ink.FG = b.ink(ink.FG, s.dark)
			if solid && !title {
				ink.FG = b.over(ink.FG, s.fill, b.bg) // Blend against s.fill for a uniform border color regardless of backdrop.
			}
			if behind {
				ink.BG = b.beside(x, y, glyph)
				if !title && s.fill != style.NoColor && blockQuadrants(glyph) != 0 && s.fillsBlocks(side) {
					ink.FG = b.over(s.fill, ink.BG, b.bg) // Half-block acts as part of the surface fill.
					if b.colorless {
						glyph = edgeOf(glyph) // Replace filled half-blocks with thin edge lines on colorless terminals.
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

// edgeOf maps a half-block fill glyph to an edge line for colorless terminals.
// Corner blocks map to spaces because adjacent side lines terminate there.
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

// fillsBlocks reports whether block glyphs on side use the surface fill color
// instead of the border color. [style.FramePad] always uses the fill color;
// other frames do so only when side has no explicit border color.
func (s *surface) fillsBlocks(side style.Side) bool {
	return s.style.Border.Frame == style.FramePad || !s.isLined(side)
}

// isLined reports whether s's border specifies a color on side. Corners inherit their top or bottom edge.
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

// beside picks the background color for glyph at (x, y) by choosing whichever
// existing cell color (BG or FG of an existing block glyph) covers more of the
// quadrants left uncovered by glyph.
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
