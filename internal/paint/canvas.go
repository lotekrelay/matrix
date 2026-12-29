package paint

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// canvas is a cell grid paired with color resolution and image layers.
// Empty cells and the trailing cell of a wide grapheme have empty text and zero width.
// Incoming colors must be resolved via [tones]; stored cell colors are opaque.
type canvas struct {
	graphics.Buffer
	tones
	sheet

	region style.Rect // Active repaint bounds; wide graphemes never straddle its left or right edges.
	clip   style.Rect // Active clip rectangle within region.
	cut    style.Side // Edges of region crossed by a clipped wide grapheme.
}

// resize sets b to size, reusing its backing slice without clearing cell contents.
func resize(b *graphics.Buffer, size style.Size) {
	size.W, size.H = max(size.W, 0), max(size.H, 0)
	n := size.W * size.H
	if cap(b.Cells) < n {
		b.Cells = make([]graphics.Cell, n)
	}
	b.Size, b.Cells = size, b.Cells[:n]
}

func (c *canvas) whole() style.Rect { return style.Rect{Size: c.Size} }

// clipTo restricts drawing to the intersection of r and the active region.
func (c *canvas) clipTo(r style.Rect) { c.clip = r.Intersect(c.region) }

func (c *canvas) row(y int) []graphics.Cell { return c.Cells[y*c.W : (y+1)*c.W] }

func isWide(cell *graphics.Cell) bool { return cell.Width == 2 }

// reachesAcross reports whether a wide grapheme starts at column x-1 and extends into column x.
func reachesAcross(row []graphics.Cell, x int) bool {
	return x > 0 && x < len(row) && isWide(&row[x-1])
}

// split clears both cells of a wide grapheme straddling the boundary before column x, preserving their backgrounds.
func split(row []graphics.Cell, x int) {
	if reachesAcross(row, x) {
		row[x-1] = graphics.Cell{Ink: style.Ink{BG: row[x-1].BG}}
		row[x] = graphics.Cell{Ink: style.Ink{BG: row[x].BG}}
	}
}

// open prepares r for repainting over page. It expands r until no wide grapheme
// or image straddles its boundary, removes intersecting images, fills r with page,
// and returns the expanded region.
func (c *canvas) open(r style.Rect, page style.Color) style.Rect {
	r = r.Intersect(c.whole())
	for grown := true; grown; {
		all := c.around(r)
		grown = all != r
		r = all
		for y := r.Y; y < r.Bottom(); y++ {
			row := c.row(y)
			if reachesAcross(row, r.X) {
				r.X, r.W, grown = r.X-1, r.W+1, true
			}
			if reachesAcross(row, r.Right()) {
				r.W, grown = r.W+1, true
			}
		}
	}
	c.cutImages(r)
	c.region, c.clip, c.cut, c.short = r, r, 0, style.Rect{}
	c.fill(r, page)
	return r
}

// isShort reports whether drawing overflowed the active region due to a clipped wide grapheme or image.
func (c *canvas) isShort() bool { return c.cut != 0 || !c.short.Empty() }

// grow returns the active region expanded to cover any clipped wide graphemes and images.
func (c *canvas) grow() style.Rect {
	r := c.region
	if c.cut.Has(style.Left) {
		r.X, r.W = r.X-1, r.W+1
	}
	if c.cut.Has(style.Right) {
		r.W++
	}
	return r.Union(c.short)
}

// fill clears cells in r and sets their background to bg (opaque or [style.NoColor]).
func (c *canvas) fill(r style.Rect, bg style.Color) {
	r = r.Intersect(c.clip)
	if r.Empty() {
		return
	}
	c.cutImages(r)
	blank := graphics.Cell{Ink: style.Ink{BG: inCell(bg)}}
	var first []graphics.Cell
	for y := r.Y; y < r.Bottom(); y++ {
		row := c.row(y)
		split(row, r.X)
		split(row, r.Right())
		row = row[r.X:r.Right()]
		if first != nil {
			copy(row, first)
			continue
		}
		first = row
		for i := range row {
			row[i] = blank
		}
	}
}

// cover clears text in r and composites bg over existing cell backgrounds.
func (c *canvas) cover(r style.Rect, bg style.Color) {
	switch {
	case bg == style.NoColor || opacity(bg) == 0:
		return
	case opacity(bg) == 255:
		c.fill(r, bg)
		return
	}
	r = r.Intersect(c.clip)
	if c.kind == ImagesOver {
		c.cutImages(r) // Images above cells would obscure the new fill.
	} else {
		c.tintImages(r, bg)
	}
	for y := r.Y; y < r.Bottom(); y++ {
		row := c.row(y)
		split(row, r.X)
		split(row, r.Right())
		row = row[r.X:r.Right()]
		for i := range row {
			row[i] = graphics.Cell{Ink: style.Ink{BG: c.over(bg, row[i].BG, c.bg)}}
		}
	}
}

// wipe clears text and attributes in r while preserving cell backgrounds.
func (c *canvas) wipe(r style.Rect) {
	r = r.Intersect(c.clip)
	for y := r.Y; y < r.Bottom(); y++ {
		row := c.row(y)
		split(row, r.X)
		split(row, r.Right())
		row = row[r.X:r.Right()]
		for i := range row {
			row[i] = graphics.Cell{Ink: style.Ink{BG: row[i].BG}}
		}
	}
}

