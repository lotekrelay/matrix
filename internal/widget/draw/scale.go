package draw

import (
	"math"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Axis layout thresholds: place at most maxTicks labels spaced by tickRows,
// and show the axis only when the chart is at least minTickRows tall and the
// axis margin uses at most 1/axisShare of the total width.
const (
	tickRows    = 3
	maxTicks    = 5
	minTickRows = 3
	axisShare   = 6
)

// dotRows is the number of vertical subpixel dot rows per terminal cell.
const dotRows = 4

// scale describes the cell layout of a chart: an optional left y-axis margin
// and the remaining plot area on the right. Tick values correspond to the
// vertical midpoint of their rows.
type scale struct {
	size   style.Size // total chart size in cells, including the axis margin
	margin int        // axis width in columns, or 0 when the axis is hidden
	ticks  []tick
}

// tick is a single y-axis label placed at a cell row.
type tick struct {
	row   int
	label string
}

// scaleIn computes the axis layout and tick labels for s within size cells.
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
		row, down := size.H/2, 0.5 // Center the single tick when all values are equal.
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

// chart returns the plot area dimensions excluding the left axis margin.
func (c *scale) chart() style.Size { return style.Size{W: c.size.W - c.margin, H: c.size.H} }

// inset returns the vertical margin reserved above and below the line out of
// dots total vertical units. When an axis is shown, half a cell is reserved at
// each end so the series extrema align with the top and bottom tick labels.
func (c *scale) inset(dots int) int {
	if c.margin == 0 {
		return 0
	}
	return dots / (2 * c.size.H)
}

// Scientific notation thresholds: values with magnitude >= largeValue or
// requiring more than maxDigits decimal places switch to %g formatting.
const (
	largeValue = 1e7
	maxDigits  = 6
)

// decimals returns the number of decimal places needed to distinguish axis tick
// values, or ok=false when scientific notation should be used instead.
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

// label formats v as an axis tick using consistent precision across all ticks.
func (s *series) label(v float64) string {
	n, ok := s.decimals()
	if !ok {
		return strconv.FormatFloat(v, 'g', 3, 64)
	}
	return unsigned(strconv.FormatFloat(v, 'f', n, 64))
}

// reading formats v for the cursor readout with extra precision and trailing
// zeros trimmed.
func (s *series) reading(v float64) string {
	const more = 2
	n, ok := s.decimals()
	if !ok {
		return strconv.FormatFloat(v, 'g', maxDigits, 64)
	}
	out := strconv.FormatFloat(v, 'f', n+more, 64)
	return unsigned(strings.TrimSuffix(strings.TrimRight(out, "0"), "."))
}

// unsigned strips a leading minus sign from formatted zero values (such as "-0.0").
func unsigned(number string) string {
	if strings.Trim(number, "-0.") == "" {
		return strings.TrimPrefix(number, "-")
	}
	return number
}

// cursor holds the cell-space placement of a chart cursor and its readout.
type cursor struct {
	shown bool
	x     int         // chart-relative column of the vertical guide
	y     int         // chart-relative row of the data point
	gap   bool        // true when the selected value is non-finite
	label string      // formatted readout text, or "" if it does not fit
	at    style.Point // chart-relative origin of label
}

// cursorAt computes cursor placement for value index i within c, displaying gap
// when the value is non-finite.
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
	case room.H == 1: // Place the label beside the point on whichever side has more space.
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

// indexAt returns the value index nearest to chart column x in a plot of width cells.
func (s *series) indexAt(x, width int) int {
	last := len(s.values) - 1
	switch {
	case x <= 0:
		return 0
	case x >= width-1:
		return last
	}
	// Map from the midpoint of cell x's two subpixel dot columns back to a value index.
	return int(math.Round((float64(x)*2 + 0.5) / float64(width*2-1) * float64(last)))
}
