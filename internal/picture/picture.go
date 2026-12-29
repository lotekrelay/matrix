// Package picture renders a terminal screen of cells, images, and a caret into a pixel framebuffer.
package picture

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/text/unicode/norm"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/raster"
	"github.com/lotekrelay/matrix/style"
)

// Default terminal foreground and background colors when Screen omits them.
const (
	defaultFG style.Color = 0xECEFF4
	defaultBG             = style.Color(chroma.DarkPage)
)

// defaultCell is the fallback cell size in pixels when Screen.Cell is unset.
var defaultCell = image.Pt(10, 20)

// Screen describes a terminal frame to render into pixels.
type Screen struct {
	Cells  *graphics.Buffer
	Images []Image     // Layered images drawn back-to-front above or below text.
	Caret  Caret       // Text caret configuration.
	Cell   image.Point // Cell dimensions in pixels; defaults to 10x20.
	FG     style.Color // Default text color; defaults to light gray on dark.
	BG     style.Color // Default background color; defaults to the dark page background.
}

// Image places a pixel framebuffer onto a [Screen].
type Image struct {
	Pixels *graphics.Framebuffer
	Rect   style.Rect      // Destination cell rectangle.
	Source image.Rectangle // Source crop rectangle in pixels; empty renders the full image.
	Under  bool            // Draw behind text (above cell backgrounds) when true.
}

// Caret configures the text cursor rendered on a [Screen].
type Caret struct {
	Visible bool
	At      style.Point
	Shape   style.CaretShape // Defaults to block when unset.
	Color   style.Color      // Defaults to Screen.FG when unset.
}

// Render rasterizes s into a pixel framebuffer. It is safe for concurrent use.
func Render(s Screen) *graphics.Framebuffer {
	if s.Cells == nil || s.Cells.Empty() {
		return graphics.NewFramebuffer(0, 0)
	}
	if s.Cell.X <= 0 {
		s.Cell.X = defaultCell.X
	}
	if s.Cell.Y <= 0 {
		s.Cell.Y = defaultCell.Y
	}
	light := max(1, s.Cell.Y/14)
	p := painter{
		fb:    graphics.NewFramebuffer(s.Cells.W*s.Cell.X, s.Cells.H*s.Cell.Y),
		cell:  s.Cell,
		light: light,
		heavy: max(light+1, s.Cell.Y/8),
	}
	p.bg = opaque(s.BG, defaultBG)
	p.fg = opaque(s.FG, defaultFG)

	p.drawBackgrounds(s.Cells)
	for i := range s.Images {
		if s.Images[i].Under {
			p.drawImage(&s.Images[i], s.Cells.Size)
		}
	}
	p.drawText(s.Cells)
	for i := range s.Images {
		if !s.Images[i].Under {
			p.drawImage(&s.Images[i], s.Cells.Size)
		}
	}
	if s.Caret.Visible && (style.Rect{Size: s.Cells.Size}).Contains(s.Caret.At) {
		p.drawCaret(&s.Caret)
	}
	return p.fb
}

// painter holds per-frame rendering state for an opaque output framebuffer.
type painter struct {
	fb           *graphics.Framebuffer
	cell         image.Point
	fg, bg       style.Color
	light, heavy int // Light and heavy box-drawing stroke widths in pixels.
}

// opaque resolves c as an opaque sRGB color composited over other, substituting other when c is unset or default.
func opaque(c, other style.Color) style.Color {
	if kind := pack.KindOf(uint64(c)); c == style.NoColor || kind == pack.ColorDefault {
		c = other
	}
	n := c.BlendOver(other).NRGBA()
	return style.RGB(n.R, n.G, n.B)
}

// colors resolves the effective foreground and background colors for ink.
func (p *painter) colors(ink *style.Ink) (fg, bg style.Color) {
	bg = opaque(ink.BG, p.bg)
	fg = p.fg
	if ink.FG != style.NoColor && ink.FG != style.DefaultColor {
		fg = opaque(ink.FG, bg)
	}
	if ink.Attrs.Has(style.Reverse) {
		fg, bg = bg, fg
	}
	if ink.Attrs.Has(style.Dim) {
		fg = style.Mix(fg, bg, 0.4)
	}
	return fg, bg
}

// area returns the pixel rectangle for n horizontal cells at the given cell coordinate.
func (p *painter) area(at style.Point, n int) image.Rectangle {
	x, y := at.X*p.cell.X, at.Y*p.cell.Y
	return image.Rect(x, y, x+n*p.cell.X, y+p.cell.Y)
}

