package surface

import (
	"encoding/binary"
	"hash/maphash"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// key uniquely identifies a cached surface imageSet.
type key struct {
	look   Look
	opaque bool
	ground uint64 // Background hash when opaque is true.
}

// imageSet holds the rendered edge framebuffers in cut.parts order.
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

// Static surfaces are cached separately from animated or varied-background
// surfaces so transient frames do not evict steady-state entries.
var (
	lasting = cache[key, imageSet]{limit: 64 << 20, size: imageSet.bytes}
	passing = cache[key, imageSet]{limit: 24 << 20, size: imageSet.bytes}
)

var seed = maphash.MakeSeed()

// ground samples the background cells behind an opaque surface's edge images.
type ground struct {
	cells *graphics.Buffer
	at    style.Point // Element origin in cells.
	page  style.Color
	even  bool   // True when all sampled cells share one background color.
	hash  uint64 // Deterministic hash of the sampled cell backgrounds.

	darkest, brightest [3]float64 // Per-channel min and max across sampled backgrounds.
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

// background returns the cell background at (x, y) relative to the element's top-left corner.
func (g *ground) background(x, y int) style.Color {
	return g.cells.At(g.at.Add(style.Point{X: x, Y: y})).BG
}

// shown resolves bg to an opaque RGB color composited over g.page.
func (g *ground) shown(bg style.Color) style.Color {
	if isUnset(bg) {
		return g.page
	}
	n := bg.BlendOver(g.page).NRGBA()
	return style.RGB(n.R, n.G, n.B)
}

// under returns the normalized RGB background at (x, y) relative to the element's top-left corner.
func (g *ground) under(x, y int) [3]float64 {
	if g.even {
		return rgbOf(g.page)
	}
	return rgbOf(g.shown(g.background(x, y)))
}

// builder renders the edge framebuffers for a single surface.
type builder struct {
	look   *Look
	cut    *cut
	ground *ground // Sampled background cells for opaque rendering, or nil for transparent output.
	shader *shader
}

// preparePart initializes rendering state and returns the per-part draw function.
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

// drawEdge renders one edge strip of a multi-row surface.
func (b *builder) drawEdge(part style.Rect) *graphics.Framebuffer {
	s, cell, area := b.shader, b.look.Cell, b.cut.area
	fb := graphics.NewFramebuffer(part.W*cell.X, part.H*cell.Y)
	w, h := fb.Rect.Dx(), fb.Rect.Dy()
	x0, y0 := (part.X-area.X)*cell.X, (part.Y-area.Y)*cell.Y

	// Along a uniform middle span [from, to), render one pixel column or row and duplicate it.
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

// even returns the pixel span [from, to) along an edge strip where output is
// uniform and can be duplicated, or (n, n) if none exists. The full side is
// total pixels long, this strip spans n pixels starting at start, inwards is
// the maximum distance from the area boundary, and cell is the cell size along the side.
func (b *builder) even(inwards float64, cell, total, start, n int) (from, to int) {
	s := b.shader
	margin := int(math.Ceil(inwards + s.radius + s.spread + float64(cell) + 4))
	from, to = max(0, margin-start), min(n, total-margin-start)
	if b.ground != nil && !b.ground.even || to <= from+4 {
		return n, n
	}
	return from, to
}

// smallWidth is the maximum cell width for a compact single-row icon button.
const smallWidth = 3

// drawEnd renders one rounded end cap of a single-row surface using only the
// fill color so it blends cleanly into the adjacent text cells.
func (b *builder) drawEnd(part style.Rect) *graphics.Framebuffer {
	cell := b.look.Cell
	fb := graphics.NewFramebuffer(cell.X, cell.Y)
	w, h := float64(cell.X), float64(cell.Y)
	right := part.X > 0
	width := w * 0.90 // Cap width within the cell.
	if b.look.Radius == style.RadiusSM && b.look.Size.W <= smallWidth {
		width = w * 0.55 // Narrower cap to give compact icon buttons square proportions.
	}
	half := h / 2
	stretch := half / max(1, width)
	radius := h * 0.26 // Corner radius for RadiusSM, leaving a flat vertical edge between corners.

	var behind *[3]float64
	if b.ground != nil {
		under := b.ground.under(part.X, part.Y)
		behind = &under
	}
	fill := premultiplied(b.look.Fill)
	for y := range cell.Y {
		for x := range cell.X {
			// Measure px outward from the inner edge adjacent to the fill cells.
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
