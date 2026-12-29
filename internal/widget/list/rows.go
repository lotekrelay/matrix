package list

import (
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// printedRows is how many rows are printed at the most of a pane without a height, where nothing scrolls.
const printedRows = 4096

// window is a range of rows: those from start up to end.
type window struct{ start, end int }

// view is the rows that are drawn. Until the pane has been laid out that is a guess.
type view struct {
	window
	laid bool
}

// renderRows returns the rows of p that show, in a box as high as all of them.
func renderRows(c *state.Ctx, p *pane) element.Node {
	m := p.mem
	version, settle := state.UseReducer(c, func(n, by int) int { return n + by }, 0)
	p.settle = settle
	screen := state.Use(c, app.Viewport)
	width := 0
	if p.custom {
		width = state.Use(c, state.Select(element.WatchLayout(m.host), func(l element.Layout) int {
			return max(l.Content.W-barCells, 0)
		}))
		if width == 0 {
			width = screen.W
		}
	}
	at := places{groups: p.groups}
	at.heights = state.UseMemo(c, func() *heights { return m.measure(p, width) }, state.On(p.basis, p.rows, width))
	if n := len(p.groups); n > 0 && p.rows == 0 {
		at.groups = nil
	}

	head := state.Use(c, state.Select(element.WatchLayout(m.stuck), func(l element.Layout) int { return l.Bounds.H }))
	var shown view
	if p.Height == style.Auto && runtime.Of(c).Static() {
		shown.end = min(p.rows, printedRows)
	} else {
		shown = state.Use(c, state.Select(element.WatchLayout(m.host), func(l element.Layout) view {
			if l.Bounds.Empty() {
				return view{window: p.guess(&at, screen)}
			}
			// Only what nothing around the pane cuts off is in view.
			start := l.Content.Y + m.stuck.Current.Layout().Bounds.H
			top, bottom := max(l.Visible.Y-start, 0), min(l.Visible.Bottom(), l.Content.Bottom())-start
			return view{at.window(l.Scroll.Y+top, bottom-top, p.overscan), true}
		}))
	}

	state.UseLayoutEffect(c, func() state.Cleanup {
		if m.width != width {
			clear(m.known)
		}
		m.places, m.plain, m.width, m.shown = at, p.plain, width, shown.window
		if m.first, m.last = "", ""; p.rows > 0 {
			m.first, m.last = p.key(0), p.key(p.rows-1)
		}
		return nil
	}, state.On(at.heights, p.basis, shown))
	state.UseLayoutEffect(c, func() state.Cleanup {
		m.keepPlace(p)
		return nil
	}, state.On(version))
	state.UseEffect(c, func() state.Cleanup {
		m.top = at.row(m.host.Current.Layout().Scroll.Y)
		return nil
	}, state.OnCommit)
	state.UseEffect(c, func() state.Cleanup {
		if p.onRange != nil && shown.laid && shown != m.told {
			m.told = shown
			p.onRange(shown.start, shown.end)
		}
		return nil
	}, state.On(shown))

	made := make(map[int]*element.Element, shown.end-shown.start)
	rows := func(from, to int) []element.Node {
		nodes := make([]element.Node, 0, to-from)
		for i := from; i < to; i++ {
			row := p.made[i]
			if row == nil {
				row = widget.Render("Row", p.key(i), renderRow, rowProps{
					pane: p, row: i, selected: i == p.at, hint: i == 0 && p.at < 0,
				})
			}
			made[i] = row
			nodes = append(nodes, row)
		}
		return nodes
	}
	defer func() { p.made = made }()

	// The half line that ends the last row is one more than the rows count for.
	if len(at.groups) == 0 {
		return widget.Host("Rows", widget.Props{Style: style.Style{FlexShrink: style.Off, Padding: style.Edges{
			Top: style.Cells(at.line(shown.start)), Bottom: style.Cells(at.total() - at.start(shown.end) + p.pad),
		}}}, rows(shown.start, shown.end)...)
	}
	if shown.start == shown.end {
		return widget.Host("Rows", widget.Props{Style: style.Style{
			FlexShrink: style.Off, Height: style.Cells(at.total() + p.pad),
		}})
	}
	first, last := at.groupOf(shown.start), at.groupOf(shown.end-1)
	var sections []element.Node
	for g := first; g <= last; g++ {
		from, to := at.groups[g].first, p.rows
		if g+1 < len(at.groups) {
			to = at.groups[g+1].first
		}
		start, end := max(from, shown.start), min(to, shown.end)
		sections = append(sections, p.section(g, head, style.Edges{
			Top: style.Cells(at.start(start) - at.start(from)), Bottom: style.Cells(at.start(to) - at.start(end)),
		}, rows(start, end)))
	}
	return widget.Host("Rows", widget.Props{Style: style.Style{FlexShrink: style.Off, Padding: style.Edges{
		Top: style.Cells(at.top(first)), Bottom: style.Cells(at.total() - at.top(last+1) + p.pad),
	}}}, sections...)
}

// section returns a group with some of its rows, and with the space of the others before and after them. Its heading
// stays in view for as long as any of it does, below the head lines that stay at the top of the pane.
func (p *pane) section(g, head int, space style.Edges, rows []element.Node) element.Node {
	title := p.groups[g].title
	var heading element.Node
	if title != "" {
		heading = widget.Host("Heading", widget.Props{Style: style.Style{
			Position: style.PositionSticky, Top: style.Cells(head), ZIndex: 1,
			Height: 1, FlexShrink: style.Off, Padding: style.Edges{Left: style.Cells(1 + p.pad), Right: 1 + barCells},
			Ink: style.Ink{BG: p.ground},
		}}, widget.Line(title, style.Ink{FG: p.theme.FGSecondary, Attrs: style.Bold}))
	}
	look := style.Style{FlexShrink: style.Off}
	if g > 0 {
		look.Margin.Top = style.Cells(p.gap)
	}
	return widget.Host("Group", widget.Props{Key: strconv.Itoa(g), Role: "group", Label: title, Style: look}, heading,
		widget.Host("Rows", widget.Props{Style: style.Style{FlexShrink: style.Off, Padding: space}}, rows...))
}

// guess returns the rows to draw while nobody knows how high the pane is: as many as it can have at the most, from
// where it starts.
func (p *pane) guess(at *places, screen style.Size) window {
	height := screen.H
	for _, d := range [...]style.Dimension{p.Height, p.MaxHeight} {
		if n, ok := d.Resolve(screen.H); ok {
			height = min(height, max(n, 1))
		}
	}
	top := 0
	if p.follow {
		top = at.total() - height
	}
	return at.window(top, height, p.overscan)
}

// window returns the rows in the given lines, and overscan more on both sides.
func (p *places) window(top, height, overscan int) window {
	if p.count == 0 || height <= 0 {
		return window{}
	}
	return window{
		start: max(p.row(top)-overscan, 0),
		end:   min(p.row(top+height-1)+1+overscan, p.count),
	}
}

// measure returns the heights of the rows of p in the given width, as far as they are known.
func (m *memory) measure(p *pane, width int) *heights {
	unit := 1 + p.pad
	if !p.custom {
		return newHeights(p.rows, unit)
	}
	was, h, from := m.places.heights, newHeights(p.rows, unit), 0
	known := was != nil && m.width == width && was.unit == unit
	if known && p.plain && m.plain && was.count > 0 && was.count <= p.rows &&
		p.key(0) == m.first && p.key(was.count-1) == m.last {
		h, from = was.grow(p.rows), was.count // Rows were added at the end, if any.
	}
	if p.estimate != nil {
		for i := from; i < p.rows; i++ {
			if n := max(p.estimate(i, width), 1) + p.pad; n != unit {
				h.set(i, n)
			}
		}
	}
	if from == 0 && known && len(m.known) > 0 {
		for i := range p.rows {
			if n, ok := m.known[p.key(i)]; ok {
				h.set(i, n)
			}
		}
	}
	return h
}

// measured takes note that a row has turned out to have the given number of lines.
func (m *memory) measured(p *pane, row, lines int) {
	if m.pane != p || row >= m.places.count || lines == m.places.of(row) {
		return
	}
	more := lines - m.places.of(row)
	above := row < m.top
	if m.top < m.shown.start || m.top >= m.shown.end {
		// The view has moved elsewhere. What counts is what is above it now.
		above = m.places.line(row)-m.shift < m.host.Current.Layout().Scroll.Y
	}
	if above {
		m.shift += more
	}
	m.places.set(row, lines)
	m.known[p.key(row)] = lines
	p.settle(1)
}

// keepPlace has the view stay on what it shows, after rows have turned out to be higher or lower than expected.
func (m *memory) keepPlace(p *pane) {
	shift := m.shift
	m.shift = 0
	l := m.host.Current.Layout()
	if p.follow && l.AtEnd() {
		return
	}
	if g := m.goal; g.key != "" && g.offset == l.Scroll.Y && m.pane != nil {
		if row := m.pane.find(g.key); row >= 0 {
			m.reveal(row, g.margin, g.align)
			return
		}
	}
	if shift != 0 {
		m.host.Current.ScrollTo(style.Point{X: l.Scroll.X, Y: l.Scroll.Y + shift})
	}
}

// looks is how the rows of a pane look. The row that is selected is filled with the color of a selection, as on a
// page: there is no mark beside it. With space around the rows, what fills one begins and ends half a line from its
// text.
type looks struct {
	rest style.Style
	edge style.Border // Around a row: the cell before it, which keeps its text off the edge, and its half lines.
	none style.Border // The cell before what is drawn in a row that has such cells itself, as a table has.
	hint style.Style  // Over rest, for the row that the keys begin on while nothing is selected.
}

func newLooks(p *pane) looks {
	th := p.theme
	look := widget.RowStyle(th)
	look.When[style.Hovered] = style.Style{Ink: style.Ink{BG: p.band}}
	look.FlexDirection, look.AlignItems, look.Gap = style.Column, style.AlignAuto, 0
	look.MinHeight = style.Cells(1 + 2*p.pad)
	if !p.custom {
		look.Height = look.MinHeight
	}
	look.Margin.Bottom = style.Cells(-p.pad) // The line that ends it is the one that the next row begins in.
	look.Padding = style.Edges{}
	right := barCells
	if !p.marks {
		right += widget.Spaced(th, 1, 1, 2)
		look.Padding.Left = style.Cells(p.pad) // After the cell that the row keeps before its text.
	}
	if p.pad > 0 {
		// The half lines of a row are characters, which the scrollbar that is drawn over the end of the pane would
		// take away. So the row ends before it.
		look.Margin.Right, right = barCells, right-barCells
	}
	look.Padding.Right = style.Cells(right)
	l := looks{rest: style.Merge(look, p.look)}
	l.none = style.Border{Frame: style.FrameHidden, Sides: style.Left}
	if !p.marks {
		l.edge = l.none
	}
	if p.pad > 0 {
		l.edge = style.Border{Frame: style.FramePad, Sides: l.edge.Sides | style.Top | style.Bottom}
	}
	l.hint = style.Style{Ink: style.Ink{BG: p.band}}
	return l
}

type rowProps struct {
	pane     *pane
	row      int
	selected bool
	hint     bool // Nothing is selected, and this is where the keys begin.
}

func renderRow(c *state.Ctx, r rowProps) element.Node {
	p := r.pane
	host := state.UseRef[*element.Host](c, nil)
	look, mark := p.looks.rest, p.looks.none
	look.Border = p.looks.edge
	s := style.Selected.If(r.selected) | style.Disabled.If(p.isIdle(r.row))
	if r.selected || r.hint {
		around := state.Use(c, state.Select(element.WatchState(p.mem.host), func(s style.State) style.State {
			return s & (style.FocusWithin | style.FocusVisible)
		}))
		switch {
		case r.selected && (p.passive || around.Has(style.FocusWithin)):
			s |= style.Focused
		case r.selected:
		case around.Has(style.FocusVisible):
			look = style.Merge(look, p.looks.hint)
		}
	}
	states := s
	if p.custom {
		states |= state.Use(c, element.WatchState(host))
	}

	props := widget.Props{
		Ref: host, Role: p.rowRole, Label: p.name(r.row), State: s & (style.Selected | style.Disabled), Style: look,
	}
	props.OnClick = func(*event.MouseEvent) { p.click(r.row) }
	if p.custom {
		props.OnLayout = func(l element.Layout) { p.mem.measured(p, r.row, max(l.Bounds.H-p.pad, 1+p.pad)) }
	}
	return widget.Host("Row", props, p.draw(r.row, states, mark)...)
}
