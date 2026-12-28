package content

import (
	"slices"
)

// stretch is the lines of a log from lo up to hi, by their index.
type stretch struct{ lo, hi int }

func countOf(stretches []stretch) (n int) {
	for _, s := range stretches {
		n += s.hi - s.lo
	}
	return n
}

func touches(stretches []stretch, lo, hi int) bool {
	return slices.ContainsFunc(stretches, func(s stretch) bool { return s.lo < hi && lo < s.hi })
}

// history is an own copy of the lines of a log, so that a change to them is found even if they are changed in place.
// It does not change. One that continues another shares what it can with it.
type history struct {
	lines []string
	first int // How many lines were dropped ahead of these. Line i is number first+i for good.
	start int // The number that counts as the first one, since all lines before it were replaced.
}

// follow returns the log with lines as its next content, and those of them that stand where another line has been.
// Lines that were dropped from the front are recognized by the run of lines that is left.
func (h *history) follow(lines []string) (next *history, changed []stretch) {
	dropped := 0
	changed = compareLines(h.lines, lines)
	if len(changed) > 0 && changed[0].lo < len(h.lines)-1 {
		if at := longestRun(h.lines, lines); at > 0 {
			moved := compareLines(h.lines[at:], lines)
			shared := min(len(h.lines)-at, len(lines))
			same := shared - countOf(moved)
			if 2*same >= shared && same > min(len(h.lines), len(lines))-countOf(changed) {
				dropped, changed = at, moved
			}
		}
	}
	own := h.lines[dropped:]
	keep := min(len(own), len(lines))
	if len(changed) > 0 {
		keep = changed[0].lo
	} else if dropped == 0 && len(lines) == len(own) {
		return h, nil
	}
	if keep < len(own) {
		own = own[:keep:keep] // An older log still has what comes after.
	}
	next = &history{lines: append(own, lines[keep:]...), first: h.first + dropped, start: h.start}
	if countOf(changed) == min(len(h.lines)-dropped, len(lines)) {
		next.start = next.first // Nothing is left of what was numbered.
	}
	return next, changed
}

// compareLines returns where lines differ from old, as far as there are both.
func compareLines(old, lines []string) (changed []stretch) {
	for i := range min(len(old), len(lines)) {
		if old[i] == lines[i] {
			continue
		}
		if last := len(changed) - 1; last >= 0 && changed[last].hi == i {
			changed[last].hi++
		} else {
			changed = append(changed, stretch{i, i + 1})
		}
	}
	return changed
}

// longestRun returns where in old the longest run of lines is that lines begins with.
func longestRun(old, lines []string) (at int) {
	if len(lines) == 0 {
		return 0
	}
	if at = slices.Index(old, lines[0]); at < 0 {
		return 0
	}
	if at > 0 && len(compareLines(old[at:], lines)) == 0 {
		return at
	}
	// This is the search by Knuth, Morris and Pratt: back[n-1] is how many of the first n lines are also the last ones
	// of these, all n aside.
	back := make([]int, len(lines))
	extend := func(n int, line string) int {
		for n > 0 && (n == len(lines) || lines[n] != line) {
			n = back[n-1]
		}
		if lines[n] == line {
			n++
		}
		return n
	}
	for i := 1; i < len(lines); i++ {
		back[i] = extend(back[i-1], lines[i])
	}
	at = 0
	run, longest := 0, 0
	for i, line := range old {
		if run = extend(run, line); run > longest {
			at, longest = i+1-run, run
		}
	}
	return at
}
