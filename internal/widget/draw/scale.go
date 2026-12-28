package draw

import (
	"math"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// An axis takes a row for a label every tickRows rows, up to maxTicks of them. It shows if there are minTickRows rows,
// and if its labels take up no more than one part in axisShare of the width.
const (
	tickRows    = 3
	maxTicks    = 5
	minTickRows = 3
	axisShare   = 6
)

// dotRows is how many rows of dots a cell has.
const dotRows = 4

// scale is how a series lies in a number of cells: an axis on the left, if there is room for one, and the line on the
// right. The values at the ticks are those in the middle of their rows, which is where a label is read.
type scale struct {
	size   style.Size // All cells, with the axis.
	margin int        // Columns of the axis, or 0 without one.
	ticks  []tick
}

// tick is a label on an axis.
type tick struct {
	row   int
	label string
}

// scaleIn returns the scale of s in size cells.
func (s *series) scaleIn(size style.Size) scale {
	c := scale{size: size}
	if size.H < minTickRows || s.lo > s.hi {
		return c
	}
	count := min(maxTicks, max(2, 1+(size.H-1)/tickRows))
	if s.lo == s.hi {
		count = 1
	}
	ticks, widest := make([]tick, count), 0
	for i := range ticks {
		row, down := size.H/2, 0.5 // The line through equal values is in this row.
		if count > 1 {
			row = i * (size.H - 1) / (count - 1)
			down = float64(row) / float64(size.H-1)
		}
		ticks[i] = tick{row, s.label((1-down)*s.hi + down*s.lo)}
		widest = max(widest, len(ticks[i].label))
	}
	if (widest+1)*axisShare <= size.W {
		c.margin, c.ticks = widest+1, ticks
	}
	return c
}

// chart returns the cells that the line is in, next to the axis.
func (c *scale) chart() style.Size { return style.Size{W: c.size.W - c.margin, H: c.size.H} }

// inset returns how many of all rows of dots stay empty above and below the line. With an axis that is half a cell, so
// that both ends of the range are level with their labels.
func (c *scale) inset(dots int) int {
	if c.margin == 0 {
		return 0
	}
	return dots / (2 * c.size.H)
}

// The values beyond which a number is written with an exponent, and the digits it has then.
const (
	largeValue = 1e7
	maxDigits  = 6
)

// decimals returns how many decimals tell the values along the axis apart, or false if that takes an exponent.
func (s *series) decimals() (n int, ok bool) {
	most := max(math.Abs(s.lo), math.Abs(s.hi))
	if most >= largeValue {
		return 0, false
	}
	step := (s.hi - s.lo) / (maxTicks - 1)
	if step == 0 {
		if step = most; step == 0 {
			return 0, true
		}
	}
	n = max(0, int(math.Ceil(-math.Log10(step)))+1)
	return n, n <= maxDigits
}

// label returns v as the axis has it, with the same decimals as all others.
func (s *series) label(v float64) string {
	n, ok := s.decimals()
	if !ok {
		return strconv.FormatFloat(v, 'g', 3, 64)
	}
	return unsigned(strconv.FormatFloat(v, 'f', n, 64))
}

// reading returns v as the cursor has it, with more digits than the axis but none that say nothing.
func (s *series) reading(v float64) string {
	const more = 2
	n, ok := s.decimals()
	if !ok {
		return strconv.FormatFloat(v, 'g', maxDigits, 64)
	}
	out := strconv.FormatFloat(v, 'f', n+more, 64)
	return unsigned(strings.TrimSuffix(strings.TrimRight(out, "0"), "."))
}

// unsigned returns number without a minus if it is zero.
func unsigned(number string) string {
	if strings.Trim(number, "-0.") == "" {
		return strings.TrimPrefix(number, "-")
	}
	return number
}

// cursor is where the cursor is in the cells of a chart.
type cursor struct {
	shown bool
	x     int         // Column of the guide.
	y     int         // Row of the point, if there is one.
	gap   bool        // There is no value here, and so no point.
	label string      // What to read there, or "" if there is no room for it.
	at    style.Point // Where the label begins.
}

// cursorAt returns the cursor on value i, with the word gap in place of a value where there is none.
func (s *series) cursorAt(i int, c *scale, gap string) cursor {
	room := c.chart()
	if i < 0 || i >= len(s.values) || room.Empty() {
		return cursor{}
	}
	inset := c.inset(room.H * dotRows)
	x, y, ok := s.position(i, 2*room.W, room.H*dotRows-2*inset)
	k := cursor{shown: true, x: int(math.Round(x)) / 2, y: (room.H - 1) / 2, gap: !ok}
	if k.label = " " + gap + " "; ok {
		k.y = (int(math.Round(y)) + inset) / dotRows
		k.label = " " + s.reading(s.values[i]) + " "
	}
	width := text.Width(k.label)
	switch {
	case width > room.W || room.H == 1 && 2*width > room.W:
		k.label = ""
	case room.H == 1: // Next to the point, on the side that has more room.
		if k.at.X = k.x + 1; k.x >= room.W/2 {
			k.at.X = k.x - width
		}
	default:
		k.at = style.Point{X: min(max(k.x-width/2, 0), room.W-width), Y: k.y}
		switch {
		case k.gap:
		case k.y > 0:
			k.at.Y--
		default:
			k.at.Y++
		}
	}
	return k
}

// indexAt returns the value whose cursor is in column x of a chart that is width cells wide, or the one nearest to it.
func (s *series) indexAt(x, width int) int {
	last := len(s.values) - 1
	switch {
	case x <= 0:
		return 0
	case x >= width-1:
		return last
	}
	// The cursor is in one of the two columns of dots in a cell. This is the middle between them.
	return int(math.Round((float64(x)*2 + 0.5) / float64(width*2-1) * float64(last)))
}