func (p *painter) drawBackgrounds(cells *graphics.Buffer) {
	p.fb.Clear(p.bg)
	for y := range cells.H {
		// Coalesce adjacent cells with identical backgrounds into a single fill.
		from, shown := 0, p.bg
		flush := func(to int) {
			if shown != p.bg {
				p.fill(p.area(style.Point{X: from, Y: y}, to-from), shown)
			}
		}
		for x := range cells.W {
			c := cells.At(style.Point{X: x, Y: y})
			if _, bg := p.colors(&c.Ink); bg != shown {
				flush(x)
				from, shown = x, bg
			}
		}
		flush(cells.W)
	}
}

func (p *painter) drawText(cells *graphics.Buffer) {
	for y := range cells.H {
		for x := 0; x < cells.W; {
			at := style.Point{X: x, Y: y}
			c := cells.At(at)
			n := 1
			if c.Width == 2 && c.Text != "" && x+1 < cells.W {
				n = 2
			}
			p.drawCell(p.area(at, n), &c)
			x += n
		}
	}
}

func (p *painter) drawCell(area image.Rectangle, c *graphics.Cell) {
	fg, _ := p.colors(&c.Ink)
	if c.Text != "" && c.Text != " " {
		p.drawCluster(area, c.Text, c.Attrs, fg)
	}
	if c.Underline > style.UnderlineNone {
		line := fg
		if c.UnderlineColor != style.NoColor && c.UnderlineColor != style.DefaultColor {
			line = opaque(c.UnderlineColor, p.bg)
		}
		p.drawUnderline(area, c.Underline, line.Alpha(ruleAlpha))
	}
	if c.Attrs.Has(style.Strikethrough) {
		top := area.Min.Y + p.cell.Y/2
		p.fill(image.Rect(area.Min.X, top, area.Max.X, top+p.light), fg.Alpha(ruleAlpha))
	}
}

// ruleAlpha softens underline and strikethrough strokes so they do not overpower thin glyph stems.
const ruleAlpha = 0.86

// drawUnderline draws an underline across area, anchoring patterned styles to
// framebuffer coordinates so they continue across adjacent cells.
func (p *painter) drawUnderline(area image.Rectangle, kind style.Underline, c style.Color) {
	thick := p.light
	top := area.Max.Y - max(thick, p.cell.Y/10)
	line := func(x0, x1, y int) {
		p.fill(image.Rect(x0, y, x1, y+thick), c)
	}
	switch kind {
	case style.UnderlineDouble:
		top = area.Max.Y - thick
		line(area.Min.X, area.Max.X, top)
		line(area.Min.X, area.Max.X, top-2*thick)
	case style.UnderlineCurly:
		swing, half := max(1, float64(p.cell.Y)/16), max(1, float64(p.cell.Y)/14)/2
		middle := float64(area.Max.Y) - swing - half
		area.Min.Y = area.Max.Y - int(math.Ceil(2*(swing+half)))
		turn := 2 * math.Pi / float64(p.cell.X)
		p.shape(area, c, func(x, y float64) float64 {
			return math.Abs(y-middle-swing*math.Sin(turn*x)) - half
		})
	case style.UnderlineDotted, style.UnderlineDashed:
		period, on := 2*thick, thick
		if kind == style.UnderlineDashed {
			period, on = p.cell.X, max(1, p.cell.X*3/5)
		}
		for x := area.Min.X - area.Min.X%period; x < area.Max.X; x += period {
			line(max(x, area.Min.X), min(x+on, area.Max.X), top)
		}
	default:
		line(area.Min.X, area.Max.X, top)
	}
}

func (p *painter) drawCaret(caret *Caret) {
	c := opaque(caret.Color, p.fg)
	area := p.area(caret.At, 1)
	h := p.cell.Y
	switch caret.Shape {
	case style.CaretBar:
		area.Min.Y, area.Max.Y = area.Min.Y+h/10, area.Max.Y-h/10
		area.Max.X = area.Min.X + max(2, p.cell.X/5)
		c = c.Alpha(0.92)
	case style.CaretUnderline:
		area.Min.Y = area.Max.Y - max(2, h/10)
		c = c.Alpha(0.92)
	default:
		area.Min.Y, area.Max.Y = area.Min.Y+h/12, area.Max.Y-h/12
		c = c.Alpha(0.55) // Keep the underlying glyph readable.
	}
	p.fill(area, c)
}

