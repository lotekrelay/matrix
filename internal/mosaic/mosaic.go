// Package mosaic renders pixel framebuffers as terminal character cells for Text Mode.
package mosaic

import (
	"image"
	"math/bits"
	"sync"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/raster"
	"github.com/lotekrelay/matrix/style"
)

// maxSubcells is the maximum number of subcell pixels represented by a single character cell.
const maxSubcells = 8

// visibleAlpha is the minimum alpha for a pixel to be drawn in binary-visibility detail modes.
const visibleAlpha = 64

// Subcells returns the horizontal and vertical pixel resolution per cell for detail.
func Subcells(detail graphics.Detail) image.Point {
	switch detail {
	case graphics.DetailColor:
		return image.Pt(1, 2)
	case graphics.DetailShape:
		return image.Pt(2, 4)
	case graphics.DetailASCII:
		return image.Pt(1, 1)
	}
	return image.Pt(2, 2)
}

// Render converts fb into character cells in dst using the subcell mode
// selected by detail. If fb's dimensions do not match dst's cell size times
// [Subcells] for detail, Render scales fb to fit.
//
// Translucent pixels are blended over under; fully transparent regions retain
// under as the cell background. When under is [style.NoColor], default, or
// transparent, translucent pixels blend against the default dark background.
// All emitted non-transparent colors are opaque sRGB.
func Render(dst *graphics.Buffer, fb *graphics.Framebuffer, detail graphics.Detail, under style.Color) {
	if dst == nil || dst.Empty() {
		return
	}
	n := dst.W * dst.H
	if missing := n - len(dst.Cells); missing > 0 {
		dst.Cells = append(dst.Cells, make([]graphics.Cell, missing)...)
	}
	if fb == nil || fb.Rect.Empty() {
		for i := range dst.Cells[:n] {
			dst.Cells[i] = blank(under)
		}
		return
	}

	per := Subcells(detail)
	size := image.Pt(dst.W*per.X, dst.H*per.Y)
	src := &fb.NRGBA
	if src.Rect.Size() != size {
		scaled := scaledImages.Get().(*image.NRGBA)
		defer scaledImages.Put(scaled)
		raster.Resize(scaled, size.X, size.Y)
		raster.DrawImage(scaled, src, raster.FitFill)
		src = scaled
	}

	draw := (*tile).quadrants
	switch detail {
	case graphics.DetailColor:
		draw = (*tile).halves
	case graphics.DetailShape:
		draw = (*tile).dots
	case graphics.DetailASCII:
		draw = (*tile).letter
	}
	t := newTile(per, under)
	for y := range dst.H {
		row := src.Pix[src.PixOffset(src.Rect.Min.X, src.Rect.Min.Y+y*per.Y):]
		for x := range dst.W {
			cell := &dst.Cells[y*dst.W+x]
			if t.load(row[x*per.X*4:], src.Stride) {
				*cell = draw(&t)
			} else {
				*cell = blank(under)
			}
		}
	}
}

// scaledImages pools scratch images used when scaling a framebuffer to match dst.
var scaledImages = sync.Pool{New: func() any { return new(image.NRGBA) }}

type rgb [3]uint8

func (c rgb) color() style.Color {
	return style.RGB(c[0], c[1], c[2])
}

// distance returns the squared Euclidean distance between a and b in RGB space.
func distance(a, b rgb) int {
	dr, dg, db := int(a[0])-int(b[0]), int(a[1])-int(b[1]), int(a[2])-int(b[2])
	return dr*dr + dg*dg + db*db
}

// tile holds the row-major subcell pixels and background state for a single cell.
// Pixel subsets are represented as bitmasks indexed in row-major order.
type tile struct {
	per    image.Point // Subcell dimensions (width, height).
	n      int         // Total subcell count (per.X * per.Y).
	under  style.Color // Original cell background color.
	ground rgb         // Resolved RGB background used for alpha compositing.
	known  bool        // Reports whether ground matches the terminal's actual background.

	raw    [maxSubcells]rgb // Unblended source RGB channels.
	pixels [maxSubcells]rgb // Source pixels composited over ground.
	alpha  [maxSubcells]uint8
	clear  uint8 // Bitmask of fully transparent pixels (alpha == 0).
	opaque bool  // Reports whether every pixel has alpha 255.
}

func newTile(per image.Point, under style.Color) tile {
	t := tile{per: per, n: per.X * per.Y, under: under}
	kind := pack.KindOf(uint64(under))
	t.known = under != style.NoColor && kind != pack.ColorDefault && kind != pack.ColorTransparent
	ground := style.Color(chroma.DarkPage)
	if t.known {
		ground = under.BlendOver(ground)
	}
	c := ground.NRGBA()
	t.ground = rgb{c.R, c.G, c.B}
	return t
}

// load populates t from a cell-sized region at pix with the given row stride, reporting whether any pixel is visible.
func (t *tile) load(pix []uint8, stride int) bool {
	i, seen, solid := 0, uint8(0), uint8(255)
	t.clear = 0
	for y := range t.per.Y {
		for p := pix[y*stride:][:t.per.X*4]; len(p) >= 4; p = p[4:] {
			c, a := rgb{p[0], p[1], p[2]}, p[3]
			t.raw[i], t.alpha[i] = c, a
			switch a {
			case 255:
			case 0:
				c = t.ground
				t.clear |= 1 << i
			default:
				for ch, v := range c {
					c[ch] = uint8((uint32(v)*uint32(a) + uint32(t.ground[ch])*uint32(255-a) + 127) / 255)
				}
			}
			t.pixels[i] = c
			seen |= a
			solid &= a
			i++
		}
	}
	t.opaque = solid == 255
	return seen != 0
}

