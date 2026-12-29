package edit

import "github.com/lotekrelay/matrix/internal/uni"

// Motion specifies a caret navigation or deletion direction.
type Motion uint8

// Caret motions supported by [Editor.Move] and [Editor.Delete].
const (
	Back        Motion = iota // Previous grapheme cluster, or selection start when collapsing.
	Forward                   // Next grapheme cluster, or selection end when collapsing.
	WordBack                  // Start of the previous word.
	WordForward               // End of the next word.
	LineStart                 // Start of the current logical line.
	LineEnd                   // End of the current logical line.
	RowUp                     // Previous visual row.
	RowDown                   // Next visual row.
	PageUp                    // Up by one viewport height minus one row.
	PageDown                  // Down by one viewport height minus one row.
	TextStart                 // Start of the entire text.
	TextEnd                   // End of the entire text.
)

// Move repositions the caret according to m. If extend is true, the selection anchor stays fixed
// to extend the selection; otherwise any active selection is cleared.
// It returns false for vertical row/page motions in single-line mode.
func (e *Editor) Move(m Motion, extend bool) bool {
	if rows := e.climb(m); rows != 0 {
		if e.single {
			return false
		}
		to, goal := e.rowAway(rows)
		e.moveTo(to, extend)
		e.goal, e.aiming = goal, true
		return true
	}
	to := e.target(m)
	if from, till := e.selected(); from != till && !extend {
		switch m {
		case Back:
			to = from
		case Forward:
			to = till
		}
	}
	e.moveTo(to, extend)
	return true
}

func (e *Editor) moveTo(to int, extend bool) {
	anchor := to
	if extend {
		anchor = e.anchor
	}
	e.place(anchor, to)
}

// target computes the destination byte offset for non-vertical motions.
func (e *Editor) target(m Motion) int {
	switch m {
	case Back:
		return e.prev(e.caret)
	case Forward:
		return e.next(e.caret)
	case WordBack:
		at := e.caret
		start := e.lineStart(at)
		if e.rules.Mask != 0 {
			return start // Avoid leaking word boundaries in masked input.
		}
		if at == start {
			at = e.prev(at)
			start = e.lineStart(at)
		}
		return start + uni.PrevWord(e.value[start:e.lineEnd(at)], at-start)
	case WordForward:
		at := e.caret
		end := e.lineEnd(at)
		if e.rules.Mask != 0 {
			return end
		}
		if at == end {
			at = e.next(at)
			end = e.lineEnd(at)
		}
		start := e.lineStart(at)
		return start + uni.NextWord(e.value[start:end], at-start)
	case LineStart:
		return e.lineStart(e.caret)
	case LineEnd:
		return e.lineEnd(e.caret)
	case TextStart:
		return 0
	case TextEnd:
		return len(e.value)
	}
	return e.caret
}

// climb returns the signed visual row delta for vertical motions, or 0 for other motions.
func (e *Editor) climb(m Motion) int {
	switch m {
	case RowUp:
		return -1
	case RowDown:
		return 1
	case PageUp:
		return -max(1, e.height()-1)
	case PageDown:
		return max(1, e.height()-1)
	}
	return 0
}

// rowAway returns the target byte offset rows visual rows away from the caret (clamped to the
// first or last row) along with the preserved goal display column.
func (e *Editor) rowAway(rows int) (at, goal int) {
	r := e.reader()
	y := e.layout.find(e.caret)
	goal = e.goal
	if !e.aiming {
		goal = r.column(e.layout.rows[y], e.caret)
	}
	to := min(max(y+rows, 0), len(e.layout.rows)-1)
	if to == y {
		return e.caret, goal
	}
	return r.place(e.layout.rows[to], goal), goal
}

// Select sets the selection anchor and caret to the given byte offsets.
// If anchor equals caret, the selection is cleared and the caret moves to that offset.
func (e *Editor) Select(anchor, caret int) {
	e.place(e.snap(anchor), e.snap(caret))
}

// Unit identifies the granularity of a text selection.
type Unit uint8

// Selection units for [Editor.SelectUnit].
const (
	Character Unit = iota // Collapsed selection at a single position.
	Word                  // Word or whitespace run around the position.
	Line                  // Logical line excluding its line break.
	All                   // Entire text value.
)

// SelectUnit selects the unit containing the caret and places the caret at its end.
func (e *Editor) SelectUnit(unit Unit) {
	e.place(e.around(e.caret, unit))
}

// around returns the [from, to) byte range of the unit enclosing at.
func (e *Editor) around(at int, unit Unit) (from, to int) {
	switch {
	case unit == Word && e.rules.Mask == 0:
		return e.word(at)
	case unit == Word, unit == Line:
		return e.lineStart(at), e.lineEnd(at)
	case unit == All:
		return 0, len(e.value)
	}
	return at, at
}

// hold tracks an active pointer-drag selection gesture.
type hold struct {
	on       bool
	unit     Unit
	from, to int // Initial anchor unit selected on press, kept selected while dragging.
}

// Press handles a mouse press at viewport cell (x, y). Single clicks place the caret,
// double clicks select a word, and triple clicks select a line. If extend is true, the
// selection extends from the existing anchor instead.
func (e *Editor) Press(x, y, clicks int, extend bool) {
	at := e.at(x, y)
	unit := Unit((max(clicks, 1) - 1) % 3)
	from, to := e.around(at, unit)
	if extend {
		e.hold = hold{true, unit, e.anchor, e.anchor}
		e.dragTo(at)
		return
	}
	e.hold = hold{true, unit, from, to}
	e.place(from, to)
}

// Drag extends an active pointer selection to viewport cell (x, y), which may lie outside
// the viewport, snapping to the unit established on [Editor.Press]. It reports whether a
// drag gesture is active.
func (e *Editor) Drag(x, y int) bool {
	if e.hold.on {
		e.dragTo(e.at(x, y))
	}
	return e.hold.on
}

// Release ends any active pointer-drag selection gesture.
func (e *Editor) Release() { e.hold = hold{} }

func (e *Editor) dragTo(at int) {
	// The value may have changed since the button was pressed.
	start, end := e.snap(e.hold.from), e.snap(e.hold.to)
	from, to := e.around(at, e.hold.unit)
	if at < start {
		e.place(end, from)
	} else {
		e.place(start, max(to, end))
	}
}

// at maps viewport coordinates (x, y), clamped to the layout, to a byte offset in the text.
func (e *Editor) at(x, y int) int {
	if e.rules.Mask < 0 {
		return e.caret // Hidden text has no rendered cells to hit-test.
	}
	i := min(max(e.top+y, 0), len(e.layout.rows)-1)
	r := e.reader()
	return r.place(e.layout.rows[i], e.left+x)
}
