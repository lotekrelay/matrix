package matrix

import (
	"math/bits"
	"sort"
)

// matchIndex tracks matching line indices in a compact rank/select bitset
// (16 bytes per 64 rows on 64-bit hosts). It is not changed once made.
type matchIndex struct {
	words  []uint64
	before []int // Matches ahead of each word, and behind the last one all of them.
}

func indexMatches(words []uint64) matchIndex {
	s := matchIndex{words, make([]int, len(words)+1)}
	for i, word := range words {
		s.before[i+1] = s.before[i] + bits.OnesCount64(word)
	}
	return s
}

func (s matchIndex) Len() int {
	if len(s.before) == 0 {
		return 0
	}
	return s.before[len(s.words)]
}

// at maps a 0-based match rank to its source line index, or -1 if out of range.
func (s matchIndex) at(rank int) int {
	if rank < 0 || rank >= s.Len() {
		return -1
	}
	i := sort.Search(len(s.words), func(i int) bool { return s.before[i+1] > rank })
	word := s.words[i]
	for range rank - s.before[i] {
		word &= word - 1
	}
	return i*64 + bits.TrailingZeros64(word)
}

// index returns the number of matches strictly before line i and whether line i matches.
func (s matchIndex) index(i int) (int, bool) {
	if i < 0 || i/64 >= len(s.words) {
		return s.Len(), false
	}
	word, mask := s.words[i/64], uint64(1)<<(i%64)
	return s.before[i/64] + bits.OnesCount64(word&(mask-1)), word&mask != 0
}