func blank(bg style.Color) graphics.Cell {
	return graphics.Cell{Ink: style.Ink{BG: bg}}
}

func glyph(text string, fg, bg style.Color) graphics.Cell {
	return graphics.Cell{Text: text, Width: 1, Ink: style.Ink{FG: fg, BG: bg}}
}

// halves renders a 1x2 tile using upper/lower half-block glyphs.
func (t *tile) halves() graphics.Cell {
	top, bottom := t.pixels[0].color(), t.pixels[1].color()
	switch {
	case t.clear == 1:
		return glyph("▄", bottom, t.under)
	case t.clear == 2:
		return glyph("▀", top, t.under)
	case top == bottom:
		return blank(top)
	}
	return glyph("▀", top, bottom)
}

var quadrantGlyphs = [16]string{
	"", "▘", "▝", "▀",
	"▖", "▌", "▞", "▛",
	"▗", "▚", "▐", "▜",
	"▄", "▙", "▟", "█",
}

// quadrants renders a 2x2 tile using quadrant block glyphs and two representative colors.
func (t *tile) quadrants() graphics.Cell {
	mask, fg, bg := t.split()
	switch mask {
	case 0:
		return blank(bg)
	case 1<<t.n - 1:
		return blank(fg)
	}
	return glyph(quadrantGlyphs[mask], fg, bg)
}

// dotGlyphs maps an 8-bit row-major 2x4 subcell mask to its Unicode braille character.
var dotGlyphs = func() (glyphs [256]string) {
	order := [maxSubcells]rune{0x01, 0x08, 0x02, 0x10, 0x04, 0x20, 0x40, 0x80}
	for mask := range glyphs {
		r := rune(0x2800)
		for i, dot := range order {
			if mask>>i&1 != 0 {
				r |= dot
			}
		}
		glyphs[mask] = string(r)
	}
	return glyphs
}()

// groundDistance is the squared RGB distance threshold for a pixel to appear as a braille dot against a known background.
const groundDistance = 400

// dots renders a 2x4 tile using Unicode braille patterns. For partially
// transparent tiles it lights dots that differ from the background; for opaque
// tiles it splits the pixels into two clusters and draws the minority as dots.
func (t *tile) dots() graphics.Cell {
	var mask uint8
	for i, c := range t.raw[:t.n] {
		if t.alpha[i] >= visibleAlpha && (!t.known || distance(c, t.ground) >= groundDistance) {
			mask |= 1 << i
		}
	}
	switch {
	case t.opaque:
		// Opaque cells carry their own background; lighting all pixels would turn
		// flat regions into dot grids, so draw only the smaller cluster as dots.
		part, fg, bg := t.partition()
		switch {
		case part == 0:
			return blank(bg)
		case bits.OnesCount8(part) > maxSubcells/2:
			return glyph(dotGlyphs[^part], bg, fg)
		}
		return glyph(dotGlyphs[part], fg, bg)
	case mask == 0:
		return blank(t.under)
	}
	return glyph(dotGlyphs[mask], mean(t.raw[:t.n], mask), t.under)
}

const letters = " .:-=+*#%@"

// letter renders a 1x1 tile as an ASCII character selected by pixel luminance.
func (t *tile) letter() graphics.Cell {
	if t.alpha[0] < visibleAlpha {
		return blank(t.under)
	}
	c := t.pixels[0]
	brightness := (299*int(c[0]) + 587*int(c[1]) + 114*int(c[2])) / 1000
	i := brightness * (len(letters) - 1) / 255
	if i == 0 {
		return blank(t.under)
	}
	return glyph(letters[i:i+1], c.color(), t.under)
}

// split partitions pixels into two colors like partition, preserving t.under as
// the background whenever one of the two clusters consists solely of transparent pixels.
func (t *tile) split() (mask uint8, fg, bg style.Color) {
	mask, fg, bg = t.partition()
	all := uint8(1)<<t.n - 1
	switch rest := all &^ mask; {
	case t.clear == 0:
	case fg == bg:
		return all &^ t.clear, fg, t.under
	case rest&^t.clear == 0:
		return mask, fg, t.under
	case mask&^t.clear == 0:
		return rest, bg, t.under
	}
	return mask, fg, bg
}

// minContrast is the squared RGB distance threshold required to split a tile into two colors.
const minContrast = 6

// partition clusters the tile's pixels around the two most distant pixels.
// Bits set in mask belong to fg; unset bits belong to bg. When no two pixels
// exceed minContrast, mask is 0 and both colors equal the overall mean.
func (t *tile) partition() (mask uint8, fg, bg style.Color) {
	pixels := t.pixels[:t.n]
	most := minContrast
	var a, b rgb
	for i, p := range pixels {
		for _, q := range pixels[i+1:] {
			if d := distance(p, q); d > most {
				most, a, b = d, p, q
			}
		}
	}
	if most > minContrast {
		for i, p := range pixels {
			if distance(p, b) < distance(p, a) {
				mask |= 1 << i
			}
		}
		if fg, bg = mean(pixels, mask), mean(pixels, ^mask); fg != bg {
			return mask, fg, bg
		}
	}
	all := mean(pixels, 1<<t.n-1)
	return 0, all, all
}

// mean returns the rounded average color of the pixels selected by mask. mask must have at least one bit set.
func mean(pixels []rgb, mask uint8) style.Color {
	var sum [3]uint32
	n := uint32(0)
	for i, c := range pixels {
		if mask>>i&1 != 0 {
			n++
			for ch, v := range c {
				sum[ch] += uint32(v)
			}
		}
	}
	for ch := range sum {
		sum[ch] = (sum[ch] + n/2) / n
	}
	return style.RGB(uint8(sum[0]), uint8(sum[1]), uint8(sum[2]))
}
