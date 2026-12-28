// Package fuzzy matches what a user types against the names of things.
package fuzzy

import (
	"slices"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/span"
	"github.com/lotekrelay/matrix/internal/uni"
)

// What a character that matches adds to a score, and what it adds more at the start of a word, and right behind the
// match before it.
const (
	hitScore       = 10
	wordStartScore = 15
	runScore       = 12
)

// Match reports whether candidate has the characters of query in the same order, in upper or lower case, and returns a
// score and the parts that match.
//
// It takes, of all the ways that query matches, the one with the highest score, and of those the leftmost.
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
	// best[i*n+j] is the highest score of the first i+1 characters of the query with the last of them at text[j], or 0 if
	// it cannot be there.
	var small [512]int
	best := small[:]
	if len(q)*n > len(best) {
		best = make([]int, len(q)*n)
	}
	last := 0
	for i, r := range q {
		before := 0 // The best of the row above, up to the column before the last.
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

// runsOf returns the parts of s that the characters at the given indexes make up, which have to be in order.
func runsOf[R span.RangeOf](s string, indexes []int) []R {
	var parts []R
	first, start := 0, 0 // Where the open part and the character start.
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
