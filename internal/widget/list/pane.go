package list

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// pane holds the per-render state shared by [List], [Table], and [Tree].
// It manages scrollable, virtualized rows identified solely by row index.
type pane struct {
	widget.Props
	handle   state.Ref[*element.Host]
	tag      string
	rowRole  string
	filter   widget.Filter
	query    state.Binding[string] // Current search field text.
	selected state.Binding[string]

	follow   bool
	margin   int
	overscan int
	passive  bool
	wrap     bool
	onRange  func(start, end int)

	rows   int
	groups []group
	gap    int    // Spacing lines between adjacent groups.
	basis  any    // Cache key that stays equal while row identity and order are unchanged.
	plain  bool   // True when rows are unfiltered and unsorted, so growing items appends at the end.
	search string // Active filter query applied to rows.
	found  int    // Number of directly matching rows (excludes tree ancestor rows).
	lead   int    // Row index of the first directly matching row.
	sorted any    // Active sort specification, used as a layout-effect dependency.

	key  func(row int) string // Returns the stable key for row.
	name func(row int) string // Returns the accessible label text for row.
	find func(key string) int // Returns the row index for key, or -1 if absent.
	idle func(row int) bool   // Reports whether row is unselectable; nil means all are selectable.

	look     style.Style              // Extra style merged onto each row.
	marks    bool                     // True when row children render their own leading gutter border (as in [Table]).
	custom   bool                     // True when callers render rows, enabling state tracking and height measurement.
	estimate func(row, width int) int // Optional height estimator for unmeasured rows; nil defaults to 1 line.
	draw     func(row int, s style.State, mark style.Border) []element.Node
	head     element.Node // Optional sticky header rendered above rows.

	chosen   func(row int)                         // Invoked when the selected row changes.
	activate func(row int)                         // Invoked on Enter or click; nil disables activation.
	keys     func(ev *event.KeyEvent, at int) bool // Optional row-level key handler run before pane defaults.

	// pad is the per-row vertical padding from [rowPad]. When non-zero, each row
	// renders 1 line taller than its layout stride because adjacent rows overlap on
	// their shared boundary line.
	pad int

	mem    *memory
	theme  *style.Theme
	band   style.Color // Hover background color for rows.
	ground style.Color // Surface background color behind sticky group headings.
	looks  looks
	settle func(by int)             // Triggers a re-render after a row's measured height changes.
	made   map[int]*element.Element // Row elements reused across scroll updates within the same pane render.

	// at is the active row index for keyboard navigation: the selected row, or the
	// first selectable match when filtering or passive. It is -1 if none.
	at int
}

// memory holds persistent [pane] state across commits.
type memory struct {
	host  *state.RefObject[*element.Host]
	stuck *state.RefObject[*element.Host] // Sticky top container (search bar and header).
	field *state.RefObject[*element.Host]
	pane  *pane // Most recently committed pane.

	places  places
	plain   bool
	width   int            // Content width used to compute places.
	known   map[string]int // Measured row heights keyed by row key.
	first   string         // Keys of the first and last rows in places.
	last    string
	shown   window
	told    view // Last visible range reported to onRange.
	top     int  // Topmost visible row in the previous frame.
	shift   int  // Accumulated height delta above top since the last layout pass.
	goal    goal
	near    int    // Most recently selected row index, used as a lookup hint.
	pointed string // Row key selected by pointer click (suppresses auto-scroll).
	mounted bool
}

// barCells is the width in cells reserved on the trailing edge for the scrollbar.
// Row backgrounds extend under this column while content pads clear of it.
const barCells = 1

// goal records a programmatic scroll target so layout updates can re-reveal the
// row if preceding row heights change after measurement.
type goal struct {
	key    string
	margin int
	align  style.Align
	offset int // Expected scroll Y after revealing; a mismatch means the user scrolled away.
}

// port exposes a pane's [memory] through context on its host element.
type port struct{ mem *memory }

var portContext = state.NewContext[*port](nil)

