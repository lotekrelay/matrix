package picture

import (
	"image"
	"math"

	"github.com/lotekrelay/matrix/internal/raster"
	"github.com/lotekrelay/matrix/style"
)

// quadrants are the characters from U+2596 on, by the quarters of the cell that they fill: one bit each, row by row.
var quadrants = [...]uint8{4, 8, 1, 13, 9, 7, 11, 2, 6, 14}

// brailleDots are the places of the dots of a braille pattern, by the bits of its number.
var brailleDots = [8]image.Point{
	{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: 2}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 1, Y: 2}, {X: 0, Y: 3}, {X: 1, Y: 3},
}

// drawBlock draws r into cell if it is a character that has to fit its cell exactly, for a picture or a frame to have
// no gaps. It reports false for any other one.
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
		// Sextants are in the order of the sixths that they fill, without the left and the right half.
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

// blockEighths returns how many pixels n eighths of size are. It is always at least one.
func blockEighths(size, n int) int {
	return max(1, size*n/8)
}

// drawMosaic fills the parts of cell that are in mask, of which there are two in each row.
func (p *painter) drawMosaic(cell image.Rectangle, mask uint8, rows int, c style.Color) {
	w, h := cell.Dx(), cell.Dy()
	for i := range 2 * rows {
		if mask>>i&1 != 0 {
			x, y := i%2, i/2
			p.fill(image.Rect(w*x/2, h*y/rows, w*(x+1)/2, h*(y+1)/rows).Add(cell.Min), c)
		}
	}
}

// drawBraille draws the dots in mask.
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

// drawCap draws the round end of a bar, which bulges to the left or to the right.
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
