// Package fuzzy implements case-insensitive subsequence matching and scoring.
package fuzzy

import (
	"slices"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/span"
	"github.com/lotekrelay/matrix/internal/uni"
)

// Scoring weights for matched characters, word-boundary bonuses, and consecutive runs.
const (
	hitScore       = 10
	wordStartScore = 15
	runScore       = 12
)

// Match performs a case-insensitive subsequence match of query against candidate.
// When query matches, it returns ok=true, the highest alignment score (breaking
// ties in favor of the leftmost match), and the matched byte ranges in candidate.
func Match[R span.RangeOf](query, candidate string) (score int, parts []R, ok bool) {
	q := uni.NewQuery(query)
	if len(q) == 0 {
		return 1, nil, true
	}
	if !q.Matches(candidate) {
		return 0, nil, false
	}
	var few [64]rune
	text := few[:0]
	for _, r := range candidate {
		text = append(text, r)
	}
	n := len(text)
	hit := func(j int) int {
		if j == 0 || text[j-1] == ' ' || text[j-1] == ':' || text[j-1] == '-' {
			return hitScore + wordStartScore
		}
		return hitScore
	}
	// best[i*n+j] stores the maximum score for matching q[:i+1] ending at text[j],
	// or 0 if no such match exists.
	var small [512]int
	best := small[:]
	if len(q)*n > len(best) {
		best = make([]int, len(q)*n)
	}
	last := 0
	for i, r := range q {
		before := 0 // Maximum score in row i-1 across columns < j.
		for j := i; j < n; j++ {
			run := 0
			if i > 0 && j > 0 {
				run = best[(i-1)*n+j-1]
				before = max(before, run)
			}
			if uni.Fold(text[j]) != r || i > 0 && before == 0 {
				continue
			}
			if run > 0 {
				run += runScore
			}
			best[i*n+j] = hit(j) + max(before, run)
			if i == len(q)-1 && best[i*n+j] > score {
				score, last = best[i*n+j], j
			}
		}
	}

	hits := make([]int, len(q))
	left := score
	for i := len(q) - 1; ; i-- {
		hits[i] = last
		if i == 0 {
			break
		}
		left -= hit(last)
		row := best[(i-1)*n:][:last]
		if last--; row[last] > 0 && row[last]+runScore == left {
			left = row[last]
		} else {
			last = slices.Index(row, left)
		}
	}
	return score, runsOf[R](candidate, hits), true
}

// runsOf converts sorted rune indexes in s into contiguous byte-offset ranges.
func runsOf[R span.RangeOf](s string, indexes []int) []R {
	var parts []R
	first, start := 0, 0 // Byte offsets of the current run start and current rune start.
	for i := 0; len(indexes) > 0; i++ {
		_, size := utf8.DecodeRuneInString(s[start:])
		end := start + size
		if indexes[0] == i {
			if len(indexes) == 1 || indexes[1] != i+1 {
				parts = append(parts, R{Start: first, End: end})
			}
			indexes = indexes[1:]
		} else {
			first = end
		}
		start = end
	}
	return parts
}
