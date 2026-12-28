package diff

import (
	"slices"
)

// match returns the indexes of the elements that a and b have in common, in order, so that as few as possible are left
// out. If more than maxEdits are, it settles for few.
func match(a, b []string, maxEdits int) [][2]int {
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}
	matches := make([][2]int, 0, min(len(a), len(b)))
	for i := range start {
		matches = append(matches, [2]int{i, i})
	}
	if start < endA && start < endB {
		// Elements that only one side has match nothing, so they need not be searched.
		ids := make(map[string]int, endA-start)
		inBoth := make(map[int]bool)
		for _, s := range a[start:endA] {
			if _, ok := ids[s]; !ok {
				ids[s] = len(ids)
			}
		}
		for _, s := range b[start:endB] {
			if id, ok := ids[s]; ok {
				inBoth[id] = true
			}
		}
		common := func(from []string) (elements, indexes []int) {
			for i, s := range from {
				if id, ok := ids[s]; ok && inBoth[id] {
					elements, indexes = append(elements, id), append(indexes, start+i)
				}
			}
			return elements, indexes
		}
		elementsA, indexesA := common(a[start:endA])
		elementsB, indexesB := common(b[start:endB])
		for x, y := 0, 0; x < len(elementsA) && y < len(elementsB); {
			var found [][2]int
			var dx, dy int
			found, dx, dy = search(elementsA[x:], elementsB[y:], maxEdits)
			for _, m := range found {
				matches = append(matches, [2]int{indexesA[x+m[0]], indexesB[y+m[1]]})
			}
			x, y = x+dx, y+dy
		}
	}
	for i := range len(a) - endA {
		matches = append(matches, [2]int{endA + i, endB + i})
	}
	return matches
}

// search returns the matches on the shortest way from a to b, and how far into both they are for. That is all of them,
// unless the way takes more than maxEdits: then it is the one that gets the furthest with that many.
//
// It is the greedy algorithm by Myers. On each diagonal k = x-y it keeps the furthest x that can be reached with a
// number of edits, which follows from the furthest ones on the diagonals next to it with one edit less.
func search(a, b []int, maxEdits int) (matches [][2]int, endA, endB int) {
	n, m := len(a), len(b)
	limit := min(n+m, maxEdits)
	furthest := make([]int32, 2*limit+3)
	center := limit + 1
	var trace [][]int32 // For each number of edits, the furthest x on the diagonals from -edits to edits.

	// Whether the best way to diagonal k is an insertion, from the one above, and not a deletion.
	inserts := func(row []int32, center, edits, k int) bool {
		return k == -edits || k != edits && row[center+k-1] < row[center+k+1]
	}
	var x, y, edits int
	done := false
	for ; !done; edits++ {
		best := -1
		for k := -edits; k <= edits && !done; k += 2 {
			at := 0
			switch {
			case edits == 0:
			case inserts(furthest, center, edits, k):
				at = int(furthest[center+k+1])
			default:
				at = int(furthest[center+k-1]) + 1
			}
			for at < n && at-k < m && a[at] == b[at-k] {
				at++
			}
			furthest[center+k] = int32(at)
			if at > n || at-k > m {
				continue // Past the end of one side.
			}
			if done = at == n && at-k == m; done || at+at-k > best {
				best, x, y = at+at-k, at, at-k
			}
		}
		trace = append(trace, slices.Clone(furthest[center-edits:center+edits+1]))
		done = done || edits == limit
	}
	endA, endB = x, y

	for edits--; edits > 0; edits-- {
		row := trace[edits-1]
		k := x - y
		var fromX, fromK int
		if inserts(row, edits-1, edits, k) {
			fromK = k + 1
			fromX = int(row[edits-1+fromK])
		} else {
			fromK = k - 1
			fromX = int(row[edits-1+fromK])
		}
		for x > fromX && y > fromX-fromK {
			x--
			y--
			matches = append(matches, [2]int{x, y})
		}
		x, y = fromX, fromX-fromK
	}
	for x > 0 && y > 0 {
		x--
		y--
		matches = append(matches, [2]int{x, y})
	}
	slices.Reverse(matches)
	return matches, endA, endB
}
