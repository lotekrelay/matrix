package edit

import "github.com/lotekrelay/matrix/internal/uni"

// Motion is a way for the caret to go.
type Motion uint8

// Motions.
const (
	Back        Motion = iota // To the character before, or to the start of the selection.
	Forward                   // To the character after, or to the end of the selection.
	WordBack                  // To the start of the word before.
	WordForward               // To the end of the word after.
	LineStart                 // To the start of the line, in whatever row that is.
	LineEnd                   // To the end of the line.
	RowUp                     // To the row above.
	RowDown                   // To the row below.
	PageUp                    // Up by as many rows as are in view, but one.
	PageDown                  // Down by as many.
	TextStart                 // To the start of the text.
	TextEnd                   // To the end of the text.
)

// Move moves the caret. The selection ends there if extend is true, and is dropped otherwise. It reports whether there
// is such a motion: a single line has no other rows to go to.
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

// target returns where a motion within the text takes the caret.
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
			return start // Where the words are would tell something about the value.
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

// climb returns by how many rows a motion goes down, or 0 if it is not one from row to row.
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

// rowAway returns the place that is a number of rows below the caret, or as many as there are, and the column that it
// aims for: the one that the caret had before the first of such moves.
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

// Select selects the text between two places, and puts the caret at the second one. If they are the same, it only moves
// the caret.
func (e *Editor) Select(anchor, caret int) {
	e.place(e.snap(anchor), e.snap(caret))
}

// Unit is a part of a text to select as a whole.
type Unit uint8

// Units.
const (
	Character Unit = iota // Nothing but the place itself.
	Word                  // A word, or the white space between two.
	Line                  // A line, without its line break.
	All                   // The whole text.
)

// SelectUnit selects the unit that the caret is in, and puts the caret at its end.
func (e *Editor) SelectUnit(unit Unit) {
	e.place(e.around(e.caret, unit))
}

// around returns where the unit that surrounds a place starts and ends.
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

// hold is a mouse button that is held down on the text.
type hold struct {
	on       bool
	unit     Unit
	from, to int // What was selected when it was pressed. That stays selected.
}

// Press is a mouse button that goes down on a cell of the view. It puts the caret there, or selects the word with two
// clicks in a row and the line with three. If extend is true, the selection goes from its anchor to there instead.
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

// Drag is the mouse going to a cell, which can be outside of the view, with the button held down. The selection goes
// from where it was pressed to there, by whole words or lines after two or three clicks. It reports whether the button
// was pressed on the text.
func (e *Editor) Drag(x, y int) bool {
	if e.hold.on {
		e.dragTo(e.at(x, y))
	}
	return e.hold.on
}

// Release is the mouse button going up.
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

// at returns the place that a cell of the view shows. The cell can be outside of it.
func (e *Editor) at(x, y int) int {
	if e.rules.Mask < 0 {
		return e.caret // There is nothing to point at.
	}
	i := min(max(e.top+y, 0), len(e.layout.rows)-1)
	r := e.reader()
	return r.place(e.layout.rows[i], e.left+x)
}
