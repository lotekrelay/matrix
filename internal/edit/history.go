package edit

import (
	"slices"
	"strings"
)

// historyLimit is the number of steps that can be undone.
const historyLimit = 256

// selection is the caret and the other end of what is selected.
type selection struct {
	caret, anchor int
}

// change is a step of the history: the bytes at a place, before and after it. It has copies of them, since a part of a
// value would keep all of that in memory.
type change struct {
	at            int
	before, after string
	from, to      selection // The selection before and after it.
}

// difference returns the change that turns one value into another.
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

// undone returns c with what the change did taken back.
func (ch *change) undone(c *content) content {
	return c.splice(ch.at, ch.at+len(ch.after), ch.before)
}

// redone returns c with the change made to it.
func (ch *change) redone(c *content) content {
	return c.splice(ch.at, ch.at+len(ch.before), ch.after)
}

// draft is a value with the selection in it and the way that led there. Its slices are never changed in place, so a
// copy of it stays as it is.
type draft struct {
	content
	selection
	undo, redo []change
}

// push returns a copy of steps with ch on top, without the oldest step if there are too many.
func push(steps []change, ch change) []change {
	kept := steps[max(0, len(steps)+1-historyLimit):]
	return append(slices.Clip(kept), ch)
}

// amend replaces the value with what the owner of it has made of the last change. That stays one step.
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

// replace replaces the value with another one, which has nothing to do with it, and puts the caret at its end.
func (d *draft) replace(value string) {
	from, end := d.selection, selection{len(value), len(value)}
	d.undo, d.redo = push(d.undo, difference(d.value, value, from, end)), nil
	d.content, d.selection = newContent(value, d.single), end
}

// carry returns where a place in one value is in another that was made from it.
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

// run is a kind of small change, many of which in a row are one step of the history.
type run uint8

const (
	runNone    run = iota // The next change is a step of its own.
	runType               // Typing.
	runBack               // Deleting characters before the caret.
	runForward            // Deleting characters after it.
)

// record puts ch on the history, or adds it to the step on top if both are of the same run.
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

// join returns the change that does what top and then ch do.
func join(top, ch change, kind run) (joined change, ok bool) {
	joined = top
	joined.to = ch.to
	switch kind {
	case runType:
		// A step ends with the space after a word.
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

// startsWord reports whether typed starts a word after text.
func startsWord(text, typed string) bool {
	return endsInSpace(text) && !startsWithSpace(typed)
}

// Undo takes back the last change. Typing without moving the caret is one change for each word, and deleting one
// character after another is a single one.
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

// Redo makes the change again that Undo has taken back last.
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