// ScrollToItem scrolls the [List], [Table], or [Tree] hosted by h to bring the
// item with key into view using align. It is a no-op if h is nil.
func ScrollToItem(h *element.Host, key string, align style.Align) {
	if p := h.Read(portContext); p != nil && p.mem.pane != nil {
		if row := p.mem.pane.find(key); row >= 0 {
			p.mem.reveal(row, 0, align)
		}
	}
}

// Key forwards a key event from an external control (such as an external search
// input) to the [List], [Table], or [Tree] hosted by h. It reports whether the
// widget handled the event.
func Key(h *element.Host, ev *event.KeyEvent) bool {
	p := h.Read(portContext)
	return p != nil && p.mem.pane != nil && p.mem.pane.press(ev, false, true)
}

func useMemory(c *state.Ctx) *memory {
	stuck, field := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	return state.UseMemo(c, func() *memory {
		return &memory{stuck: stuck, field: field, known: make(map[string]int), near: -1}
	}, state.OnMount)
}

func (p *pane) render(c *state.Ctx) element.Node {
	m := p.mem
	p.theme = widget.UseTheme(c)
	p.band, p.ground = widget.Band(c, p.theme), widget.Ground(c, p.theme)
	p.looks = newLooks(p)
	p.made = make(map[int]*element.Element)
	key := p.selected.Get()
	if p.at = p.find(key); p.at < 0 && (p.search != "" || p.passive) {
		p.at = widget.Step(p.rows, p.lead-1, 1, false, p.idle)
	}

	props := p.Props.As("listbox")
	props.Ref = state.JoinRefs[*element.Host](p.Ref, p.handle)
	props.OnKeyDown = widget.Then(p.OnKeyDown, func(ev *event.KeyEvent) {
		if own := ev.Target == ev.CurrentTarget; p.press(ev, own, own) {
			widget.Take(ev)
		}
	})
	if p.passive {
		props.OnMouseDown = widget.Then(p.OnMouseDown, func(ev *event.MouseEvent) { ev.PreventDefault() })
	}
	s := widget.UseScroller(c, props, widget.ScrollOptions{
		Tag: p.tag, FollowEnd: p.follow, KeepKeys: true, UnderBar: true, NoFocus: p.passive,
	})
	m.host = s.Ref // Stable across renders.

	state.UseLayoutEffect(c, func() state.Cleanup {
		m.pane = p
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup {
		first := !m.mounted
		m.mounted = true
		switch {
		case key != "" && key == m.pointed:
			m.pointed = ""
		case p.at >= 0 && (!first || !p.follow):
			m.reveal(p.at, p.margin, style.AlignAuto)
		case !first && p.search != "":
			m.host.Current.ScrollTo(style.Point{})
		}
		return nil
	}, state.On(key, p.search, p.sorted))

	var top element.Node
	field := p.field(c)
	if !widget.IsNothing(field) || !widget.IsNothing(p.head) {
		top = widget.Host("Top", widget.Props{Ref: m.stuck, Style: style.Style{
			Position: style.PositionSticky, Top: style.Zero, ZIndex: 2, FlexShrink: style.Off,
		}}, field, p.head)
	}
	gate := state.UseMemo(c, func() *port { return &port{m} }, state.OnMount)
	return element.Provide(portContext, gate,
		s.Element(top, widget.Render("Rows", "", renderRows, p), p.nothing(c), p.more(c)))
}

// nothing renders the empty-state node when filtering produces no matching rows.
func (p *pane) nothing(c *state.Ctx) element.Node {
	if p.rows > 0 || p.filter.Loading || p.query.Get() == "" {
		return nil
	}
	if !widget.IsNothing(p.filter.Empty) {
		return widget.Host("Empty", widget.Props{Style: style.Style{
			FlexGrow: 1, Padding: style.Edges{Right: barCells},
		}}, p.filter.Empty)
	}
	space := style.Cells(widget.Spaced(p.theme, 0, 1, 1))
	line := widget.Line(widget.UseWords(c).NoMatches, widget.Quiet(p.theme))
	return widget.Host("Empty", widget.Props{Role: "status", Style: style.Style{
		AlignItems: style.Center, FlexShrink: style.Off, Padding: style.Edges{
			Left: 1, Right: 1 + barCells, Top: space, Bottom: space,
		},
	}}, line)
}

// more renders the trailing loading spinner while additional rows are loading.
func (p *pane) more(c *state.Ctx) element.Node {
	if !p.filter.Loading {
		return nil
	}
	s := widget.SpinnerProps{Props: widget.Props{Label: widget.UseWords(c).Loading}}
	s.Padding, s.FlexShrink = style.Edges{Left: 1, Right: 1 + barCells}, style.Off
	return widget.Spinner(s)
}

// page returns the visible viewport height in lines below the sticky top area.
func (m *memory) page() int {
	return m.host.Current.Layout().Content.H - m.stuck.Current.Layout().Bounds.H
}

// reveal scrolls row into view with margin extra lines on each side when space
// permits. It scrolls by the minimum distance needed unless align specifies a
// target position; rows taller than the viewport align to their top edge.
func (m *memory) reveal(row, margin int, align style.Align) {
	if row >= m.places.count {
		return
	}
	above := m.stuck.Current.Layout().Bounds.H // Rows start below the sticky top area.
	start := above + m.places.line(row)
	covered := above
	if len(m.places.groups) > 0 && m.places.groups[m.places.groupOf(row)].title != "" {
		covered++ // Account for the sticky group heading covering the first visible row line.
	}
	// Include the trailing half-line padding that extends one line past the row's stride.
	offset := widget.Reveal(m.host.Current, start, start+m.places.of(row)+m.pane.pad, covered, margin, align)
	m.goal = goal{key: m.pane.key(row), margin: margin, align: align, offset: offset}
}

// press handles a keyboard event. Printable shortcuts and Enter apply only when letters or enter is true.
func (p *pane) press(ev *event.KeyEvent, letters, enter bool) bool {
	if p.keys != nil && letters && p.at >= 0 && p.keys(ev, p.at) {
		return true
	}
	switch {
	case letters && p.filter.Show && ev.Matches("/"):
		p.mem.field.Current.Focus()
		return true
	case letters && widget.IsKey(ev, event.KeyEscape) && p.query.Get() != "":
		p.query.Set("")
		return true
	case enter && widget.IsKey(ev, event.KeyEnter):
		at := p.at
		if at < 0 {
			at = widget.Step(p.rows, -1, 1, false, p.idle)
		}
		if p.activate == nil || at < 0 || p.isIdle(at) {
			return false
		}
		if !ev.Repeat {
			p.choose(at)
			p.activate(at)
		}
		return true
	}

	delta := widget.NavKey(ev, p.rows, p.mem.page(), letters)
	if delta == 0 || p.rows == 0 {
		return false
	}
	if ev.Key == event.KeyPageUp || ev.Key == event.KeyPageDown {
		delta = p.mem.pageFrom(p.at, delta)
	}
	to := widget.Step(p.rows, p.at, delta, p.wrap, p.idle)
	if to < 0 || to == p.at && p.rows == 1 && p.key(to) == p.selected.Get() {
		return false
	}
	p.choose(to)
	p.mem.reveal(to, p.margin, style.AlignAuto)
	return true
}

// pageFrom converts a vertical line offset from row at into a non-zero row delta.
func (m *memory) pageFrom(at, lines int) int {
	if at < 0 {
		return max(min(lines, 1), -1)
	}
	delta := m.places.row(m.places.line(at)+lines) - at
	if lines > 0 {
		return max(delta, 1)
	}
	return min(delta, -1)
}

func (p *pane) isIdle(row int) bool { return p.idle != nil && p.idle(row) }

func (p *pane) choose(row int) {
	key := p.key(row)
	p.mem.near = row
	if key != p.selected.Get() {
		p.selected.Set(key)
		p.chosen(row)
	}
}

// click selects and activates row without scrolling, since the row is already under the pointer.
func (p *pane) click(row int) {
	if p.isIdle(row) {
		return
	}
	if key := p.key(row); key != p.selected.Get() {
		p.mem.pointed = key
	}
	p.choose(row)
	if p.activate != nil {
		p.activate(row)
	}
}