// drawImage clips img to the screen bounds and draws it into p.fb.
func (p *painter) drawImage(img *Image, size style.Size) {
	shown := img.Rect.Intersect(style.Rect{Size: size})
	if img.Pixels == nil || img.Pixels.Rect.Empty() || shown.Empty() {
		return
	}
	src := image.Rectangle{Max: img.Pixels.Rect.Size()}
	if part := img.Source.Intersect(src); !part.Empty() {
		src = part
	}
	if shown != img.Rect {
		src.Min.X, src.Max.X = cut(src.Min.X, src.Dx(), shown.X-img.Rect.X, shown.W, img.Rect.W)
		src.Min.Y, src.Max.Y = cut(src.Min.Y, src.Dy(), shown.Y-img.Rect.Y, shown.H, img.Rect.H)
	}
	from := img.Pixels.SubImage(src.Add(img.Pixels.Rect.Min))
	area := image.Rect(shown.X*p.cell.X, shown.Y*p.cell.Y, shown.Right()*p.cell.X, shown.Bottom()*p.cell.Y)
	raster.DrawImage(p.fb.SubImage(area).(*image.NRGBA), from, raster.FitFill)
}

// cut maps a sub-range [skip, skip+n) out of all cells onto the pixel interval
// [start, start+size), guaranteeing at least one pixel.
func cut(start, size, skip, n, all int) (from, to int) {
	from = min(skip*size/all, size-1)
	to = max((skip+n)*size/all, from+1)
	return start + from, start + to
}

// fill blends c over the pixel rectangle r.
func (p *painter) fill(r image.Rectangle, c style.Color) {
	if r.Empty() {
		return
	}
	raster.Fill(&p.fb.NRGBA, raster.Rect(
		raster.Vec{X: float64(r.Min.X), Y: float64(r.Min.Y)},
		raster.Vec{X: float64(r.Max.X), Y: float64(r.Max.Y)},
	), c)
}

// shape renders an anti-aliased signed-distance field over r using color c.
// distance returns negative values inside the shape and positive values outside.
func (p *painter) shape(r image.Rectangle, c style.Color, distance func(x, y float64) float64) {
	r = r.Intersect(p.fb.Rect)
	ink := c.NRGBA()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := p.fb.Pix[p.fb.PixOffset(r.Min.X, y):]
		for x := r.Min.X; x < r.Max.X; x++ {
			share := min(max(0.5-distance(float64(x)+0.5, float64(y)+0.5), 0), 1)
			blend(row[(x-r.Min.X)*4:], ink, uint8(share*float64(ink.A)+0.5))
		}
	}
}

// blend alpha-composites c with alpha a over the opaque RGB pixel at pix[:3].
func blend(pix []uint8, c color.NRGBA, a uint8) {
	if a == 0 {
		return
	}
	px, top, below := pix[:3:3], uint32(a), uint32(255-a)
	px[0] = uint8((uint32(c.R)*top + uint32(px[0])*below + 127) / 255)
	px[1] = uint8((uint32(c.G)*top + uint32(px[1])*below + 127) / 255)
	px[2] = uint8((uint32(c.B)*top + uint32(px[2])*below + 127) / 255)
}

// drawCluster renders a normalized grapheme cluster (base rune plus combining marks) into area.
func (p *painter) drawCluster(area image.Rectangle, text string, attrs style.Attr, c style.Color) {
	for i, r := range norm.NFC.String(text) {
		switch {
		case i > 0 && !isMark(r):
			return // Stop at non-mark continuation runes (e.g., ZWJ sequences) that require shaping.
		case i > 0 || !p.drawBlock(area, r, c):
			p.drawGlyph(area, r, attrs, c)
		}
	}
}

func (p *painter) drawGlyph(area image.Rectangle, r rune, attrs style.Attr, c style.Color) {
	g := glyphs.get(glyphKey{r: r, bold: attrs.Has(style.Bold), cell: p.cell, width: area.Dx()})
	if g.w == 0 {
		return
	}
	ink := c.NRGBA()
	baseline := area.Min.Y + g.baseline
	for row := range g.h {
		y := baseline + g.y + row
		if y < 0 || y >= p.fb.Rect.Max.Y {
			continue
		}
		x, rest := area.Min.X+g.x, 0
		if attrs.Has(style.Italic) {
			// Apply a 0.2 horizontal shear around half the cap height in 1/256-pixel fixed point.
			shift := (2*(baseline-y) - g.capitals) * 256 / 10
			x, rest = x+shift>>8, shift&0xFF
		}
		pix := p.fb.Pix[y*p.fb.Stride:][:p.fb.Rect.Max.X*4]
		before := 0
		for i := range g.w + 1 {
			covered := 0
			if i < g.w {
				covered = int(g.alpha[row*g.w+i])
			}
			a := (covered*(256-rest) + before*rest) >> 8
			before = covered
			if at := x + i; at >= 0 && at < p.fb.Rect.Max.X {
				blend(pix[at*4:], ink, uint8(a))
			}
		}
	}
}
