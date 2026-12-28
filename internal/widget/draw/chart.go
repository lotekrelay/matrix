package draw

import (
	"image"
	"image/color"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// colors are what a chart is drawn in. All of them are settled for a scheme.
type colors struct {
	line, fill style.Color // The fill may be [style.NoColor].
	axis       style.Color // Its labels.
	grid       style.Color // Dots level with the labels.
	guide      style.Color // The line through the cursor.
	gap        style.Color // What the cursor says where there is no value.
	readout    style.Ink   // The value at the cursor.
}

// colorsOf returns the colors of a chart whose line is in line. An active one has the attention of the user.
func colorsOf(th *style.Theme, line, fill style.Color, active bool) colors {
	line, fill = resolved(th, line, th.FG), resolved(th, fill, th.BG)
	k := colors{
		line: line, fill: fill, axis: th.FGSecondary, grid: th.Border, guide: th.Border, gap: th.Warning,
	}
	if active {
		k.guide = th.FGSecondary
		k.readout = style.Ink{BG: line, FG: style.Color(chroma.InkOn(uint64(line))), Attrs: style.Bold}
	} else {
		k.readout.BG, k.readout.FG, _ = th.Paint(style.Surface{Material: style.Panel, Elevation: 3}, 0)
	}
	return k
}

// fillAt returns the color of the area below the line a share down of the way from the top. It fades towards the
// bottom.
func (k *colors) fillAt(down float64) style.Color {
	const fades = 0.68
	return k.fill.Alpha(float64(k.fill.NRGBA().A) / 255 * (1 - fades*down))
}

// glyphs are the characters of a chart.
type glyphs struct {
	line               func(mask uint8) string // Shows the dots of a cell, whose bits go down the left column first.
	grid, guide, point string
	thick              int // Rows of dots that are added to the line where a chart is high.
}

var (
	dotted = glyphs{line: func(mask uint8) string { return braille[mask] }, grid: "·", guide: "│", point: "●", thick: 1}
	plain  = glyphs{line: letterOf, grid: ".", guide: "|", point: "o"}
)

// braille are the characters with the dots of a mask.
var braille = func() (out [256]string) {
	order := [8]rune{0x01, 0x02, 0x04, 0x40, 0x08, 0x10, 0x20, 0x80}
	for mask := range out {
		r := rune(0x2800)
		for i, dot := range order {
			if mask>>i&1 != 0 {
				r |= dot
			}
		}
		out[mask] = string(r)
	}
	return out
}()

// letterOf returns the ASCII character that is the most like the dots of mask.
func letterOf(mask uint8) string {
	var middle [2]float64
	count, rows, sum := [2]int{}, uint8(0), 0
	for i := range 8 {
		if mask>>i&1 != 0 {
			side, row := i/dotRows, i%dotRows
			middle[side] += float64(row)
			count[side]++
			rows |= 1 << row
			sum += row
		}
	}
	if count[0] > 0 && count[1] > 0 {
		switch rise := middle[0]/float64(count[0]) - middle[1]/float64(count[1]); {
		case rise >= 1:
			return "/"
		case rise <= -1:
			return `\`
		}
	}
	const top, bottom = 1, 1 << (dotRows - 1)
	switch height := float64(sum) / float64(count[0]+count[1]); {
	case rows&top != 0 && rows&bottom != 0:
		return "|"
	case height < 0.75:
		return "'"
	case height > 2.25:
		return "."
	}
	return "-"
}

// thickRows is the number of rows from which on a chart has a thicker line.
const thickRows = 5

// drawCells draws all of a chart: the axis, the line and the cursor on value at, unless that is not among the values.
func (s *series) drawCells(b *graphics.Buffer, k *colors, g *glyphs, at int, gap string) {
	c := s.scaleIn(b.Size)
	room := c.chart()
	if room.Empty() {
		return
	}
	drawAxis(b, &c, k)
	cur := s.cursorAt(at, &c, gap)

	rows := room.H * dotRows
	inset := c.inset(rows)
	line := s.grid(2*room.W, rows-2*inset)
	thick := 0
	if room.H >= thickRows {
		thick = g.thick
	}
	ticks := c.ticks
	for y := range room.H {
		top := y*dotRows - inset
		level := len(ticks) > 0 && ticks[0].row == y
		if level {
			ticks = ticks[1:]
		}
		var area style.Color
		if k.fill != style.NoColor {
			area = k.fillAt(float64(y*dotRows) / float64(rows))
		}
		for x := range room.W {
			pair := line[2*x:][:2]
			mask := pair[0].dots(top, thick) | pair[1].dots(top, thick)<<dotRows
			cell := graphics.Cell{Width: 1}
			switch {
			case mask != 0:
				cell.Text, cell.FG = g.line(mask), k.line
			case cur.shown && x == cur.x:
				cell.Text, cell.FG = g.guide, k.guide
			case level && x%2 == 0:
				cell.Text, cell.FG = g.grid, k.grid
			}
			if area != style.NoColor {
				cell.BG = covered(area, pair[0].below(top)+pair[1].below(top))
			}
			if cell.Text != "" || cell.BG != style.NoColor {
				b.Set(style.Point{X: c.margin + x, Y: y}, cell)
			}
		}
	}
	if !cur.shown {
		return
	}
	if !cur.gap {
		b.Write(style.Point{X: c.margin + cur.x, Y: cur.y}, text.Span{
			Text: g.point, Ink: style.Ink{FG: k.line, Attrs: style.Bold},
		})
	}
	b.Write(cur.at.Add(style.Point{X: c.margin}), text.Span{Text: cur.label, Ink: k.inkOf(&cur)})
}

// inkOf returns the ink of the label of cur.
func (k *colors) inkOf(cur *cursor) style.Ink {
	ink := k.readout
	if cur.gap {
		ink = style.Ink{FG: k.gap, Attrs: style.Bold}
	}
	return ink
}

// drawAxis draws the labels of c, against the line.
func drawAxis(b *graphics.Buffer, c *scale, k *colors) {
	for _, t := range c.ticks {
		at := style.Point{X: c.margin - 1 - len(t.label), Y: t.row}
		b.Write(at, text.Span{Text: t.label, Ink: style.Ink{FG: k.axis}})
	}
}

// dots returns which of the four rows from top on the line covers, if it is made thick rows thicker.
func (c *column) dots(top, thick int) (mask uint8) {
	mask = c.stretch.dots(top, thick)
	for _, s := range c.before {
		mask |= s.dots(top, thick)
	}
	return mask
}

func (s stretch) dots(top, thick int) (mask uint8) {
	if s.bottom < s.top {
		return 0
	}
	for y := max(top, s.top); y <= min(top+dotRows-1, s.bottom+thick); y++ {
		mask |= 1 << (y - top)
	}
	return mask
}

// below returns how many of the four rows from top on are on the line or below it.
func (c *column) below(top int) int {
	first := c.top
	if c.bottom < c.top {
		return 0
	}
	for _, s := range c.before {
		first = min(first, s.top)
	}
	return min(max(top+dotRows-first, 0), dotRows)
}

// covered returns the background of a cell of which area covers some of the eight dots.
func covered(area style.Color, dots int) style.Color {
	switch dots {
	case 0:
		return style.NoColor
	case 2 * dotRows:
		return area
	}
	return area.Alpha(float64(area.NRGBA().A) / 255 * float64(dots) / (2 * dotRows))
}

// drawPixels draws the line of a chart, and what is level with the labels of c. The size of that is only known once the
// chart is on the screen. Until then it is empty.
func (s *series) drawPixels(fb *graphics.Framebuffer, k *colors, c *scale) {
	size := fb.Rect.Size()
	const (
		thin   = 8  // Pixels of a cell up to which nothing is finer than one.
		perPen = 10 // Those for each width of the pen.
	)
	pen, inset := 1.0, 0
	if c.size.H > 0 {
		inset = c.inset(size.Y)
		pen = max(pen, float64(size.Y)/float64(c.size.H)/perPen)
		if size.Y > thin*c.size.H {
			drawGrid(fb, k, c)
		}
	}
	inset = max(inset, int(pen/2))

	// Coordinates are of the middle of pixels, which the raster has halfway between whole numbers.
	const half = 0.5
	var line []graphics.Vec
	drawn := newStroke(size, pen)
	flush := func() {
		if k.fill != style.NoColor {
			fillBelow(fb, line, k)
		}
		for i := range line {
			drawn.add(line[max(i-1, 0)], line[i])
		}
		line = line[:0]
	}
	s.trace(size.X, size.Y-2*inset, func(x, y float64, start bool) {
		if start {
			flush()
		}
		line = append(line, graphics.Vec{X: x + half, Y: y + float64(inset) + half})
	})
	flush()
	drawn.paint(fb, k.line)
}

// stroke is a line of many pieces. They are put together before anything is painted, as each joint would be painted
// twice otherwise, which shows wherever a pixel is only covered in part.
type stroke struct {
	size   image.Point
	reach  float64 // How far from the middle of the line a pixel is not covered any longer.
	shares []uint8 // How much of each pixel is covered, row by row.
}

func newStroke(size image.Point, pen float64) *stroke {
	return &stroke{size: size, reach: pen/2 + 0.5, shares: make([]uint8, size.X*size.Y)}
}

// add adds the line from a to b, which is short from left to right.
func (s *stroke) add(a, b graphics.Vec) {
	d := graphics.Vec{X: b.X - a.X, Y: b.Y - a.Y}
	length := d.X*d.X + d.Y*d.Y
	left, right := int(min(a.X, b.X)-s.reach), int(max(a.X, b.X)+s.reach)
	top, bottom := int(min(a.Y, b.Y)-s.reach), int(max(a.Y, b.Y)+s.reach)
	for y := max(top, 0); y <= min(bottom, s.size.Y-1); y++ {
		row := s.shares[y*s.size.X:][:s.size.X]
		for x := max(left, 0); x <= min(right, s.size.X-1); x++ {
			dx, dy := float64(x)+0.5-a.X, float64(y)+0.5-a.Y
			if length > 0 {
				along := min(max((dx*d.X+dy*d.Y)/length, 0), 1)
				dx, dy = dx-along*d.X, dy-along*d.Y
			}
			if share := s.reach - math.Sqrt(dx*dx+dy*dy); share > 0 {
				row[x] = max(row[x], uint8(min(share, 1)*255))
			}
		}
	}
}

// paint lays the line over fb in the color c.
func (s *stroke) paint(fb *graphics.Framebuffer, c style.Color) {
	alpha := float64(c.NRGBA().A) / 255
	var covered [256]style.Color
	for share := range covered {
		covered[share] = c.Alpha(alpha * float64(share) / 255)
	}
	for i, share := range s.shares {
		if share > 0 {
			fb.Blend(i%s.size.X, i/s.size.X, covered[share])
		}
	}
}

// drawGrid draws dots level with the labels.
func drawGrid(fb *graphics.Framebuffer, k *colors, c *scale) {
	const apart = 6
	size := fb.Rect.Size()
	for _, t := range c.ticks {
		y := int((float64(t.row) + 0.5) * float64(size.Y) / float64(c.size.H))
		for x := 0; x < size.X; x += apart {
			fb.Set(x, y, k.grid)
		}
	}
}

// fillBelow fills the area between line and the bottom of fb.
func fillBelow(fb *graphics.Framebuffer, line []graphics.Vec, k *colors) {
	if len(line) == 0 {
		return
	}
	size := fb.Rect.Size()
	rows := make([]color.NRGBA, size.Y)
	for y := range rows {
		rows[y] = k.fillAt(float64(y) / float64(size.Y)).NRGBA()
	}
	i := 0
	for x := int(line[0].X); x < size.X && float64(x) <= line[len(line)-1].X; x++ {
		at := float64(x) + 0.5
		for i+1 < len(line) && line[i+1].X < at {
			i++
		}
		from, to := line[i], line[min(i+1, len(line)-1)]
		top := from.Y
		if to.X > from.X {
			top += (to.Y - from.Y) * min(max((at-from.X)/(to.X-from.X), 0), 1)
		}
		first := max(int(math.Floor(top)), 0)
		for y := first; y < size.Y; y++ {
			c := rows[y]
			if y == first {
				c.A = uint8(float64(c.A) * (float64(first+1) - max(top, 0)))
			}
			fb.SetNRGBA(x, y, c)
		}
	}
}
