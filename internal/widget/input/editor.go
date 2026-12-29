package input

import (
	"strconv"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/edit"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// pullTime is how often a selection goes on that the mouse holds past the edge of the text.
const pullTime = 50 * time.Millisecond

// editor is a mounted text field. It belongs to the goroutine that has the tree.
type editor struct {
	root     *runtime.Root
	urgently func(update func())
	refresh  func(struct{}) // Has the component render again.
	pull     func(on bool)  // Has the selection go on by itself, or not.

	host *state.RefObject[*element.Host] // The element that has the focus.
	view *state.RefObject[*element.Host] // The box in it that the text is in.

	live  edit.Editor // What the handlers read and change.
	calls calls
	held  style.Point // Cell of the screen that the mouse holds the end of the selection at.
	told  Caret       // The caret that was reported last,
	knows bool        // if there was any.
}

// calls are the functions that an editor calls, as of the last commit.
type calls struct {
	set    func(value string)      // Takes a new value.
	accept func(value string) bool // Reports whether something is worth typing. Nil takes anything.
	moved  func(Caret)             // Hears of the caret. It can be nil.
}

// options is what a text field is made of.
type options struct {
	props  widget.Props // Those of the element that has the focus. Its keys go to [field.press].
	theme  *style.Theme
	value  string
	rules  edit.Rules
	calls  calls
	values []string                      // Values to complete the text to.
	keys   func(ev *event.KeyEvent) bool // Handles the keys that the field has a use of its own for. It can be nil.
	clean  func(pasted string) string    // Returns what is to be taken of a text that is pasted. Nil is all of it.

	wrap        bool
	rows        func(all int) int // Returns how many rows to show before that is measured. Nil is one.
	placeholder string
	highlights  func(line int, content string) []text.Range
}

// place is where the text of a field is.
type place struct {
	size    style.Size
	at      style.Point // Its first cell, in the content of the host.
	screen  style.Point // The same on the screen,
	visible style.Rect  // and what shows of it. Both are empty unless someone wants to know where the caret is.
}

// field is a text field in one render.
type field struct {
	*editor
	press   func(ev *event.KeyEvent) // Deals with a key.
	props   widget.Props             // Those of the element that has the focus.
	caretAt style.Point
	focused bool
	off     bool // It takes no input.
	rows    []edit.Row
	all     int    // How many rows there are, in view or not.
	lines   int    // How many lines.
	marks   uint64 // Another number means that rows that are painted by hand have changed.
	static  bool
	theme   *style.Theme
}

func useEditor(c *state.Ctx, o options) *field {
	host, view := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	_, refresh := state.UseReducer(c, func(n uint64, _ struct{}) uint64 { return n + 1 }, 0)
	pulling, pull := state.UseState(c, false)
	urgently := widget.Urgently(c)
	m := state.UseMemo(c, func() *editor {
		return &editor{
			root: runtime.Of(c), urgently: urgently, refresh: refresh, pull: pull, host: host, view: view,
			live: edit.New(o.value, o.rules),
		}
	}, state.OnMount)
	state.UseInterval(c, pulled(pulling), m.goOn)

	where := state.Use(c, state.Select(element.WatchLayout(view), func(l element.Layout) place {
		return m.placeOf(&l, o.calls.moved != nil)
	}))
	states := state.Use(c, state.Select(element.WatchState(host), func(s style.State) style.State {
		return s & (style.Focused | style.Disabled)
	}))

	next := m.live
	next.Settle(o.value, o.rules)
	size := edit.Size{Width: where.size.W, Height: 1, Wrap: o.wrap}
	next.Fit(size)
	if o.rows != nil {
		if size.Height = where.size.H; size.Height <= 0 {
			size.Height = o.rows(next.Rows())
		}
		next.Fit(size)
	}
	// A field that nobody is editing shows its text from the start, not the end where the caret is.
	resting := !states.Has(style.Focused)
	next.Rest(resting)
	state.UseLayoutEffect(c, func() state.Cleanup {
		m.live.Settle(o.value, o.rules)
		m.live.Fit(size)
		m.live.Rest(resting)
		m.calls = o.calls
		m.tell(where.size)
		return nil
	}, state.OnCommit)

	f := &field{
		editor: m, focused: states.Has(style.Focused), all: next.Rows(), lines: next.Lines(),
		off: o.props.Disabled || states.Has(style.Disabled), static: m.root.Static(), theme: o.theme,
	}
	look := edit.Look{
		Text: style.Ink{Attrs: o.props.Attrs, Underline: o.props.Underline, UnderlineColor: o.props.UnderlineColor},
		// This also shows on a surface that the focus has given some of the accent.
		Selected: style.Ink{
			FG: o.theme.FGHighlight, BG: widget.Accent(o.theme, o.props.Tone, style.Primary).Alpha(selectedAlpha),
		},
		Hint: widget.Quiet(o.theme), Placeholder: o.placeholder, Highlights: o.highlights,
	}
	if f.off {
		look.Hint = style.Ink{}
	}
	if f.focused {
		look.Completion = next.Completion(o.values)
	}
	f.rows = next.Draw(look)
	f.marks = widget.UseRevision(c, state.On(visual(f.rows)))
	f.caretAt = style.Point{X: -1, Y: -1} // Out of sight, but the keys are still text.
	if x, y, ok := next.CaretCell(); ok {
		f.caretAt = where.at.Add(style.Point{X: x, Y: y})
	}
	f.props = m.listen(&o)
	f.press = func(ev *event.KeyEvent) {
		if o.keys != nil && o.keys(ev) || m.completeBy(ev, o.values) || m.key(ev, o.rules.ReadOnly) {
			widget.Take(ev)
		}
	}
	return f
}

// selectedAlpha is how much of the accent is laid over what is behind selected text.
const selectedAlpha = 0.32

// pulled returns the time between two steps of a selection that goes on by itself.
func pulled(on bool) time.Duration {
	if on {
		return pullTime
	}
	return 0
}

// visual returns the content of the rows that are painted by hand.
func visual(rows []edit.Row) (spans [][]text.Span) {
	for i := range rows {
		if rows[i].Visual {
			spans = append(spans, rows[i].Spans)
		}
	}
	return spans
}

func (m *editor) placeOf(l *element.Layout, screen bool) place {
	corner := m.host.Current.Layout().Content.Point
	p := place{size: l.Content.Size, at: l.Content.Add(style.Point{X: -corner.X, Y: -corner.Y}).Point}
	if screen {
		p.screen, p.visible = l.Content.Point, l.Visible
	}
	return p
}

// element returns the element that has the focus, with the look of the field under the style of the user.
func (f *field) element(tag string, look style.Style, children ...element.Node) *element.Element {
	look.Caret = style.Caret{
		Shape: style.CaretBar, Blink: style.On, Color: widget.Accent(f.theme, f.props.Tone, style.Primary),
	}
	p := f.props.Dress(look).As("textbox")
	p.Focusable = true
	host := widget.HostWith(tag, p, func(a *dom.Attrs) { a.CaretAt = &f.caretAt }, children...)
	return element.Provide(mounted, f.editor, host)
}

// box returns the element that the text is in, which cuts it off and tells how much room there is.
func (f *field) box(st style.Style, rows ...element.Node) *element.Element {
	st.Overflow, st.MinWidth = style.OverflowHidden, style.Zero
	return widget.Host("Text", widget.Props{Ref: f.view, Style: st}, rows...)
}

// row returns the element that shows a row, on the background of ground.
func (f *field) row(r *edit.Row, ground style.Color) *element.Element {
	p := widget.Props{Key: strconv.Itoa(r.Index), Style: style.Style{
		Height: 1, FlexShrink: style.Off, TextWrap: style.WrapNone, TextDirection: style.DirLTR,
		Ink: style.Ink{BG: ground},
	}}
	switch {
	case f.static:
		// What is only printed is not measured, so it has to find its rows by itself.
		p.Height, p.TextWrap = style.Auto, style.WrapWord
		p.MinHeight = 1
	case r.Visual:
		return widget.Drawing("Text", p, dom.Picture{Revision: f.marks, Cells: func(b *graphics.Buffer) {
			b.Write(style.Point{}, r.Spans...)
		}})
	}
	return widget.RichText(p, r.Spans...)
}

// act does something to the text, and reports the value if that is another one.
func (m *editor) act(do func(e *edit.Editor)) {
	next := m.live
	do(&next)
	changed := next.Value() != m.live.Value()
	if changed && m.calls.accept != nil && !m.calls.accept(next.Value()) {
		return
	}
	m.live = next
	m.refresh(struct{}{})
	if changed && m.calls.set != nil {
		m.calls.set(next.Value())
	}
}

// listen returns the props of o with the handlers of the field in them.
func (m *editor) listen(o *options) widget.Props {
	p := o.props
	p.Ref = state.JoinRefs[*element.Host](p.Ref, m.host)
	p.OnPaste = widget.Then(p.OnPaste, func(ev *event.ClipboardEvent) {
		if o.rules.ReadOnly {
			return
		}
		widget.Take(ev)
		content := ev.Text
		if o.clean != nil {
			content = o.clean(content)
		}
		m.act(func(e *edit.Editor) { e.Paste(content) })
	})
	p.OnMouseDown = widget.Then(p.OnMouseDown, func(ev *event.MouseEvent) {
		if ev.Button != event.MouseLeft {
			return
		}
		hold(ev)
		l := m.view.Current.Layout().Content
		x, y := ev.X-l.X, min(max(ev.Y-l.Y, 0), max(l.H-1, 0)) // What is around the text belongs to the nearest row.
		m.act(func(e *edit.Editor) { e.Press(max(x, 0), y, ev.Clicks, ev.Mod.Has(event.ModShift)) })
	})
	p.OnMouseMove = widget.Then(p.OnMouseMove, func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			m.drag(ev.Point)
		}
	})
	p.OnMouseUp = widget.Then(p.OnMouseUp, func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			m.live.Release()
			m.pull(false)
		}
	})
	return p
}

