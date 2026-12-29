package picture

import (
	"image"
	"math"

	"github.com/lotekrelay/matrix/internal/raster"
	"github.com/lotekrelay/matrix/style"
)

// Stroke weights for Unicode box-drawing arms.
const (
	noLine = iota
	lightLine
	heavyLine
	doubleLine
)

// firstLine is the start of the Unicode Box Drawing block (U+2500).
const firstLine = '─'

// lineArms encodes arm weights for U+2500..U+257F as four 4-bit nibbles
// (up, right, down, left from high to low). Zero entries are arcs or diagonals.
var lineArms = [128]uint16{
	0x0101, 0x0202, 0x1010, 0x2020, 0x0101, 0x0202, 0x1010, 0x2020, // ─━│┃┄┅┆┇
	0x0101, 0x0202, 0x1010, 0x2020, 0x0110, 0x0210, 0x0120, 0x0220, // ┈┉┊┋┌┍┎┏
	0x0011, 0x0012, 0x0021, 0x0022, 0x1100, 0x1200, 0x2100, 0x2200, // ┐┑┒┓└┕┖┗
	0x1001, 0x1002, 0x2001, 0x2002, 0x1110, 0x1210, 0x2110, 0x1120, // ┘┙┚┛├┝┞┟
	0x2120, 0x2210, 0x1220, 0x2220, 0x1011, 0x1012, 0x2011, 0x1021, // ┠┡┢┣┤┥┦┧
	0x2021, 0x2012, 0x1022, 0x2022, 0x0111, 0x0112, 0x0211, 0x0212, // ┨┩┪┫┬┭┮┯
	0x0121, 0x0122, 0x0221, 0x0222, 0x1101, 0x1102, 0x1201, 0x1202, // ┰┱┲┳┴┵┶┷
	0x2101, 0x2102, 0x2201, 0x2202, 0x1111, 0x1112, 0x1211, 0x1212, // ┸┹┺┻┼┽┾┿
	0x2111, 0x1121, 0x2121, 0x2112, 0x2211, 0x1122, 0x1221, 0x2212, // ╀╁╂╃╄╅╆╇
	0x1222, 0x2122, 0x2221, 0x2222, 0x0101, 0x0202, 0x1010, 0x2020, // ╈╉╊╋╌╍╎╏
	0x0303, 0x3030, 0x0310, 0x0130, 0x0330, 0x0013, 0x0031, 0x0033, // ═║╒╓╔╕╖╗
	0x1300, 0x3100, 0x3300, 0x1003, 0x3001, 0x3003, 0x1310, 0x3130, // ╘╙╚╛╜╝╞╟
	0x3330, 0x1013, 0x3031, 0x3033, 0x0313, 0x0131, 0x0333, 0x1303, // ╠╡╢╣╤╥╦╧
	0x3101, 0x3303, 0x1313, 0x3131, 0x3333, 0x0000, 0x0000, 0x0000, // ╨╩╪╫╬╭╮╯
	0x0000, 0x0000, 0x0000, 0x0000, 0x0001, 0x1000, 0x0100, 0x0010, // ╰╱╲╳╴╵╶╷
	0x0002, 0x2000, 0x0200, 0x0020, 0x0201, 0x1020, 0x0102, 0x2010, // ╸╹╺╻╼╽╾╿
}

// lineDashes returns the dash count for dashed box-drawing runes, or 0 for solid lines.
func lineDashes(r rune) int {
	switch {
	case r >= '┄' && r <= '┇':
		return 3
	case r >= '┈' && r <= '┋':
		return 4
	case r >= '╌' && r <= '╏':
		return 2
	}
	return 0
}

// drawLines draws the box-drawing rune r into cell, aligning strokes to cell
// edges so neighboring box-drawing cells connect cleanly.
func (p *painter) drawLines(cell image.Rectangle, r rune, c style.Color) {
	arms := lineArms[r-firstLine]
	switch dashes := lineDashes(r); {
	case dashes != 0:
		p.drawDashes(cell, arms, dashes, c)
	case arms != 0:
		p.drawArms(cell, arms, c)
	case r <= '╰':
		p.drawArc(cell, r, c)
	default:
		p.drawDiagonals(cell, r, c)
	}
}

// span is a half-open pixel interval [from, to) along one cell axis.
type span struct{ from, to int }

// strokes returns the centered first and last stroke spans for weight across a
// cell dimension of size pixels. Both spans are equal except for doubleLine.
func (p *painter) strokes(weight, size int) (first, last span) {
	switch weight {
	case doubleLine:
		from := (size - 3*p.light) / 2
		return span{from, from + p.light}, span{from + 2*p.light, from + 3*p.light}
	case heavyLine:
		from := (size - p.heavy) / 2
		first = span{from, from + p.heavy}
	default:
		from := (size - p.light) / 2
		first = span{from, from + p.light}
	}
	return first, first
}

