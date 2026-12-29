package edit

import (
	"strings"
	"unicode"
)

// Type inserts typed text at the caret, replacing any active selection.
// If [Rules] do not permit the entire text, Type does nothing.
func (e *Editor) Type(text string) {
	from, to := e.selected()
	if e.single {
		if text = oneLine(text); text == "" {
			return
		}
	}
	e.change(from, to, text, true, runType)
}

// Newline inserts a line break at the caret (replacing any selection) if [Rules] allow it.
// It returns false in single-line mode and true otherwise.
func (e *Editor) Newline() bool {
	if e.single {
		return false
	}
	from, to := e.selected()
	e.change(from, to, "\n", true, runNone)
	return true
}

// Paste sanitizes clipboard text (stripping control characters) and inserts as much of it as
// [Rules] allow at the caret, replacing any selection. In single-line mode, tabs and internal
// line breaks are converted to spaces.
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

// Insert replaces the selection (or inserts at the caret) with as much of text as [Rules] allow.
// Passing an empty string deletes the selection.
func (e *Editor) Insert(text string) {
	from, to := e.selected()
	e.change(from, to, text, false, runNone)
}

// Replace substitutes byte range [start, end) with as much of text as [Rules] allow and places
// the caret after the inserted text. Grapheme clusters partially intersecting [start, end) are
// replaced in full.
func (e *Editor) Replace(start, end int, text string) {
	from, to := e.snap(start), e.snap(end)
	if end <= start {
		to = from
	} else if from > start && from > 0 {
		from = e.prev(from)
	}
	e.change(from, to, text, false, runNone)
}

// Adopt replaces the value with text returned from an external editor.
// A trailing newline added by the external editor is stripped unless the current value already ends with one.
func (e *Editor) Adopt(text string) {
	text, value := unixBreaks(text), unixBreaks(e.value)
	if !strings.HasSuffix(value, "\n") {
		text = strings.TrimSuffix(text, "\n")
	}
	if text != value {
		e.change(0, len(e.value), text, false, runNone)
	}
}

// Delete removes the active selection, or if none exists, the text between the caret and the
// destination of motion m. Word and line-end motions do not cross line boundaries; at a line
// edge, they delete only the adjacent line break.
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

// change replaces byte range [from, to) with text (truncated to fit e.rules unless whole is true)
// and moves the caret to the end of the inserted text.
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
			now.length, now.measured = e.length, e.measured // CRLF and LF both count as one cluster.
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
	// Inserted bytes may combine into a single grapheme cluster with trailing text.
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