// hold gives the focus to the control that ev has pressed, and keeps what is around from being dragged by it.
func hold(ev *event.MouseEvent) {
	ev.PreventDefault()
	ev.CurrentTarget.Focus()
}

// drag takes the end of the selection to a cell of the screen. Past the edge of the text it goes on from there for as
// long as the mouse stays, since a mouse that does not move is not heard of.
func (m *editor) drag(to style.Point) {
	m.held = to
	l := m.view.Current.Layout().Content
	screen := m.host.Current.Read(app.Viewport)
	x, y := beyond(to.X, l.X, l.W, screen.W), beyond(to.Y, l.Y, l.H, screen.H)
	pressed := false
	m.act(func(e *edit.Editor) { pressed = e.Drag(x, y) })
	m.pull(pressed && (x < 0 || y < 0 || x >= l.W || y >= l.H))
}

// goOn takes the selection further to where the mouse is.
func (m *editor) goOn() { m.urgently(func() { m.drag(m.held) }) }

// beyond returns where at is in a view of size cells from start on. The mouse cannot leave the screen, so its outermost
// cells count as past an edge that is there.
func beyond(at, start, size, screen int) int {
	switch {
	case at == 0 && start == 0:
		return -1
	case at == screen-1 && start+size == screen:
		return size
	}
	return at - start
}
