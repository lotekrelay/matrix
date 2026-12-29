// Package edit is the model of a text field: a value with a caret, a selection and a history, what a user does to them,
// and the part of it that is in view.
//
// It knows nothing of keys, themes or components. A component maps keys and the mouse to the methods of an [Editor],
// and shows what [Editor.Draw] returns.
//
// The value belongs to the component, or to its parent. An Editor changes ahead of it, and [Editor.Settle] brings the
// two together in each render. A copy of an Editor is independent of it, so a render works on a copy, and does the same
// to the Editor that the handlers have once it is committed:
//
//	e := live                      // In a render.
//	e.Settle(value, rules)
//	e.Fit(size)
//	rows := e.Draw(look)
//
//	live.Settle(value, rules)      // When it is committed.
//	live.Fit(size)
//
//	before := live.Value()         // In a handler.
//	live.Move(edit.WordForward, shift)
//	if live.Value() != before {
//		onChange(live.Value())
//	}
//
// Places in the value are byte offsets. One from outside that is inside of a character stands for the end of it.
package edit

// Rules are what can be done to a value.
type Rules struct {
	MaxLength int  // Most characters, with line breaks. Zero is any number.
	MaxLines  int  // Most lines. Zero is any number.
	Single    bool // The value is one line whatever is in it.
	ReadOnly  bool // The value cannot be changed, but text can be selected.
	Mask      rune // Shown in place of each character. Zero shows the value, and a negative one nothing.
}

// Size is the room for the text.
type Size struct {
	Width  int  // Cells in a row. Zero is not known yet.
	Height int  // Rows in view. Zero has all of them in view.
	Wrap   bool // Wraps lines that are wider. One column stays free, for the caret after a full row.
}

// Editor is a value that is being edited. [New] returns one. It is not safe for concurrent use.
type Editor struct {
	draft
	rules   Rules
	shown   draft  // What was settled last.
	pending *draft // A change that the owner of the value has not taken yet.

	goal   int  // The column that moves from row to row aim for,
	aiming bool // if the last thing done was one.
	run    run  // What the last change was, if the next can be part of the same step.
	hold   hold
	pick   pick

	view
	viewed  view // The view when it was last moved to the caret, which takes reading the rows in it.
	settled bool // Nothing was done since it was settled.
}

// New returns an editor of value, with the caret at its end.
func New(value string, rules Rules) Editor {
	end := selection{len(value), len(value)}
	e := Editor{draft: draft{content: newContent(value, rules.Single), selection: end}, rules: rules, settled: true}
	e.shown = e.draft
	e.show()
	return e
}

// Settle brings the editor in line with value, which is the one to show. The owner of it may have taken the last
// change, not taken it yet, or made something else of it, and then the caret stays where it was in the text. Any other
// value is a new text. The caret goes to its end, and Undo brings the old one back. Settling the same value again does
// nothing.
func (e *Editor) Settle(value string, rules Rules) {
	changed := value != e.shown.value
	if changed && e.settled {
		e.origin = e.top
	}
	if value != e.value {
		var pending *draft
		if !changed {
			ahead := e.draft
			e.draft, pending = e.shown, &ahead
			e.anchor = e.caret
		} else if e.pending != nil && value == e.pending.value {
			e.draft = *e.pending
		} else if e.value != e.shown.value {
			// With changes in quick succession, the owner can still be at the one before the last.
			ahead := e.draft
			e.amend(value)
			pending = &ahead
		} else {
			e.replace(value)
			if e.resting {
				e.top, e.left = 0, 0 // Another text, which nobody has scrolled.
			}
		}
		e.pending, e.run, e.aiming = pending, runNone, false
	} else if changed {
		e.pending = nil
	}
	if e.single != rules.Single {
		e.single = rules.Single
		e.caret, e.anchor = e.snap(e.caret), e.snap(e.anchor)
	}
	e.rules, e.shown, e.settled = rules, e.draft, true
	e.show()
}

// Fit lays the text out for size. The view stays where it is as long as it has the caret in it and does not go beyond
// the text.
func (e *Editor) Fit(size Size) {
	e.size = size
	e.show()
}

// Value returns the value, with all changes.
func (e *Editor) Value() string { return e.value }

// Caret is where the caret is in a value.
type Caret struct {
	Line   int // Line that it is in, from 0.
	Column int // Characters before it in the line.
	Offset int // Bytes before it in the value.
	Anchor int // Offset of the other end of the selection. It is Offset if nothing is selected.
}

// Caret returns where the caret is, and what is selected.
func (e *Editor) Caret() Caret {
	return Caret{
		Line:   e.layout.rows[e.layout.find(e.caret)].line,
		Column: count(e.value[e.lineStart(e.caret):e.caret]),
		Offset: e.caret,
		Anchor: e.anchor,
	}
}

// Selected returns the selected text, to copy it. It is empty for a value with a mask, which is not to be given away.
func (e *Editor) Selected() string {
	if e.rules.Mask != 0 {
		return ""
	}
	from, to := e.selected()
	if e.single {
		return e.value[from:to]
	}
	return unixBreaks(e.value[from:to])
}

// HasSelection reports whether anything is selected.
func (e *Editor) HasSelection() bool { return e.caret != e.anchor }

// selected returns where the selection starts and ends.
func (e *Editor) selected() (from, to int) {
	return min(e.caret, e.anchor), max(e.caret, e.anchor)
}

// place moves both ends of the selection, and the view to the caret.
func (e *Editor) place(anchor, caret int) {
	e.anchor, e.caret = anchor, caret
	e.aiming, e.run = false, runNone
	if e.value == e.shown.value {
		e.shown.selection = e.selection // For when the owner does not take the next change.
	}
	if e.settled {
		e.origin, e.settled = e.top, false
	}
	e.scrolled = false
	e.show()
}
