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

// pullTime is the auto-scroll interval while dragging a selection past the viewport edge.
const pullTime = 50 * time.Millisecond

// editor holds mutable state for a mounted text field. All access must occur
// on the runtime tree goroutine.
type editor struct {
	root     *runtime.Root
	urgently func(update func())
	refresh  func(struct{}) // Schedules a re-render of the field.
	pull     func(on bool)  // Starts or stops edge auto-scroll during drag selection.

	host *state.RefObject[*element.Host] // Focusable outer field element.
	view *state.RefObject[*element.Host] // Clipped inner text viewport.

	live  edit.Editor // Live model mutated by event handlers ahead of render.
	calls calls
	held  style.Point // Last screen cell during an active mouse drag.
	told  Caret       // Last caret reported via OnCaretMove.
	knows bool        // True once told holds an initial caret report.
}

// calls stores the latest committed callbacks for an [editor].
type calls struct {
	set    func(value string)
	accept func(value string) bool // Optional filter rejecting invalid edits; nil accepts all values.
	moved  func(Caret)             // Optional caret-movement callback.
}

// options configures [useEditor] for a single render.
type options struct {
	props  widget.Props // Outer focusable element props; key handlers delegate to [field.press].
	theme  *style.Theme
	value  string
	rules  edit.Rules
	calls  calls
	values []string                      // Autocomplete candidates.
	keys   func(ev *event.KeyEvent) bool // Optional widget-specific key handler run before default editing keys.
	clean  func(pasted string) string    // Optional sanitizer for pasted text; nil keeps text unchanged.

	wrap        bool
	rows        func(all int) int // Computes initial visible rows before layout measurement; nil means 1.
	placeholder string
	highlights  func(line int, content string) []text.Range
}

// place describes the measured geometry of a field's text viewport.
type place struct {
	size    style.Size
	at      style.Point // Top-left cell relative to the host's content box.
	screen  style.Point // Top-left cell in screen coordinates (populated only when OnCaretMove is set).
	visible style.Rect  // Clipped screen rect (populated only when OnCaretMove is set).
}

// field holds the derived state of a text field for a single render pass.
type field struct {
	*editor
	press   func(ev *event.KeyEvent) // Dispatches key events through widget, completion, and editor handlers.
	props   widget.Props             // Outer focusable element props with editor listeners attached.
	caretAt style.Point
	focused bool
	off     bool // True when disabled directly or via ancestor state.
	rows    []edit.Row
	all     int    // Total wrapped row count, visible or scrolled out of view.
	lines   int    // Logical line count.
	marks   uint64 // Revision counter bumped when visually painted rows change.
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
	// Unfocused fields scroll back to the beginning rather than staying at the caret.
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
		// Alpha-blended so selection remains legible over focus-tinted surfaces.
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
	f.caretAt = style.Point{X: -1, Y: -1} // Sentinel when caret is scrolled out of view while still marking a text target.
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

// selectedAlpha is the accent opacity used for selected text backgrounds.
const selectedAlpha = 0.32

// pulled returns the drag auto-scroll interval when on is true, or 0 otherwise.
func pulled(on bool) time.Duration {
	if on {
		return pullTime
	}
	return 0
}

// visual collects spans from rows that require direct cell painting (such as
// bidi or visual-order rows) for revision tracking.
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

// element wraps children in the focusable textbox host element, merging look
// underneath caller styles and providing the [editor] context for handles.
func (f *field) element(tag string, look style.Style, children ...element.Node) *element.Element {
	look.Caret = style.Caret{
		Shape: style.CaretBar, Blink: style.On, Color: widget.Accent(f.theme, f.props.Tone, style.Primary),
	}
	p := f.props.Dress(look).As("textbox")
	p.Focusable = true
	host := widget.HostWith(tag, p, func(a *dom.Attrs) { a.CaretAt = &f.caretAt }, children...)
	return element.Provide(mounted, f.editor, host)
}

// box renders the clipped text viewport element whose layout drives editor sizing.
func (f *field) box(st style.Style, rows ...element.Node) *element.Element {
	st.Overflow, st.MinWidth = style.OverflowHidden, style.Zero
	return widget.Host("Text", widget.Props{Ref: f.view, Style: st}, rows...)
}

// row renders a single visual text row with background color ground.
func (f *field) row(r *edit.Row, ground style.Color) *element.Element {
	p := widget.Props{Key: strconv.Itoa(r.Index), Style: style.Style{
		Height: 1, FlexShrink: style.Off, TextWrap: style.WrapNone, TextDirection: style.DirLTR,
		Ink: style.Ink{BG: ground},
	}}
	switch {
	case f.static:
		// Static prints skip interactive layout feedback, so let text wrap natively.
		p.Height, p.TextWrap = style.Auto, style.WrapWord
		p.MinHeight = 1
	case r.Visual:
		return widget.Drawing("Text", p, dom.Picture{Revision: f.marks, Cells: func(b *graphics.Buffer) {
			b.Write(style.Point{}, r.Spans...)
		}})
	}
	return widget.RichText(p, r.Spans...)
}

// act applies do to a copy of the live editor, committing the result and
// invoking the change callback if accepted.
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

// listen returns o.props augmented with clipboard and mouse selection handlers.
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
		x, y := ev.X-l.X, min(max(ev.Y-l.Y, 0), max(l.H-1, 0)) // Clamp clicks in vertical padding to the nearest row.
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

// hold focuses the target control and prevents default drag behavior on ancestors.
func hold(ev *event.MouseEvent) {
	ev.PreventDefault()
	ev.CurrentTarget.Focus()
}

// drag extends the active selection to screen cell to. When the pointer is
// past the viewport edge, it enables timer-driven auto-scroll because a
// stationary pointer emits no further move events.
func (m *editor) drag(to style.Point) {
	m.held = to
	l := m.view.Current.Layout().Content
	screen := m.host.Current.Read(app.Viewport)
	x, y := beyond(to.X, l.X, l.W, screen.W), beyond(to.Y, l.Y, l.H, screen.H)
	pressed := false
	m.act(func(e *edit.Editor) { pressed = e.Drag(x, y) })
	m.pull(pressed && (x < 0 || y < 0 || x >= l.W || y >= l.H))
}

// goOn advances an edge-held drag selection on each auto-scroll tick.
func (m *editor) goOn() { m.urgently(func() { m.drag(m.held) }) }

// beyond maps screen coordinate at into a viewport spanning [start, start+size).
// When the viewport touches a screen edge, the outermost screen cell is treated
// as past that edge so drag auto-scroll can still trigger.
func beyond(at, start, size, screen int) int {
	switch {
	case at == 0 && start == 0:
		return -1
	case at == screen-1 && start+size == screen:
		return size
	}
	return at - start
}
