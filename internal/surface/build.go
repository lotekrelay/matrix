package surface

import (
	"encoding/binary"
	"hash/maphash"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// key tells the images of surfaces apart.
type key struct {
	look   Look
	opaque bool
	ground uint64 // Hash of the backgrounds behind them, if they are opaque.
}

// imageSet is the images of the parts of a surface, in the order of cut.parts.
type imageSet [4]drawing

type drawing struct {
	pixels *graphics.Framebuffer
	hash   uint64
	opaque bool
}

func newDrawing(fb *graphics.Framebuffer) drawing {
	d := drawing{pixels: fb, opaque: true}
	var h maphash.Hash
	h.SetSeed(seed)
	maphash.WriteComparable(&h, fb.Rect.Max)
	_, _ = h.Write(fb.Pix)
	d.hash = max(h.Sum64(), 1)
	for i := 3; d.opaque && i < len(fb.Pix); i += 4 {
		d.opaque = fb.Pix[i] == 255
	}
	return d
}

func (s imageSet) bytes() (n int) {
	for _, d := range s {
		if d.pixels != nil {
			n += len(d.pixels.Pix)
		}
	}
	return n
}

// Images of surfaces at rest are likely to be needed again. Those of others have a cache of their own, so that they do
// not take the place of these.
var (
	lasting = cache[key, imageSet]{limit: 64 << 20, size: imageSet.bytes}
	passing = cache[key, imageSet]{limit: 24 << 20, size: imageSet.bytes}
)

var seed = maphash.MakeSeed()

// ground is the cells behind a surface.
type ground struct {
	cells *graphics.Buffer
	at    style.Point // Where the element is in them.
	page  style.Color
	even  bool   // Whether all of those behind its images have the same background.
	hash  uint64 // The same for the same backgrounds.

	darkest, brightest [3]float64 // The least and the most of each channel.
}

func newGround(cells *graphics.Buffer, at style.Point, page style.Color, parts []style.Rect) *ground {
	g := &ground{cells: cells, at: at, page: page, even: true}
	var h maphash.Hash
	h.SetSeed(seed)
	var first, last, raw style.Color
	started := false
	for _, r := range parts {
		for y := r.Y; y < r.Bottom(); y++ {
			for x := r.X; x < r.Right(); x++ {
				if bg := g.background(x, y); !started || bg != raw {
					raw, last = bg, g.shown(bg)
					rgb := rgbOf(last)
					if !started {
						started, first = true, last
						g.darkest, g.brightest = rgb, rgb
					}
					for ch, v := range rgb {
						g.darkest[ch], g.brightest[ch] = min(g.darkest[ch], v), max(g.brightest[ch], v)
					}
				}
				g.even = g.even && last == first
				var b [8]byte
				binary.LittleEndian.PutUint64(b[:], uint64(last))
				_, _ = h.Write(b[:])
			}
		}
	}
	if g.hash = h.Sum64(); g.even {
		g.hash = uint64(first)
		g.page = first
	}
	return g
}

// background returns the background of the cell at (x, y) from the corner of the element.
func (g *ground) background(x, y int) style.Color {
	return g.cells.At(g.at.Add(style.Point{X: x, Y: y})).BG
}

// shown returns the color that a background is seen in.
func (g *ground) shown(bg style.Color) style.Color {
	if isUnset(bg) {
		return g.page
	}
	n := bg.BlendOver(g.page).NRGBA()
	return style.RGB(n.R, n.G, n.B)
}

// under returns the color behind an image in the cell at (x, y) from the corner of the element.
func (g *ground) under(x, y int) [3]float64 {
	if g.even {
		return rgbOf(g.page)
	}
	return rgbOf(g.shown(g.background(x, y)))
}

// builder draws the images of a surface.
type builder struct {
	look   *Look
	cut    *cut
	ground *ground // What is behind them, or nil if they show it through.
	shader *shader
}

// preparePart returns the function that draws the part of the surface in a rectangle of cells.
func (b *builder) preparePart() func(style.Rect) *graphics.Framebuffer {
	if b.look.Size.H == 1 {
		return b.drawEnd
	}
	darkest := rgbOf(b.look.Page)
	brightest := darkest
	if b.ground != nil {
		darkest, brightest = b.ground.darkest, b.ground.brightest
	}
	b.shader = newShader(b.look, b.cut, darkest, brightest)
	return b.drawEdge
}

// drawEdge draws a side of a surface of several rows.
func (b *builder) drawEdge(part style.Rect) *graphics.Framebuffer {
	s, cell, area := b.shader, b.look.Cell, b.cut.area
	fb := graphics.NewFramebuffer(part.W*cell.X, part.H*cell.Y)
	w, h := fb.Rect.Dx(), fb.Rect.Dy()
	x0, y0 := (part.X-area.X)*cell.X, (part.Y-area.Y)*cell.Y

	// The middle of a long side is the same all along, so one line of pixels does for it: that at from, up to to.
	fromX, toX, fromY, toY := w, w, h, h
	if part.W == area.W {
		fromX, toX = b.even(s.padX+float64(h), cell.X, w, 0, w)
	} else {
		fromY, toY = b.even(s.padY+float64(w), cell.Y, area.H*cell.Y, y0, h)
	}
	for y := range h {
		row := fb.Pix[y*fb.Stride:][:w*4]
		if y > fromY && y < toY {
			copy(row, fb.Pix[fromY*fb.Stride:])
			continue
		}
		var behind *[3]float64
		var under [3]float64
		draw := func(from, to int) {
			for x := from; x < to; x++ {
				if b.ground != nil && (x%cell.X == 0 || x == from) {
					under = b.ground.under(part.X+x/cell.X, part.Y+y/cell.Y)
					behind = &under
				}
				k := s.at(float64(x0+x)+0.5, float64(y0+y)+0.5)
				k.put(row[x*4:], behind)
			}
		}
		draw(0, min(fromX+1, w))
		if fromX < w {
			line := row[fromX*4 : toX*4]
			for done := 4; done < len(line); done *= 2 {
				copy(line[done:], line[:done])
			}
			draw(toX, w)
		}
	}
	return fb
}

// even returns the range of pixels in the middle of a side where nothing changes along it, or n for both if there is
// none. The side is total pixels long, and the image has n of them from start on. inwards is how far it reaches from
// the edge of the area at most, and cell is the size of a cell along the side.
func (b *builder) even(inwards float64, cell, total, start, n int) (from, to int) {
	s := b.shader
	margin := int(math.Ceil(inwards + s.radius + s.spread + float64(cell) + 4))
	from, to = max(0, margin-start), min(n, total-margin-start)
	if b.ground != nil && !b.ground.even || to <= from+4 {
		return n, n
	}
	return from, to
}

// smallWidth is the most cells of a surface of one row that is a button with nothing but an icon.
const smallWidth = 3

// drawEnd draws the round end of a surface of one row. It has nothing but the fill in it, so that no line shows between
// it and the cells next to it.
func (b *builder) drawEnd(part style.Rect) *graphics.Framebuffer {
	cell := b.look.Cell
	fb := graphics.NewFramebuffer(cell.X, cell.Y)
	w, h := float64(cell.X), float64(cell.Y)
	right := part.X > 0
	width := w * 0.90 // How much of the cell the end takes up.
	if b.look.Radius == style.RadiusSM && b.look.Size.W <= smallWidth {
		width = w * 0.55 // That makes a square.
	}
	half := h / 2
	stretch := half / max(1, width)
	radius := h * 0.26 // Of the corners of RadiusSM, which leave a straight side between them.

	var behind *[3]float64
	if b.ground != nil {
		under := b.ground.under(part.X, part.Y)
		behind = &under
	}
	fill := premultiplied(b.look.Fill)
	for y := range cell.Y {
		for x := range cell.X {
			// From the side where the cells begin.
			px, py := float64(x)+0.5, float64(y)+0.5-half
			if !right {
				px = w - px
			}
			var d float64
			if b.look.Radius == style.RadiusSM {
				d = corner(px-(width-radius), math.Abs(py)-(half-radius), radius)
			} else {
				d = math.Hypot(px*stretch, py) - half
			}
			k := ink{through: 1}
			k.overPremultiplied(&fill, unit(0.5-d))
			k.put(fb.Pix[y*fb.Stride+x*4:], behind)
		}
	}
	return fb
}
