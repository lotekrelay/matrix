package input

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/edit"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// mounted provides the active [editor] to host handles via context.
var mounted = state.NewContext[*editor](nil)

// Caret mirrors component.TextCaret for cross-package conversion.
type Caret struct {
	Line   int
	Column int
	Offset int
	Anchor int
	Screen style.Rect
}

// CaretShape constrains types structurally identical to [Caret] (such as component.TextCaret).
type CaretShape interface {
	~struct {
		Line   int
		Column int
		Offset int
		Anchor int
		Screen style.Rect
	}
}

// CaretFunc adapts a callback accepting a [CaretShape] type to accept [Caret].
// It returns nil when fn is nil.
func CaretFunc[C CaretShape](fn func(C)) func(Caret) {
	if fn == nil {
		return nil
	}
	return func(at Caret) { fn(C(at)) }
}

// do runs fn with the [editor] mounted on h on the runtime tree goroutine.
func do(h *element.Host, fn func(m *editor)) {
	if m := h.Read(mounted); m != nil {
		m.root.Do(func() { m.urgently(func() { fn(m) }) })
	}
}

// CaretOf returns the current caret position of the text field mounted on h,
// or the zero [Caret] if h is nil or unmounted.
func CaretOf(h *element.Host) (at Caret) {
	do(h, func(m *editor) { at = m.caret() })
	return at
}

// Select sets the selection range from byte offset anchor to offset, placing
// the caret at offset. It is a no-op if h is nil or unmounted.
func Select(h *element.Host, anchor, offset int) {
	do(h, func(m *editor) { m.act(func(e *edit.Editor) { e.Select(anchor, offset) }) })
}

// Insert replaces the current selection (or inserts at the caret) with content.
// It is a no-op if h is nil or unmounted.
func Insert(h *element.Host, content string) {
	do(h, func(m *editor) { m.act(func(e *edit.Editor) { e.Insert(content) }) })
}

// Replace replaces the byte range [start, end) with content.
// It is a no-op if h is nil or unmounted.
func Replace(h *element.Host, start, end int, content string) {
	do(h, func(m *editor) { m.act(func(e *edit.Editor) { e.Replace(start, end, content) }) })
}

// caret computes the current [Caret] from the live editor model, including its
// clipped screen rectangle when laid out.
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

// tell invokes OnCaretMove if the caret changed since the previous report.
// It skips reporting if the viewport was resized since size was measured,
// deferring to the pending re-render.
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
