package edit

import (
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
)

// pick tracks the currently cycled completion index for a specific input value.
type pick struct {
	value string // Input value when index was chosen; mismatches reset to 0.
	index int
}

// Completion returns the remaining suffix of the active candidate in values that matches
// the current text as a case-insensitive prefix. It returns "" when no candidate matches,
// the caret is not at the end, a selection is active, or the editor is read-only or masked.
func (e *Editor) Completion(values []string) string {
	found := e.completions(values)
	if len(found) == 0 {
		return ""
	}
	return found[e.picked(len(found))].rest
}

// PickCompletion shifts the active completion index by a signed offset (wrapping around)
// and reports whether any matching candidates exist.
func (e *Editor) PickCompletion(values []string, by int) bool {
	n := len(e.completions(values))
	if n > 0 {
		e.pick = pick{e.value, ((e.picked(n)+by)%n + n) % n}
	}
	return n > 0
}

// Complete replaces the current text with the active matching candidate from values
// and reports whether a completion was applied.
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
	rest  string // Suffix of value following the matched prefix.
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

// prefixEnd returns the byte offset in s after a case-insensitive match of prefix,
// or -1 if s does not begin with prefix on a grapheme cluster boundary.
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
