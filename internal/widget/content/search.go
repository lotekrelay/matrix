package content

import (
	"context"
	"math/bits"
	"slices"
	"sort"

	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/text"
)

// matches is the lines of a log that have a query in them. It does not change once it is made.
type matches struct {
	log    *history
	query  string
	words  []uint64 // A bit for each line.
	before []int    // Matches ahead of each word, and at the end all of them.
}

func (m *matches) index(words []uint64) *matches {
	m.words, m.before = words, make([]int, len(words)+1)
	for i, word := range words {
		m.before[i+1] = m.before[i] + bits.OnesCount64(word)
	}
	return m
}

func (m *matches) count() int {
	if len(m.before) == 0 {
		return 0
	}
	return m.before[len(m.words)]
}

// at returns the line that is match number rank, from 0.
func (m *matches) at(rank int) int {
	i := sort.Search(len(m.words), func(i int) bool { return m.before[i+1] > rank })
	word := m.words[i]
	for range rank - m.before[i] {
		word &= word - 1
	}
	return i*64 + bits.TrailingZeros64(word)
}

// rank returns how many matches there are before line i, and whether that is one.
func (m *matches) rank(i int) (rank int, found bool) {
	if i < 0 {
		return 0, false
	}
	if i/64 >= len(m.words) {
		return m.count(), false
	}
	word, mask := m.words[i/64], uint64(1)<<(i%64)
	return m.before[i/64] + bits.OnesCount64(word&(mask-1)), word&mask != 0
}

// carry returns what m knows of the lines of a later log, and the lines that are still to be searched.
func (m *matches) carry(log *history) (words []uint64, todo []stretch) {
	n, dropped := len(log.lines), log.first-m.log.first
	words = make([]uint64, (n+63)/64)
	known := m.log.lines[min(dropped, len(m.log.lines)):]
	at, shift := dropped/64, dropped%64
	for i := range words {
		if at+i < len(m.words) {
			words[i] = m.words[at+i] >> shift
		}
		if at+i+1 < len(m.words) {
			words[i] |= m.words[at+i+1] << (64 - shift)
		}
	}
	if n%64 > 0 {
		words[n/64] &= 1<<(n%64) - 1
	}
	todo = compareLines(known, log.lines)
	for _, s := range todo {
		for i := s.lo; i < s.hi; i++ {
			words[i/64] &^= 1 << (i % 64)
		}
	}
	if len(known) < n {
		todo = append(todo, stretch{len(known), n})
	}
	return words, todo
}

// search returns the matches in log, once the lines that carry has left are searched as well.
func (m *matches) search(ctx context.Context, log *history, words []uint64, todo []stretch) (*matches, error) {
	const between = 256 // Lines between two looks at ctx.
	query := uni.NewQuery(m.query)
	for _, s := range todo {
		for i := s.lo; i < s.hi; i++ {
			if i%between == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if start, _ := query.Find(text.Strip(log.lines[i]), 0); start >= 0 {
				words[i/64] |= 1 << (i % 64)
			}
		}
	}
	return (&matches{log: log, query: m.query}).index(words), nil
}

// searchedAtOnce is how many lines are searched while rendering. More are left to a goroutine.
const searchedAtOnce = 4096

// useMatches returns the lines of log that query is in. Only those are searched that have not been before. Where that
// takes time it reports that it is pending, and the matches are those that are known so far.
func useMatches(c *state.Ctx, log *history, query string) (found *matches, pending bool) {
	last := state.UseRef(c, &matches{log: &history{}})
	base := last.Current
	if base.query != query {
		base = &matches{log: &history{first: log.first}, query: query}
	}
	var words []uint64
	var todo []stretch
	look := func() {
		if words, todo = nil, nil; query != "" && base.log != log {
			words, todo = base.carry(log)
		}
		pending = !runtime.Of(c).Static() && countOf(todo) > searchedAtOnce
	}
	look()

	// The search goes on while lines are added, since base stays the same until it is done.
	var job *matches
	if pending {
		job = base
	}
	done := state.Use(c, state.UseResource(c, func(ctx context.Context) (*matches, error) {
		if job == nil {
			return nil, nil
		}
		return job.search(ctx, log, slices.Clone(words), todo)
	}, state.On(job)).Result()).Value
	if pending && done != nil {
		base = done
		look()
	}
	switch {
	case query == "" || base.log == log:
	case pending:
		found = (&matches{log: log, query: query}).index(words)
	default:
		base, _ = base.search(context.Background(), log, words, todo)
	}
	state.UseLayoutEffect(c, func() state.Cleanup {
		last.Current = base
		return nil
	}, state.OnCommit)
	if found != nil {
		return found, true
	}
	return base, false
}
