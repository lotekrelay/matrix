package input

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/edit"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// mounted has the text field around its element, for a handle on that.
var mounted = state.NewContext[*editor](nil)

// Caret is component.TextCaret, which converts to it.
type Caret struct {
	Line   int
	Column int
	Offset int
	Anchor int
	Screen style.Rect
}

// CaretShape is what component.TextCaret looks like.
type CaretShape interface {
	~struct {
		Line   int
		Column int
		Offset int
		Anchor int
		Screen style.Rect
	}
}

// CaretFunc returns a function of the user that takes a component.TextCaret as one for a [Caret]. It is nil if fn is.
func CaretFunc[C CaretShape](fn func(C)) func(Caret) {
	if fn == nil {
		return nil
	}
	return func(at Caret) { fn(C(at)) }
}

// do runs fn with the text field that h is the element of, on the goroutine that has the tree.
func do(h *element.Host, fn func(m *editor)) {
	if m := h.Read(mounted); m != nil {
		m.root.Do(func() { m.urgently(func() { fn(m) }) })
	}
}

// CaretOf returns the caret of the text field that h is the element of. That of a nil h is zero.
func CaretOf(h *element.Host) (at Caret) {
	do(h, func(m *editor) { at = m.caret() })
	return at
}

// Select selects the text between two bytes, and puts the caret at the second. A nil h does nothing.
func Select(h *element.Host, anchor, offset int) {
	do(h, func(m *editor) { m.act(func(e *edit.Editor) { e.Select(anchor, offset) }) })
}

// Insert puts content in place of what is selected, or at the caret. A nil h does nothing.
func Insert(h *element.Host, content string) {
	do(h, func(m *editor) { m.act(func(e *edit.Editor) { e.Insert(content) }) })
}

// Replace puts content in place of the bytes from start up to end. A nil h does nothing.
func Replace(h *element.Host, start, end int, content string) {
	do(h, func(m *editor) { m.act(func(e *edit.Editor) { e.Replace(start, end, content) }) })
}

// caret returns where the caret is, also when that is not on the screen yet.
func (m *editor) caret() Caret {
	at := m.live.Caret()
	caret := Caret{Line: at.Line, Column: at.Column, Offset: at.Offset, Anchor: at.Anchor}
	if x, y, ok := m.live.CaretCell(); ok {
		l := m.view.Current.Layout()
		cell := style.Rect{Point: l.Content.Add(style.Point{X: x, Y: y}).Point, Size: style.Size{W: 1, H: 1}}
		caret.Screen = cell.Intersect(l.Visible)
	}
	return caret
}

// tell reports the caret if it has moved since the last time. The text was laid out for the given size. If there is
// another one by now, the next render is under way and will tell.
func (m *editor) tell(size style.Size) {
	if m.calls.moved == nil || size.Empty() || m.view.Current.Layout().Content.Size != size {
		return
	}
	at := m.caret()
	moved := m.knows && at != m.told
	m.told, m.knows = at, true
	if moved {
		m.calls.moved(at)
	}
}
