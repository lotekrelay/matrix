package edit

import (
	"slices"
	"strings"
)

// historyLimit is the maximum number of undo/redo steps retained.
const historyLimit = 256

// selection holds the caret and selection anchor byte offsets.
type selection struct {
	caret, anchor int
}

// change records a single reversible edit at byte offset at.
// before and after are cloned strings so history entries do not pin old backing buffers.
type change struct {
	at            int
	before, after string
	from, to      selection // Selection state before and after the change.
}

// difference builds a minimal change record transforming before into after.
func difference(before, after string, from, to selection) change {
	prefix, suffix := common(before, after)
	return change{
		at:     prefix,
		before: strings.Clone(before[prefix : len(before)-suffix]),
		after:  strings.Clone(after[prefix : len(after)-suffix]),
		from:   from,
		to:     to,
	}
}

// undone applies the inverse of ch to c.
func (ch *change) undone(c *content) content {
	return c.splice(ch.at, ch.at+len(ch.after), ch.before)
}

// redone applies ch to c.
func (ch *change) redone(c *content) content {
	return c.splice(ch.at, ch.at+len(ch.before), ch.after)
}

// draft bundles text content, selection, and undo/redo history.
// History slices are never mutated in place, making shallow value copies independent.
type draft struct {
	content
	selection
	undo, redo []change
}

// push appends ch to a clipped copy of steps, dropping the oldest entry if historyLimit is exceeded.
func push(steps []change, ch change) []change {
	kept := steps[max(0, len(steps)+1-historyLimit):]
	return append(slices.Clip(kept), ch)
}

// amend reconciles the draft with an owner-modified value, folding the adjustment into the top undo step.
func (d *draft) amend(value string) {
	was, from := d.content, d.selection
	d.content = newContent(value, was.single)
	d.redo = nil
	caret := d.snap(carry(from.caret, was.value, value))
	d.selection = selection{caret, caret}
	last := len(d.undo) - 1
	if last < 0 {
		return
	}
	top := d.undo[last]
	origin := top.undone(&was)
	d.undo = slices.Clip(d.undo[:last])
	if origin.value != value {
		d.undo = append(d.undo, difference(origin.value, value, top.from, d.selection))
	}
}

// replace swaps in an unrelated value as a new undo step and moves the caret to its end.
func (d *draft) replace(value string) {
	from, end := d.selection, selection{len(value), len(value)}
	d.undo, d.redo = push(d.undo, difference(d.value, value, from, end)), nil
	d.content, d.selection = newContent(value, d.single), end
}

// carry maps byte offset at from before to its corresponding position in after.
func carry(at int, before, after string) int {
	prefix, suffix := common(before, after)
	switch {
	case at <= prefix:
		return at
	case at >= len(before)-suffix:
		return at + len(after) - len(before)
	}
	return min(at, len(after)-suffix)
}

// run classifies consecutive small edits that coalesce into a single undo step.
type run uint8

const (
	runNone    run = iota // Do not coalesce with the previous undo step.
	runType               // Consecutive character insertions.
	runBack               // Consecutive backward deletions.
	runForward            // Consecutive forward deletions.
)

// record pushes ch onto the undo stack, coalescing it into the top entry when part of the same run.
func (e *Editor) record(ch change, kind run) {
	last := len(e.undo) - 1
	e.redo = nil
	if kind != runNone && kind == e.run && last >= 0 {
		if joined, ok := join(e.undo[last], ch, kind); ok {
			e.undo = append(slices.Clip(e.undo[:last]), joined)
			return
		}
	}
	e.undo = push(e.undo, ch)
}

// join attempts to merge ch into top under the coalescing rules for kind.
func join(top, ch change, kind run) (joined change, ok bool) {
	joined = top
	joined.to = ch.to
	switch kind {
	case runType:
		// Start a new undo step at the beginning of a new word after whitespace.
		if ch.before != "" || ch.at != top.at+len(top.after) || startsWord(top.after, ch.after) {
			return top, false
		}
		joined.after += ch.after
	case runBack:
		if top.after != "" || ch.at+len(ch.before) != top.at {
			return top, false
		}
		joined.at = ch.at
		joined.before = ch.before + top.before
	case runForward:
		if top.after != "" || ch.at != top.at {
			return top, false
		}
		joined.before += ch.before
	}
	return joined, true
}

func startsWord(text, typed string) bool {
	return endsInSpace(text) && !startsWithSpace(typed)
}

// Undo reverts the most recent edit step. Contiguous typing is grouped by word,
// and consecutive single-character deletions in the same direction form one step.
func (e *Editor) Undo() {
	last := len(e.undo) - 1
	if last < 0 || e.rules.ReadOnly {
		return
	}
	ch := e.undo[last]
	e.content = ch.undone(&e.content)
	e.undo, e.redo = e.undo[:last], push(e.redo, ch)
	e.place(ch.from.anchor, ch.from.caret)
}

// Redo reapplies the most recently undone edit step.
func (e *Editor) Redo() {
	last := len(e.redo) - 1
	if last < 0 || e.rules.ReadOnly {
		return
	}
	ch := e.redo[last]
	e.content = ch.redone(&e.content)
	e.undo, e.redo = push(e.undo, ch), e.redo[:last]
	e.place(ch.to.anchor, ch.to.caret)
}
