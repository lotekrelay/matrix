package edit

import (
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
)

// pick is which of the values that complete a text the user has gone to.
type pick struct {
	value string // The text. With any other, the pick is the first one.
	index int
}

// Completion returns what the one of values that completes the text adds to it, to show after it. It is empty if there
// is none, if the caret is not at the end, or if the text cannot be completed. Upper and lower case are the same.
func (e *Editor) Completion(values []string) string {
	found := e.completions(values)
	if len(found) == 0 {
		return ""
	}
	return found[e.picked(len(found))].rest
}

// PickCompletion goes on by a number of completions, or back, and starts over at the end. It reports whether there are
// any.
func (e *Editor) PickCompletion(values []string, by int) bool {
	n := len(e.completions(values))
	if n > 0 {
		e.pick = pick{e.value, ((e.picked(n)+by)%n + n) % n}
	}
	return n > 0
}

// Complete replaces the text with its completion, and reports whether there is one.
func (e *Editor) Complete(values []string) bool {
	found := e.completions(values)
	if len(found) == 0 {
		return false
	}
	e.change(0, len(e.value), found[e.picked(len(found))].value, false, runNone)
	return true
}

func (e *Editor) picked(n int) int {
	if e.pick.value != e.value {
		return 0
	}
	return e.pick.index % n
}

type completion struct {
	value string
	rest  string // What it has after the text.
}

func (e *Editor) completions(values []string) []completion {
	if e.value == "" || e.rules.ReadOnly || e.rules.Mask != 0 || e.caret != len(e.value) || e.anchor != e.caret {
		return nil
	}
	var found []completion
	for _, value := range values {
		at := prefixEnd(e.value, value)
		if at < 0 {
			continue
		}
		rest := value[at:]
		if e.single {
			rest = oneLine(rest)
		}
		if rest = e.limit(e.rules, e.caret, e.caret, rest); rest != "" {
			found = append(found, completion{value, rest})
		}
	}
	return found
}

// prefixEnd returns where prefix ends in s, or -1 if s does not start with it.
func prefixEnd(prefix, s string) int {
	at := 0
	for _, r := range prefix {
		have, size := utf8.DecodeRuneInString(s[at:])
		if size == 0 || uni.Fold(have) != uni.Fold(r) {
			return -1
		}
		at += size
	}
	if start, _ := uni.ClusterAt(s, at); start != at {
		return -1
	}
	return at
}