// veil blends tint over backgrounds, foregrounds, underlines, and images in r.
func (c *canvas) veil(r style.Rect, tint style.Color) {
	switch {
	case tint == style.NoColor || opacity(tint) == 0:
		return
	case opacity(tint) == 255:
		c.fill(r, tint)
		return
	}
	r = r.Intersect(c.clip)
	c.tintImages(r, tint)
	for y := r.Y; y < r.Bottom(); y++ {
		row := c.row(y)[r.X:max(r.X, r.Right())]
		for i := range row {
			ink := &row[i].Ink
			ink.BG = c.over(tint, ink.BG, c.bg)
			if row[i].Text == "" && ink.Underline <= style.UnderlineNone && ink.Attrs == 0 {
				continue
			}
			ink.FG = c.over(tint, ink.FG, c.fg)
			if ink.UnderlineColor != style.NoColor {
				ink.UnderlineColor = c.over(tint, ink.UnderlineColor, c.fg)
			}
		}
	}
}

// put writes a grapheme of width cells at (x, y). If clipped to fewer than width
// columns or given a fully transparent foreground, it writes blank cells instead.
// When ink.BG is [style.NoColor], the existing cell background is preserved.
func (c *canvas) put(x, y int, grapheme string, width int, ink *style.Ink) {
	clip := &c.clip
	if y < clip.Y || y >= clip.Bottom() {
		return
	}
	from, to := max(x, clip.X), min(x+width, clip.Right())
	if from >= to {
		return
	}
	row := c.row(y)
	if to-from < width {
		if x < c.region.X {
			c.cut |= style.Left
		}
		if x+width > c.region.Right() {
			c.cut |= style.Right
		}
	}
	split(row, from)
	split(row, to)
	if len(c.images) > 0 && (c.kind == ImagesOver || ink.BG != style.NoColor && opacity(ink.BG) > 0) {
		c.cutImages(style.Rect{Point: style.Point{X: from, Y: y}, Size: style.Size{W: to - from, H: 1}})
	}
	cell := graphics.Cell{Ink: *ink}
	under := row[from].BG
	if ink.BG == style.NoColor {
		cell.BG = under
	} else {
		cell.BG = inCell(c.over(ink.BG, under, c.bg))
	}
	switch opacity(ink.FG) {
	case 255:
		cell.FG = inCell(ink.FG)
	case 0:
		row[from] = graphics.Cell{Ink: style.Ink{BG: cell.BG}}
		if to-from == 2 {
			row[from+1] = row[from]
		}
		return
	default:
		cell.FG = c.over(ink.FG, cell.BG, c.bg)
	}
	if line := ink.UnderlineColor; line != style.NoColor {
		cell.UnderlineColor = inCell(c.over(line, cell.BG, c.bg))
	}
	if to-from == 2 {
		row[from+1] = cell
	}
	if to-from == width && grapheme != " " {
		cell.Text, cell.Width = grapheme, width
	}
	row[from] = cell
}

// write draws s starting at (x, y) up to the right clip edge and returns the next column.
func (c *canvas) write(x, y int, s string, ink *style.Ink) int {
	end := c.clip.Right()
	for state := -1; s != "" && x < end; {
		if s[0] >= ' ' && s[0] < 0x7f && (len(s) == 1 || s[1] < 0x80) {
			if x >= c.clip.X {
				c.put(x, y, s[:1], 1, ink)
			}
			s, state = s[1:], -1
			x++
			continue
		}
		var cluster string
		var width int
		cluster, s, width, state = uni.NextCluster(s, state)
		if width <= 0 || cluster[0] < ' ' {
			continue
		}
		width = min(width, 2)
		c.put(x, y, cluster, width, ink)
		x += width
	}
	return x
}

// stamp copies cells from b onto c at origin p, resolving colors for the active
// scheme. Cells without a foreground inherit fg; cells without a background keep
// the existing canvas background.
func (c *canvas) stamp(b *graphics.Buffer, p style.Point, fg style.Color, dark bool) {
	r := style.Rect{Point: p, Size: b.Size}.Intersect(c.clip)
	for y := r.Y; y < r.Bottom(); y++ {
		at := style.Point{X: r.X - p.X, Y: y - p.Y}
		if before := b.At(style.Point{X: at.X - 1, Y: at.Y}); before.Width == 2 && before.Text != "" {
			at.X-- // Include the leading cell of a wide grapheme whose trailing half enters the clip.
		}
		for at.X < r.Right()-p.X {
			cell := b.At(at)
			text, width := cell.Text, cell.Width
			switch {
			case text == "" || text[0] < ' ' || text[0] == 0x7f:
				text, width = " ", 1
			case width != 1 && width != 2:
				text, _, width, _ = uni.NextCluster(text, -1)
				if width = min(width, 2); width <= 0 {
					text, width = " ", 1
				}
			}
			ink := cell.Ink
			ink.BG = c.ground(ink.BG, dark)
			if ink.FG = c.ink(ink.FG, dark); ink.FG == style.NoColor {
				ink.FG = fg
			}
			ink.UnderlineColor = c.ink(ink.UnderlineColor, dark)
			if width == 2 && at.X+1 == b.W {
				text, width = " ", 1
			}
			c.put(p.X+at.X, y, text, width, &ink)
			at.X += width
		}
	}
}
