package picture

import (
	"image"
	"math"

	"github.com/lotekrelay/matrix/internal/raster"
	"github.com/lotekrelay/matrix/style"
)

// quadrants maps U+2596..U+259F to 4-bit row-major quadrant coverage masks.
var quadrants = [...]uint8{4, 8, 1, 13, 9, 7, 11, 2, 6, 14}

// brailleDots maps each bit of a Unicode braille offset (0..7) to its 2x4 grid position.
var brailleDots = [8]image.Point{
	{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: 2}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 1, Y: 2}, {X: 0, Y: 3}, {X: 1, Y: 3},
}

// drawBlock draws cell-aligned glyphs (box drawing, blocks, quadrants,
// sextants, braille, and powerline caps) directly in pixel coordinates so
// adjacent cells meet without gaps. It returns false for other runes.
func (p *painter) drawBlock(cell image.Rectangle, r rune, c style.Color) bool {
	w, h := cell.Dx(), cell.Dy()
	part := func(x0, y0, x1, y1 int) {
		p.fill(image.Rect(x0, y0, x1, y1).Add(cell.Min), c)
	}
	switch {
	case r >= firstLine && r < firstLine+rune(len(lineArms)):
		p.drawLines(cell, r, c)
	case r == '▀':
		part(0, 0, w, h/2)
	case r == '▄':
		part(0, h/2, w, h)
	case r >= '▁' && r <= '█':
		part(0, h-blockEighths(h, int(r-'▁')+1), w, h)
	case r >= '▉' && r <= '▏':
		part(0, 0, blockEighths(w, int('▐'-r)), h)
	case r == '▐':
		part(w/2, 0, w, h)
	case r >= '░' && r <= '▓':
		p.fill(cell, c.Alpha(0.25*float64(r-'░'+1)))
	case r == '▔':
		part(0, 0, w, blockEighths(h, 1))
	case r == '▕':
		part(w-blockEighths(w, 1), 0, w, h)
	case r >= '▖' && r <= '▟':
		p.drawMosaic(cell, quadrants[r-'▖'], 2, c)
	case r >= 0x1FB00 && r <= 0x1FB3B:
		// Unicode sextants enumerate 6-bit masks 1..62, omitting 0x15 (left half) and 0x2A (right half).
		mask := uint8(r-0x1FB00) + 1
		if mask >= 0x15 {
			mask++
		}
		if mask >= 0x2A {
			mask++
		}
		p.drawMosaic(cell, mask, 3, c)
	case r >= 0x2800 && r <= 0x28FF:
		p.drawBraille(cell, uint8(r-0x2800), c)
	case r == '●':
		center := raster.Vec{X: float64(cell.Min.X) + float64(w)/2, Y: float64(cell.Min.Y) + float64(h)/2}
		raster.Fill(&p.fb.NRGBA, raster.Circle(center, max(2, float64(min(w, h))*0.3)), c)
	case r == '\uE0B6' || r == '\uE0B4':
		p.drawCap(cell, r == '\uE0B6', c)
	default:
		return false
	}
	return true
}

// blockEighths scales size by n/8 pixels, clamped to at least 1.
func blockEighths(size, n int) int {
	return max(1, size*n/8)
}

// drawMosaic fills the 2-by-rows subcells selected by mask.
func (p *painter) drawMosaic(cell image.Rectangle, mask uint8, rows int, c style.Color) {
	w, h := cell.Dx(), cell.Dy()
	for i := range 2 * rows {
		if mask>>i&1 != 0 {
			x, y := i%2, i/2
			p.fill(image.Rect(w*x/2, h*y/rows, w*(x+1)/2, h*(y+1)/rows).Add(cell.Min), c)
		}
	}
}

func (p *painter) drawBraille(cell image.Rectangle, mask uint8, c style.Color) {
	w, h := float64(cell.Dx()), float64(cell.Dy())
	radius := max(1.2, w*0.16)
	for i, dot := range brailleDots {
		if mask>>i&1 != 0 {
			center := raster.Vec{
				X: float64(cell.Min.X) + (float64(dot.X)+0.5)*w/2,
				Y: float64(cell.Min.Y) + (float64(dot.Y)+0.5)*h/4,
			}
			raster.Fill(&p.fb.NRGBA, raster.Circle(center, radius), c)
		}
	}
}

// drawCap draws a rounded powerline half-pill cap curving left or right.
func (p *painter) drawCap(cell image.Rectangle, left bool, c style.Color) {
	radius := float64(cell.Dy()) / 2
	x0, middle := float64(cell.Min.X), float64(cell.Min.Y)+radius
	if left {
		x0 = float64(cell.Max.X)
	}
	stretch := radius / float64(cell.Dx())
	p.shape(cell, c, func(x, y float64) float64 {
		return math.Hypot((x-x0)*stretch, y-middle) - radius
	})
}
