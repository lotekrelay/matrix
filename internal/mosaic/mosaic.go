// Package mosaic shows pixels as characters, for Text Mode.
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

// maxSubcells is the most pixels that a cell shows.
const maxSubcells = 8

// visibleAlpha is the alpha from which on a pixel counts for details that show it or leave it out.
const visibleAlpha = 64

// Subcells returns how many pixels of a framebuffer one cell shows across and down for a detail.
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

// Render shows fb as characters: it fills dst, whose size is the number of cells, favoring what detail says. An fb that
// does not have the size that [Subcells] asks for is scaled to it.
//
// under is the background that translucent pixels lie over, or [style.NoColor]. A cell keeps it wherever fb is
// transparent. Where it is not known, or the terminal's own, translucent pixels are mixed with the color that stands in
// for that. All other colors in dst are opaque sRGB.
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

// scaledImages holds the memory for framebuffers that have to be scaled.
var scaledImages = sync.Pool{New: func() any { return new(image.NRGBA) }}

// rgb is an opaque color.
type rgb [3]uint8

func (c rgb) color() style.Color {
	return style.RGB(c[0], c[1], c[2])
}

// distance returns the square of the distance between two colors.
func distance(a, b rgb) int {
	dr, dg, db := int(a[0])-int(b[0]), int(a[1])-int(b[1]), int(a[2])-int(b[2])
	return dr*dr + dg*dg + db*db
}

// tile is the pixels of one cell, row by row, and what they lie over. A set of its pixels is a mask with a bit for
// each.
type tile struct {
	per    image.Point // Pixels across and down.
	n      int         // Pixels in all.
	under  style.Color // Background of the cell, as it is given.
	ground rgb         // The same to compute with.
	known  bool        // Whether ground is what the terminal shows there.

	raw    [maxSubcells]rgb // The pixels without their alpha.
	pixels [maxSubcells]rgb // The pixels over ground.
	alpha  [maxSubcells]uint8
	clear  uint8 // The pixels that are transparent.
	opaque bool  // Whether every pixel is opaque.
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

// load reads the pixels at the start of pix, whose rows are stride bytes apart. It reports whether any of them shows.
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

// blank returns a cell that is bg all over.
func blank(bg style.Color) graphics.Cell {
	return graphics.Cell{Ink: style.Ink{BG: bg}}
}

func glyph(text string, fg, bg style.Color) graphics.Cell {
	return graphics.Cell{Text: text, Width: 1, Ink: style.Ink{FG: fg, BG: bg}}
}

// halves draws one pixel above the other.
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

// quadrants draws two by two pixels in the two colors that suit them best.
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

// dotGlyphs are the braille patterns, by the pixels that have a dot.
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

// groundDistance is the square of how far a pixel has to be from the background to show as a dot on it.
const groundDistance = 400

// dots draws a dot for each pixel that stands out from the background, all in one color. Where the pixels hide the
// background, they are what stands out from each other.
func (t *tile) dots() graphics.Cell {
	var mask uint8
	for i, c := range t.raw[:t.n] {
		if t.alpha[i] >= visibleAlpha && (!t.known || distance(c, t.ground) >= groundDistance) {
			mask |= 1 << i
		}
	}
	switch {
	case t.opaque:
		// The cell is part of a picture with a background of its own. A dot for every pixel would lose the lines in it
		// and turn what is flat into a screen of dots, so only the pixels of the color that has fewer of them are dots.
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

// letter draws the one pixel of a cell as a character that is the denser the brighter it is.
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

// split divides the pixels into two colors as partition does, but leaves the background of the cell as it is where one
// of the two consists of transparent pixels.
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

// minContrast is the square of how far apart two pixels have to be to get a color each.
const minContrast = 6

// partition sorts the pixels by which of the two that differ most they are nearer to. The mask has those near the
// second, whose mean is fg; bg is that of the others. If all are much the same, the mask is empty and both colors are
// the mean of all.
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

// mean returns the average color of the pixels in mask, which has to have one.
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
