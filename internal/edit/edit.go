// Package edit implements the state model for a text input or multiline text editor:
// text content, caret, selection, undo/redo history, layout wrapping, and viewport scrolling.
//
// Package edit has no dependency on key bindings, themes, or UI components. Callers translate
// keyboard and mouse events into [Editor] methods and render the rows returned by [Editor.Draw].
//
// The text value is owned by the calling component or its parent. [Editor] applies local edits
// optimistically and reconciles them with the owner's value via [Editor.Settle] on each render.
// Value copies of an [Editor] are independent, so a render pass can operate on a copy and apply
// the same settlement to the live instance upon commit:
//
//	e := live                      // During render.
//	e.Settle(value, rules)
//	e.Fit(size)
//	rows := e.Draw(look)
//
//	live.Settle(value, rules)      // On commit.
//	live.Fit(size)
//
//	before := live.Value()         // In an event handler.
//	live.Move(edit.WordForward, shift)
//	if live.Value() != before {
//		onChange(live.Value())
//	}
//
// Positions in the text are byte offsets. An externally supplied offset inside a grapheme
// cluster snaps to the end of that cluster.
package edit

// Rules configures constraints and display masking for an [Editor].
type Rules struct {
	MaxLength int  // Maximum grapheme clusters, including line breaks; 0 means unlimited.
	MaxLines  int  // Maximum lines; 0 means unlimited.
	Single    bool // Restricts the value to a single line regardless of embedded line breaks.
	ReadOnly  bool // Disallows edits while still permitting selection and navigation.
	Mask      rune // Replacement rune per grapheme cluster; 0 disables masking, < 0 hides all text.
}

// Size specifies the viewport dimensions and wrapping mode for an [Editor].
type Size struct {
	Width  int  // Viewport width in terminal cells; 0 means unconstrained.
	Height int  // Viewport height in rows; 0 displays all rows.
	Wrap   bool // Wraps lines exceeding Width, reserving one column for a trailing caret.
}

// Editor manages an editable text value, selection, undo history, and viewport.
// Create one with [New]. Editor is not safe for concurrent use.
type Editor struct {
	draft
	rules   Rules
	shown   draft  // Draft state at the last Settle call.
	pending *draft // Optimistic local draft not yet echoed back by the value owner.

	goal   int  // Target display column preserved across vertical caret moves.
	aiming bool // Reports whether the last action was a vertical move using goal.
	run    run  // Active edit-coalescing run for undo grouping.
	hold   hold
	pick   pick

	view
	viewed  view // Cached view snapshot from the last follow() pass.
	settled bool // Reports whether no local edits occurred since the last Settle.
}

// New returns an [Editor] initialized with value and rules, with the caret at the end.
func New(value string, rules Rules) Editor {
	end := selection{len(value), len(value)}
	e := Editor{draft: draft{content: newContent(value, rules.Single), selection: end}, rules: rules, settled: true}
	e.shown = e.draft
	e.show()
	return e
}

// Settle reconciles the editor with the owner's current value and rules.
// If the owner accepted, deferred, or modified a recent local change, the caret tracks
// its corresponding position in the text. If value represents an unrelated external replacement,
// the caret moves to the end and the previous text is recorded on the undo stack.
// Settling an unchanged value is a no-op.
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
			// Under rapid edits, the owner may still hold an intermediate value before our latest draft.
			ahead := e.draft
			e.amend(value)
			pending = &ahead
		} else {
			e.replace(value)
			if e.resting {
				e.top, e.left = 0, 0 // Reset scroll offset for a newly replaced value.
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

// Fit updates the viewport size and reflows the layout, keeping the scroll position
// unchanged while the caret remains visible and within bounds.
func (e *Editor) Fit(size Size) {
	e.size = size
	e.show()
}

// Value returns the current text, including any unsettled local edits.
func (e *Editor) Value() string { return e.value }

// Caret describes the caret position and selection anchor within an [Editor].
type Caret struct {
	Line   int // 0-based logical line index.
	Column int // 0-based grapheme cluster column within Line.
	Offset int // Byte offset of the caret in the value.
	Anchor int // Byte offset of the selection anchor; equals Offset when nothing is selected.
}

// Caret returns the current caret position and selection anchor.
func (e *Editor) Caret() Caret {
	return Caret{
		Line:   e.layout.rows[e.layout.find(e.caret)].line,
		Column: count(e.value[e.lineStart(e.caret):e.caret]),
		Offset: e.caret,
		Anchor: e.anchor,
	}
}

// Selected returns the selected text normalized to LF line breaks (except in single-line mode).
// It returns "" when masking is active so masked input cannot be copied.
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

// HasSelection reports whether a non-empty range is selected.
func (e *Editor) HasSelection() bool { return e.caret != e.anchor }

// selected returns the ordered [from, to) byte bounds of the selection.
func (e *Editor) selected() (from, to int) {
	return min(e.caret, e.anchor), max(e.caret, e.anchor)
}

// place updates the selection anchor and caret, resets transient edit state, and scrolls the caret into view.
func (e *Editor) place(anchor, caret int) {
	e.anchor, e.caret = anchor, caret
	e.aiming, e.run = false, runNone
	if e.value == e.shown.value {
		e.shown.selection = e.selection // Preserve selection in case the owner rejects the next edit.
	}
	if e.settled {
		e.origin, e.settled = e.top, false
	}
	e.scrolled = false
	e.show()
}
