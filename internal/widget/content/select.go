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

// SelectableProps are the props of a component.Selectable.
type SelectableProps struct {
	widget.Props
	CopyOnRelease bool
	OnSelect      func(text string)
}

// Selectable is component.Selectable.
func Selectable(p SelectableProps, children ...element.Node) *element.Element {
	return widget.Render("Selectable", p.Key, renderSelectable, p, children...)
}

// selection is what lies between anchor and head. Without an anchor there is none, and with both at the same place it
// is a caret that keys can extend.
type selection struct {
	anchor, head spot
	from, to     spot // The unit that it was begun with, which stays selected on both sides of it.
	by           unit
	column       int  // The column that moves from row to row aim for,
	aims         bool // if there is one.
}

func caretAt(p spot) selection { return selection{anchor: p, head: p, from: p, to: p} }

func (s *selection) isPlaced() bool { return s.anchor.node != nil }
func (s *selection) isEmpty() bool  { return s.anchor == s.head }

// selector is a mounted Selectable. It belongs to the goroutine that has the tree.
type selector struct {
	root     *runtime.Root
	host     *state.RefObject[*element.Host]
	layer    *state.RefObject[*element.Host] // The box that the marks are in.
	refresh  func()
	onSelect func(text string)

	selection
	told    string // The text that OnSelect was called with last.
	held    bool   // The mouse holds the head.
	dragged bool   // The mouse has moved since it was pressed.

	marks    []mark // At places that are counted from the corner of layer.
	revision uint64 // Another number means other marks.
}

// inSelectable is whether there is a Selectable around a component.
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
			ev.StopPropagation() // The text belongs to this one, not to the one around it.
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
			ev.StopPropagation() // The mouse has selected some text. What it is on by now was not meant.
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
		// Mounted when the selection begins, it hears of keys before whatever else listens to them at the root.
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

// renderSelectionKeys listens at the root as long as there is a selection, since the focus is mostly elsewhere.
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

// pressed returns the node that the selection has begun in, or that of all.
func (s *selector) pressed() *dom.Node {
	if n := s.from.node; n != nil && !n.Released() {
		return n
	}
	return s.node()
}

// script returns the texts there are. If those that the selection begins and ends in are gone, so is the selection.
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

// ends returns the start and the end of the selection.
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

// set changes the selection, and tells whoever wants to know if that is of another text.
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

// copy puts the selection on the clipboard, and reports whether there is one.
func (s *selector) copy() bool {
	text := s.text()
	if text == "" {
		return false
	}
	s.root.Copy(s.node(), text)
	return true
}

// press begins a selection in a cell of the screen, or with more extends the one there is to it.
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

// drag extends the selection to a cell of the screen.
func (s *selector) drag(cell style.Point) {
	all := s.script()
	if !s.held || !s.isPlaced() {
		return
	}
	if from, to, ok := all.unitAt(s.inView(cell), s.by); ok {
		s.extend(all, from, to)
	}
}

// extend takes the head to the far end of a unit.
func (s *selector) extend(all script, from, to spot) {
	next := s.selection
	next.anchor, next.head, next.aims = next.from, to, false
	if all.compare(from, next.from) < 0 {
		next.anchor, next.head = next.to, from
	}
	s.set(next)
}

// inView returns the cell of what shows that is closest to cell.
func (s *selector) inView(cell style.Point) style.Point {
	r := s.node().Content().Intersect(s.node().Visible())
	return style.Point{
		X: min(max(cell.X, r.X), max(r.X, r.Right()-1)), Y: min(max(cell.Y, r.Y), max(r.Y, r.Bottom()-1)),
	}
}

// key does what a key is for. Without the focus that is only what has to do with a selection there is.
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

// move returns the selection after a key that moves the caret, which extends the selection if it is with Shift.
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

// look finds out what of the selection shows and where, after anything that may have changed that.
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

// caretMark returns the mark for a caret at p, which is on the character that follows.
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
