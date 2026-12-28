package edit

import (
	"strings"
	"unicode"
)

// Type puts text that was typed in place of the selection, or at the caret. If the rules have no room for all of it, it
// does nothing.
func (e *Editor) Type(text string) {
	from, to := e.selected()
	if e.single {
		if text = oneLine(text); text == "" {
			return
		}
	}
	e.change(from, to, text, true, runType)
}

// Newline breaks the line at the caret, if the rules have room for another one. It reports whether there can be line
// breaks at all.
func (e *Editor) Newline() bool {
	if e.single {
		return false
	}
	from, to := e.selected()
	e.change(from, to, "\n", true, runNone)
	return true
}

// Paste puts as much of text from the clipboard as the rules have room for in place of the selection, or at the caret,
// without control characters. In a single line, a space takes the place of a tab, and of a line break between two
// lines.
func (e *Editor) Paste(text string) {
	if text = e.clean(text); text != "" {
		e.Insert(text)
	}
}

func (e *Editor) clean(text string) string {
	if e.single {
		text = oneLine(text)
	} else {
		text = unixBreaks(text)
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' && e.single:
			return ' '
		case r == '\t', r == '\n':
			return r
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, text)
}

// Insert puts as much of text as the rules have room for in place of the selection, or at the caret. With an empty text
// it deletes the selection.
func (e *Editor) Insert(text string) {
	from, to := e.selected()
	e.change(from, to, text, false, runNone)
}

// Replace puts as much of text as the rules have room for in place of the bytes from start up to end, and the caret
// after it. Characters that are only partly between the two are replaced as a whole.
func (e *Editor) Replace(start, end int, text string) {
	from, to := e.snap(start), e.snap(end)
	if end <= start {
		to = from
	} else if from > start && from > 0 {
		from = e.prev(from)
	}
	e.change(from, to, text, false, runNone)
}

// Adopt replaces the value with what an external editor has made of it. Many of those put a line break at the end of a
// text, which is dropped if the value has none.
func (e *Editor) Adopt(text string) {
	text, value := unixBreaks(text), unixBreaks(e.value)
	if !strings.HasSuffix(value, "\n") {
		text = strings.TrimSuffix(text, "\n")
	}
	if text != value {
		e.change(0, len(e.value), text, false, runNone)
	}
}

// Delete deletes the selection, or if there is none, what is between the caret and where a motion takes it. A word does
// not reach beyond the line: at the edge of that, only the line break goes. The same is true of the end of the line.
func (e *Editor) Delete(m Motion) {
	from, to := e.selected()
	kind := runNone
	if from == to {
		target := e.deleteTo(m)
		from, to = min(e.caret, target), max(e.caret, target)
		switch m {
		case Back:
			kind = runBack
		case Forward:
			kind = runForward
		}
	}
	if from < to {
		e.change(from, to, "", false, kind)
	}
}

func (e *Editor) deleteTo(m Motion) int {
	switch {
	case m == WordBack && e.caret == e.lineStart(e.caret):
		m = Back
	case (m == WordForward || m == LineEnd) && e.caret == e.lineEnd(e.caret):
		m = Forward
	}
	if rows := e.climb(m); rows != 0 {
		to, _ := e.rowAway(rows)
		return to
	}
	return e.target(m)
}

// change puts text, or as much of it as the rules allow, in place of the bytes from one place to another, and the caret
// after it. If whole is true, text that does not fit changes nothing.
func (e *Editor) change(from, to int, text string, whole bool, kind run) {
	if e.rules.ReadOnly {
		return
	}
	if e.rules.MaxLength > 0 {
		e.measure()
	}
	now, was := e.content, e.selection
	if e.single {
		text = oneLine(text)
	} else {
		text = unixBreaks(text)
		if now.returns {
			from, to = len(unixBreaks(now.value[:from])), len(unixBreaks(now.value[:to]))
			now = newContent(unixBreaks(now.value), false)
			now.length, now.measured = e.length, e.measured // A \r\n is one character as well.
		}
	}
	fit := now.limit(e.rules, from, to, text)
	if whole && fit != text {
		return
	}
	if fit == now.value[from:to] {
		at := e.caret
		if !e.returns {
			at = to
		}
		e.place(at, at)
		return
	}
	before := e.content
	e.content = now.splice(from, to, fit)
	// What was put in can have become one character with what follows.
	at := e.snap(from + len(fit))
	after := selection{at, at}
	if before.returns && !e.single {
		e.record(difference(before.value, e.value, was, after), runNone)
	} else {
		e.record(change{
			at:     from,
			before: strings.Clone(before.value[from:to]),
			after:  strings.Clone(fit),
			from:   was,
			to:     after,
		}, kind)
	}
	e.place(at, at)
	e.run = kind
}
