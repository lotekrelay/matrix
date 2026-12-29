package list

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// pane is what [List], [Table] and [Tree] have in common, in one render: rows that scroll, one of which is selected.
// It knows them only by their number.
type pane struct {
	widget.Props
	handle   state.Ref[*element.Host]
	tag      string
	rowRole  string
	filter   widget.Filter
	query    state.Binding[string] // What is in the search field.
	selected state.Binding[string]

	follow   bool
	margin   int
	overscan int
	passive  bool
	wrap     bool
	onRange  func(start, end int)

	rows   int
	groups []group
	gap    int    // Lines between two groups.
	basis  any    // Equal as long as the rows are the same ones.
	plain  bool   // The rows are the items as they were given, so when there are more of them they come at the end.
	search string // What the rows were searched for.
	found  int    // How many of them match that. The others only lead there.
	lead   int    // The first of those.
	sorted any    // How they were sorted.

	key  func(row int) string // Returns the identity of a row.
	name func(row int) string // Returns what a row is called: the text of its item.
	find func(key string) int // Returns the row with an identity, or -1.
	idle func(row int) bool   // Reports whether a row cannot be selected. Nil is none.

	look     style.Style              // Style of a row, laid over that of all rows.
	marks    bool                     // What is drawn in a row shows the mark of the selection by itself.
	custom   bool                     // The user draws the rows, so their states matter and their height is not known.
	estimate func(row, width int) int // Returns the lines of a row that has not been drawn yet. Nil is one.
	draw     func(row int, s style.State, mark style.Border) []element.Node
	head     element.Node // Stays at the top.

	chosen   func(row int)                         // Tells the user that another row is selected.
	activate func(row int)                         // Nil if Enter and a click do nothing.
	keys     func(ev *event.KeyEvent, at int) bool // Takes keys for a row ahead of the pane. It may be nil.

	// pad is the lines of space that a row has beside its content, see [rowPad]. A row with it is drawn a line higher
	// than it counts for, and the line after it is the first one of the next row as well.
	pad int

	mem    *memory
	theme  *style.Theme
	band   style.Color // Behind the row under the mouse.
	ground style.Color // What the pane is on, which is behind a heading that stays in place.
	looks  looks
	settle func(by int)             // Renders the rows again, as one of them has another height.
	made   map[int]*element.Element // The rows that were drawn last. They stay the same while the view moves.

	// at is the row that the keys are on: the one that is selected, or else the one that stands in for it, such as the
	// first of those that were found. It is -1 if there is none.
	at int
}

// memory is what a pane remembers from one commit to the next.
type memory struct {
	host  *state.RefObject[*element.Host]
	stuck *state.RefObject[*element.Host] // Has what stays at the top.
	field *state.RefObject[*element.Host]
	pane  *pane // The one on the screen.

	places  places
	plain   bool
	width   int            // Width that the heights are for.
	known   map[string]int // Heights that were not as expected, by the key of the row.
	first   string         // Keys of the first and the last row in places.
	last    string
	shown   window
	told    view // The last one that the user was told about.
	top     int  // Row at the top of the view in the last frame.
	shift   int  // Lines that have come between the start and that row since.
	goal    goal
	near    int    // Row that the user has gone to last.
	pointed string // Key of the row that a click has selected, which does not move the view.
	mounted bool
}

// barCells is the cells at the end of a pane that the scrollbar has. What is filled goes on below it, up to the edge of
// the pane, whether or not there is anything to scroll, and has a padding of as many cells to keep its content clear.
const barCells = 1

// goal is a row that the view was brought to. It goes there again if rows on the way turn out to be higher.
type goal struct {
	key    string
	margin int
	align  style.Align
	offset int // Where that has led. If the view is elsewhere by now, the user has moved it.
}

// port gives access to a pane by its element.
type port struct{ mem *memory }

var portContext = state.NewContext[*port](nil)

// ScrollToItem scrolls the List, Table or Tree that h is the element of so that the item with a key shows, at the place
// that align names. A nil h does nothing.
func ScrollToItem(h *element.Host, key string, align style.Align) {
	if p := h.Read(portContext); p != nil && p.mem.pane != nil {
		if row := p.mem.pane.find(key); row >= 0 {
			p.mem.reveal(row, 0, align)
		}
	}
}

// Key has the List, Table or Tree that h is the element of deal with a key that was pressed elsewhere, such as in a
// search field outside of it. It reports whether the list had a use for it.
func Key(h *element.Host, ev *event.KeyEvent) bool {
	p := h.Read(portContext)
	return p != nil && p.mem.pane != nil && p.mem.pane.press(ev, false, true)
}

// useMemory returns the memory of a pane.
func useMemory(c *state.Ctx) *memory {
	stuck, field := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	return state.UseMemo(c, func() *memory {
		return &memory{stuck: stuck, field: field, known: make(map[string]int), near: -1}
	}, state.OnMount)
}

// render returns the element of p.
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
	m.host = s.Ref // The same in every render.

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

// nothing returns what shows if nothing was found.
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

// more returns the line at the end while there are more rows to come.
func (p *pane) more(c *state.Ctx) element.Node {
	if !p.filter.Loading {
		return nil
	}
	s := widget.SpinnerProps{Props: widget.Props{Label: widget.UseWords(c).Loading}}
	s.Padding, s.FlexShrink = style.Edges{Left: 1, Right: 1 + barCells}, style.Off
	return widget.Spinner(s)
}

// page returns how many lines what stays at the top leaves for the rows.
func (m *memory) page() int {
	return m.host.Current.Layout().Content.H - m.stuck.Current.Layout().Bounds.H
}

// reveal scrolls so that a row shows, with margin lines more on both sides if there is room. It goes no further than it
// takes, unless align says where the row is to be. A row that is higher than the view shows from its start.
func (m *memory) reveal(row, margin int, align style.Align) {
	if row >= m.places.count {
		return
	}
	above := m.stuck.Current.Layout().Bounds.H // The rows begin below what stays at the top.
	start := above + m.places.line(row)
	covered := above
	if len(m.places.groups) > 0 && m.places.groups[m.places.groupOf(row)].title != "" {
		covered++ // The heading of its group is in the line above it.
	}
	// With space around its rows, the half line that ends a row is in the line after it.
	offset := widget.Reveal(m.host.Current, start, start+m.places.of(row)+m.pane.pad, covered, margin, align)
	m.goal = goal{key: m.pane.key(row), margin: margin, align: align, offset: offset}
}

// press deals with a key. The letters are for the pane if it has the focus itself, and so is Enter.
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

// pageFrom returns how many rows it is from the row at to the one that is lines away.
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

// choose selects a row.
func (p *pane) choose(row int) {
	key := p.key(row)
	p.mem.near = row
	if key != p.selected.Get() {
		p.selected.Set(key)
		p.chosen(row)
	}
}

// click selects a row and activates it. The view stays where it is, as the row is under the mouse.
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
