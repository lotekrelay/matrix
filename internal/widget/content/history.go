package content

import (
	"slices"
)

// stretch represents a half-open line index range [lo, hi).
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

// history holds an immutable snapshot of log lines so mutations to the caller's
// slice are still detected. Successive snapshots share their unchanged prefix.
type history struct {
	lines []string
	first int // total lines dropped from the front; line i has stable sequence number first+i
	start int // sequence number displayed as line 1 (reset when the entire buffer is replaced)
}

// follow produces the next history snapshot for lines and returns the index ranges
// whose content changed. It detects ring-buffer drops from the front by matching
// the surviving run of lines.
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
		own = own[:keep:keep] // Cap capacity so append does not overwrite older snapshots.
	}
	next = &history{lines: append(own, lines[keep:]...), first: h.first + dropped, start: h.start}
	if countOf(changed) == min(len(h.lines)-dropped, len(lines)) {
		next.start = next.first // All prior lines were replaced; restart displayed line numbering.
	}
	return next, changed
}

// compareLines returns contiguous index ranges where old and lines differ over their overlapping length.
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

// longestRun returns the index in old where the longest matching prefix of lines starts.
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
	// Build the KMP failure table over lines to find the longest prefix match in old.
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
