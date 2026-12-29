package content

import (
	"slices"
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// SelectableProps configures a [Selectable] container.
type SelectableProps struct {
	widget.Props
	CopyOnRelease bool
	OnSelect      func(text string)
}

// Selectable enables mouse and keyboard text selection across its descendant elements.
func Selectable(p SelectableProps, children ...element.Node) *element.Element {
	return widget.Render("Selectable", p.Key, renderSelectable, p, children...)
}

// selection tracks an anchor-to-head range. A zero anchor means no selection;
// equal anchor and head represent a collapsed caret extendable by keyboard.
type selection struct {
	anchor, head spot
	from, to     spot // initial click unit, kept selected when dragging past either end
	by           unit
	column       int  // sticky target column for vertical cursor movement
	aims         bool // true when column is active
}

func caretAt(p spot) selection { return selection{anchor: p, head: p, from: p, to: p} }

func (s *selection) isPlaced() bool { return s.anchor.node != nil }
func (s *selection) isEmpty() bool  { return s.anchor == s.head }

// selector holds mutable state for a mounted [Selectable].
// It is accessed only on the runtime's tree goroutine.
type selector struct {
	root     *runtime.Root
	host     *state.RefObject[*element.Host]
	layer    *state.RefObject[*element.Host] // overlay container holding highlight marks
	refresh  func()
	onSelect func(text string)

	selection
	told    string // last text value passed to OnSelect
	held    bool   // left mouse button is dragging the selection
	dragged bool   // pointer moved since mouse-down

	marks    []mark // highlight runs positioned relative to layer's top-left corner
	revision uint64 // incremented when marks change to invalidate cached drawings
}

// inSelectable reports whether an ancestor [Selectable] is mounted.
var inSelectable = state.NewContext(false)

func renderSelectable(c *state.Ctx, p SelectableProps) element.Node {
	th := widget.UseTheme(c)
	host, layer := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	_, refresh := useRefresh(c)
	s := state.UseMemo(c, func() *selector {
		return &selector{root: runtime.Of(c), host: host, layer: layer, refresh: refresh}
	}, state.OnMount)
	focused := p.Focusable && state.Use(c, state.Select(element.WatchState(host), func(st style.State) bool {
		return st.Has(style.FocusVisible)
	}))
	inner := state.Use(c, inSelectable)
	look := state.UseEffectEvent(c, func() { s.look(th, focused) })
	state.UseLayoutEffect(c, func() state.Cleanup {
		s.onSelect = p.OnSelect
		look()
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup {
		if s.root.Static() {
			return nil
		}
		return s.root.Watch(look)
	}, state.OnMount)
	pull := usePull(c, s.pressed, s.drag)

	props := p.Dress(style.Style{MouseShape: style.MouseShapeText})
	props.Ref = state.JoinRefs[*element.Host](p.Ref, host)
	props.OnMouseDown = widget.Then(p.OnMouseDown, func(ev *event.MouseEvent) {
		if ev.Button != event.MouseLeft {
			return
		}
		if inner {
			ev.StopPropagation() // Claim the selection in the innermost Selectable.
		}
		s.press(ev.Point, ev.Clicks, ev.Mod.Has(event.ModShift))
	})
	props.OnMouseMove = widget.Then(p.OnMouseMove, func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft && s.held {
			s.dragged = true
			s.drag(ev.Point)
			pull.to(ev.Point)
		}
	})
	props.OnMouseUp = widget.Then(p.OnMouseUp, func(ev *event.MouseEvent) {
		if ev.Button != event.MouseLeft || !s.held {
			return
		}
		s.held = false
		pull.end()
		if p.CopyOnRelease {
			s.copy()
		}
	})
	props.Capture.OnClick = widget.Then(p.Capture.OnClick, func(ev *event.MouseEvent) {
		if s.dragged && !s.isEmpty() {
			ev.StopPropagation() // Suppress click events after a text-selection drag.
		}
	})
	if p.Focusable {
		props.OnKeyDown = widget.Then(p.OnKeyDown, func(ev *event.KeyEvent) {
			s.key(ev, ev.Target == ev.CurrentTarget)
		})
	}

	marks := make([]element.Node, len(s.marks))
	for i, m := range s.marks {
		marks[i] = widget.Drawing("Mark", widget.Props{Key: strconv.Itoa(i), Style: style.Style{
			Position: style.PositionAbsolute, Left: style.Cells(m.at.X), Top: style.Cells(m.at.Y),
			Width: style.Cells(len(m.cells)), Height: 1,
		}}, dom.Picture{Revision: s.revision, Cells: func(b *graphics.Buffer) {
			for x, cell := range m.cells {
				b.Set(style.Point{X: x}, cell)
			}
		}})
	}
	var keys element.Node
	if s.isPlaced() {
		// Mount root listeners when a selection starts so copy and escape take precedence over earlier root listeners.
		keys = widget.Render("SelectionKeys", "", renderSelectionKeys, s)
	}
	return widget.Host("Selectable", props,
		element.Provide(inSelectable, true, element.Children(c)...),
		widget.Host("Selection", widget.Props{Ref: layer, Style: style.Style{
			Position: style.PositionAbsolute, Top: style.Zero, Right: style.Zero, Bottom: style.Zero, Left: style.Zero,
			ZIndex: 1, PointerEvents: style.PointerNone, Ornament: style.On,
		}}, marks...),
		keys)
}

// renderSelectionKeys attaches root-level keyboard and outside-click listeners while a selection is active.
func renderSelectionKeys(c *state.Ctx, s *selector) element.Node {
	var at event.Listeners
	at.OnKeyDown = func(ev *event.KeyEvent) {
		if !ev.DefaultPrevented() {
			s.key(ev, false)
		}
	}
	at.Capture.OnMouseDown = func(ev *event.MouseEvent) {
		if !s.host.Current.Contains(ev.Target) {
			s.set(selection{})
		}
	}
	app.UseEvents(c, at)
	return nil
}

func (s *selector) node() *dom.Node { return handle.NodeOf(s.host.Current) }

// pressed returns the node where the drag started, or the container node if that node was released.
func (s *selector) pressed() *dom.Node {
	if n := s.from.node; n != nil && !n.Released() {
		return n
	}
	return s.node()
}

// script collects current text nodes and clears the selection if any endpoint node disappeared.
func (s *selector) script() script {
	all := scriptOf(s.node())
	if !s.isPlaced() {
		return all
	}
	for _, p := range [...]*spot{&s.anchor, &s.head, &s.from, &s.to} {
		settled, ok := all.settle(*p)
		if !ok {
			s.selection = selection{}
			break
		}
		*p = settled
	}
	return all
}

// ends returns anchor and head ordered by their position in all.
func (s *selector) ends(all script) (from, to spot) {
	if all.compare(s.anchor, s.head) > 0 {
		return s.head, s.anchor
	}
	return s.anchor, s.head
}

func (s *selector) text() string {
	all := s.script()
	if s.isEmpty() {
		return ""
	}
	return all.text(s.ends(all))
}

// set updates the selection, triggers a re-render, and calls onSelect if the selected text changed.
func (s *selector) set(next selection) {
	if next == s.selection {
		return
	}
	s.selection = next
	s.refresh()
	if s.onSelect == nil {
		return
	}
	if text := s.text(); text != s.told {
		s.told = text
		s.onSelect(text)
	}
}

// copy writes the selected text to the clipboard and reports whether non-empty text was copied.
func (s *selector) copy() bool {
	text := s.text()
	if text == "" {
		return false
	}
	s.root.Copy(s.node(), text)
	return true
}

// press starts a new selection at screen cell (selecting characters, words, or lines by click count),
// or extends the existing selection when more is true.
func (s *selector) press(cell style.Point, clicks int, more bool) {
	s.held, s.dragged = true, false
	all := s.script()
	by := unit(max(clicks-1, 0) % int(unitCount))
	from, to, ok := all.unitAt(s.inView(cell), by)
	switch {
	case !ok:
		s.held = false
		s.set(selection{})
	case more && s.isPlaced():
		s.extend(all, from, to)
	case by == byCharacter:
		next := caretAt(from)
		next.to = to
		s.set(next)
	default:
		s.set(selection{anchor: from, head: to, from: from, to: to, by: by})
	}
}

// drag extends an active mouse selection to screen cell.
func (s *selector) drag(cell style.Point) {
	all := s.script()
	if !s.held || !s.isPlaced() {
		return
	}
	if from, to, ok := all.unitAt(s.inView(cell), s.by); ok {
		s.extend(all, from, to)
	}
}

// extend moves the selection head to the outer boundary of [from, to) relative to the initial anchor unit.
func (s *selector) extend(all script, from, to spot) {
	next := s.selection
	next.anchor, next.head, next.aims = next.from, to, false
	if all.compare(from, next.from) < 0 {
		next.anchor, next.head = next.to, from
	}
	s.set(next)
}

// inView clamps cell to the visible content bounds of the container.
func (s *selector) inView(cell style.Point) style.Point {
	r := s.node().Content().Intersect(s.node().Visible())
	return style.Point{
		X: min(max(cell.X, r.X), max(r.X, r.Right()-1)), Y: min(max(cell.Y, r.Y), max(r.Y, r.Bottom()-1)),
	}
}

// key handles copy, escape, and cursor-navigation keys.
// When unfocused, only active-selection shortcuts (Ctrl+C, Escape, Shift+navigation) apply.
func (s *selector) key(ev *event.KeyEvent, focused bool) {
	all := s.script()
	switch {
	case s.isPlaced() && !s.isEmpty() && ev.Matches("ctrl+c"):
		if s.copy() {
			widget.Take(ev)
		}
		return
	case s.isPlaced() && !s.isEmpty() && widget.IsKey(ev, event.KeyEscape):
		widget.Take(ev)
		s.held = false
		s.set(caretAt(s.head))
		return
	case len(all) == 0 || !focused && (!s.isPlaced() || !ev.Mod.Has(event.ModShift)):
		return
	}
	at := s.selection
	if !s.isPlaced() {
		at = caretAt(spot{node: all[0]})
	}
	if next, ok := s.move(all, at, ev); ok && next != s.selection {
		widget.Take(ev)
		s.set(next)
		cell, _, _ := next.head.node.TextCell(next.head.at)
		s.root.Do(func() {
			part := style.Rect{Point: cell, Size: style.Size{W: 1, H: 1}}
			s.root.Tree().ScrollRectIntoView(next.head.node, part, style.AlignAuto)
		})
	}
}

// move computes the updated selection for a navigation key, extending from the anchor when Shift is held.
func (s *selector) move(all script, at selection, ev *event.KeyEvent) (next selection, ok bool) {
	more, plain := ev.Mod.Has(event.ModShift), *ev
	plain.Mod &^= event.ModShift
	words := plain.Mod == event.ModCtrl
	if plain.Mod != 0 && !words {
		return at, false
	}
	from, to := at.anchor, at.head
	if all.compare(from, to) > 0 {
		from, to = to, from
	}
	head, column, aims := at.head, 0, false
	last := all[len(all)-1]
	switch key := ev.Key; {
	case key == event.KeyLeft && !more && !words && !at.isEmpty():
		head = from
	case key == event.KeyRight && !more && !words && !at.isEmpty():
		head = to
	case key == event.KeyLeft:
		head = all.before(head, words)
	case key == event.KeyRight:
		head = all.after(head, words)
	case key == event.KeyHome && words:
		head = spot{node: all[0]}
	case key == event.KeyEnd && words:
		head = spot{last, len(textOf(last))}
	case key == event.KeyHome:
		head, _ = line(head)
	case key == event.KeyEnd:
		_, head = line(head)
	case words:
		return at, false
	default:
		by := widget.NavKey(&plain, 0, s.node().Visible().H, false)
		if by == 0 {
			return at, false
		}
		if aims, column = true, at.column; !at.aims {
			cell, _, _ := head.node.TextCell(head.at)
			column = cell.X
		}
		head = all.down(head, column, by)
	}
	if more {
		next = at
		next.anchor, next.head = at.anchor, head
		next.from, next.to = at.anchor, at.anchor
	} else {
		next = caretAt(head)
	}
	next.column, next.aims, next.by = column, aims, byCharacter
	return next, true
}

// look recomputes overlay marks for the current selection or caret and refreshes if they changed.
func (s *selector) look(th *style.Theme, focused bool) {
	var marks []mark
	if s.isPlaced() || focused {
		all := s.script()
		if !s.isPlaced() && len(all) > 0 {
			s.selection = caretAt(spot{node: all[0]})
		}
		switch {
		case !s.isPlaced():
		case !s.isEmpty():
			from, to := s.ends(all)
			marks = all.marks(from, to, style.Ink{FG: th.FGHighlight, BG: th.Selection})
		case focused:
			marks = caretMark(s.head, solidInk(th, style.Primary))
		}
	}
	corner := s.layer.Current.Layout().Bounds.Point
	for i := range marks {
		marks[i].at = marks[i].at.Add(style.Point{X: -corner.X, Y: -corner.Y})
	}
	if !slices.EqualFunc(marks, s.marks, mark.equal) {
		s.marks = marks
		s.revision++
		s.refresh()
	}
}

// caretMark returns a single-character overlay mark for the caret at p.
func caretMark(p spot, ink style.Ink) []mark {
	cell, width, ok := p.node.TextCell(p.at)
	if !ok || !p.node.Visible().Contains(cell) {
		return nil
	}
	cells := make([]graphics.Cell, max(width, 1))
	for i := range cells {
		cells[i].Ink = ink
	}
	if content := textOf(p.node); width > 0 && p.at < len(content) && content[p.at] >= ' ' {
		cells[0].Text, cells[0].Width = content[p.at:uni.NextClusterOffset(content, p.at)], width
	}
	return []mark{{cell, cells}}
}
