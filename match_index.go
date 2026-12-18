package matrix

import (
	"math/bits"
	"sort"
)

// matchIndex tracks matching line indices in a compact rank/select bitset
// (16 bytes per 64 rows on 64-bit hosts). The partial word lives in the value
// so appending rows never mutates a previously published block slice.
type matchIndex struct {
	blocks []matchBlock
	tail   uint64
}

type matchBlock struct {
	word  uint64
	after int // cumulative match count through this block
}

func (s matchIndex) before(block int) int {
	if block <= 0 {
		return 0
	}
	return s.blocks[block-1].after
}

func (s matchIndex) Len() int {
	return s.before(len(s.blocks)) + bits.OnesCount64(s.tail)
}

func (s *matchIndex) push(word uint64) {
	s.blocks = append(s.blocks, matchBlock{word, s.before(len(s.blocks)) + bits.OnesCount64(word)})
	s.tail = 0
}

func (s *matchIndex) truncate(n int) {
	if n <= 0 {
		s.blocks = nil
		s.tail = 0
		return
	}
	if block := n / 64; block < len(s.blocks) {
		s.tail = s.blocks[block].word
		s.blocks = s.blocks[:block:block]
	}
	s.tail &= (uint64(1) << (n % 64)) - 1
}

func (s matchIndex) word(block int) uint64 {
	if block == len(s.blocks) {
		return s.tail
	}
	return s.blocks[block].word
}

// at maps a 0-based match rank to its source line index, or -1 if out of range.
func (s matchIndex) at(rank int) int {
	if rank < 0 || rank >= s.Len() {
		return -1
	}
	block := sort.Search(len(s.blocks), func(i int) bool { return s.blocks[i].after > rank })
	word := s.word(block)
	for range rank - s.before(block) {
		word &= word - 1
	}
	return block*64 + bits.TrailingZeros64(word)
}

// index returns the number of matches strictly before line i and whether line i matches.
func (s matchIndex) index(i int) (int, bool) {
	if i < 0 {
		return 0, false
	}
	block := i / 64
	if block > len(s.blocks) {
		return s.Len(), false
	}
	mask := uint64(1) << (i % 64)
	word := s.word(block)
	return s.before(block) + bits.OnesCount64(word&(mask-1)), word&mask != 0
}