// drawArms renders the up, right, down, and left arms encoded in arms.
func (p *painter) drawArms(cell image.Rectangle, arms uint16, c style.Color) {
	up, right, down, left := int(arms>>12), int(arms>>8&15), int(arms>>4&15), int(arms&15)
	w, h := cell.Dx(), cell.Dy()
	across := func(weight, opposite int, forward bool) {
		p.eachStroke(weight, opposite, up, down, h, w, forward, func(along, thick span) {
			p.fill(image.Rect(along.from, thick.from, along.to, thick.to).Add(cell.Min), c)
		})
	}
	across(right, left, true)
	across(left, right, false)
	upright := func(weight, opposite int, forward bool) {
		p.eachStroke(weight, opposite, left, right, w, h, forward, func(along, thick span) {
			p.fill(image.Rect(thick.from, along.from, thick.to, along.to).Add(cell.Min), c)
		})
	}
	upright(down, up, true)
	upright(up, down, false)
}

// eachStroke invokes draw with the longitudinal and transverse spans for one
// arm of weight. When forward is true the arm extends to length; otherwise it
// extends to 0. before and after are the perpendicular arm weights on each
// side, and opposite is the opposing arm weight.
func (p *painter) eachStroke(weight, opposite, before, after, breadth, length int, forward bool,
	draw func(along, thick span)) {
	if weight == noLine {
		return
	}
	// near is the outer edge of a perpendicular branch first met coming from the
	// cell border; far is its opposite edge needed to close an outer corner.
	near := func(branch int) int {
		first, last := p.strokes(branch, length)
		if forward {
			return last.from
		}
		return first.to
	}
	far := func(branch int) int {
		first, last := p.strokes(branch, length)
		if forward {
			return first.from
		}
		return last.to
	}
	stroke := func(thick span, inner int) {
		if forward {
			draw(span{inner, length}, thick)
		} else {
			draw(span{0, inner}, thick)
		}
	}

	first, last := p.strokes(weight, breadth)
	if weight == doubleLine {
		// Each parallel stroke joins the branch on its own side or wraps around the branch on the opposite side.
		inner := func(side, other int) int {
			switch {
			case side != noLine:
				return near(side)
			case other != noLine:
				return far(other)
			}
			return length / 2
		}
		stroke(first, inner(before, after))
		stroke(last, inner(after, before))
		return
	}
	inner := length / 2
	switch {
	case opposite != noLine:
	case before == doubleLine && after == doubleLine:
		inner = near(doubleLine)
	case before != noLine && after != noLine:
		if inner = far(before); (far(after) < inner) == forward {
			inner = far(after)
		}
	case before != noLine || after != noLine:
		inner = far(max(before, after))
	}
	stroke(first, inner)
}

// drawDashes draws a horizontal or vertical box-drawing line split into dashes.
func (p *painter) drawDashes(cell image.Rectangle, arms uint16, dashes int, c style.Color) {
	upright := arms>>12 != noLine
	weight, length, breadth := int(arms&15), cell.Dx(), cell.Dy()
	if upright {
		weight, length, breadth = int(arms>>12), breadth, length
	}
	thick, _ := p.strokes(weight, breadth)
	for i := range dashes {
		from, to := length*i/dashes, length*(i+1)/dashes
		gap := max(1, (to-from)/3)
		from, to = from+gap/2, to-(gap-gap/2)
		r := image.Rect(from, thick.from, to, thick.to)
		if upright {
			r = image.Rect(thick.from, from, thick.to, to)
		}
		p.fill(r.Add(cell.Min), c)
	}
}

// drawArc draws a rounded box-drawing corner (╭, ╮, ╯, or ╰).
func (p *painter) drawArc(cell image.Rectangle, r rune, c style.Color) {
	toLeft, toTop := r == '╮' || r == '╯', r == '╯' || r == '╰'
	across, _ := p.strokes(lightLine, cell.Dx())
	down, _ := p.strokes(lightLine, cell.Dy())
	half := float64(p.light) / 2
	cx, cy := float64(cell.Min.X+across.from)+half, float64(cell.Min.Y+down.from)+half
	radius := float64(min(cell.Dx(), cell.Dy())) / 2
	p.shape(cell, c, func(x, y float64) float64 {
		// Mirror coordinates so the canonical arc opens right and down.
		if x -= cx; toLeft {
			x = -x
		}
		if y -= cy; toTop {
			y = -y
		}
		switch {
		case x >= radius:
			return math.Abs(y) - half
		case y >= radius:
			return math.Abs(x) - half
		}
		return math.Abs(math.Hypot(radius-x, radius-y)-radius) - half
	})
}

// drawDiagonals draws box-drawing diagonals (╱, ╲, ╳), extending endpoints
// beyond the clipped cell so strokes keep full width at the corners.
func (p *painter) drawDiagonals(cell image.Rectangle, r rune, c style.Color) {
	inside := p.fb.SubImage(cell).(*image.NRGBA)
	x0, y0 := float64(cell.Min.X), float64(cell.Min.Y)
	x1, y1 := float64(cell.Max.X), float64(cell.Max.Y)
	w, h := x1-x0, y1-y0
	if r != '╲' {
		raster.Stroke(inside, raster.Line(raster.Vec{X: x0 - w, Y: y1 + h}, raster.Vec{X: x1 + w, Y: y0 - h}),
			float64(p.light), c)
	}
	if r != '╱' {
		raster.Stroke(inside, raster.Line(raster.Vec{X: x0 - w, Y: y0 - h}, raster.Vec{X: x1 + w, Y: y1 + h}),
			float64(p.light), c)
	}
}
