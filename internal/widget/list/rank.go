package list

import (
	"cmp"
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/fuzzy"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// MatchInk returns the ink of what a query has found in a text.
func MatchInk(th *style.Theme) style.Ink { return style.Ink{FG: th.Primary, Attrs: style.Bold} }

// Ranked is an item that a query has found.
type Ranked struct {
	Index   int          // Index of the item.
	Matches []text.Range // Parts of its label that match.

	rank, score int
}

// Ranks of a match, the best one last.
const (
	rankDescription = iota
	rankKeyword     // A keyword, or the group.
	rankLabel
	rankStart // The query is the start of the label or of a keyword,
	rankWhole // or all of it.
)

// Rank returns the items that match query, the best first, for a component that is searched to choose from it. Those
// that are as good as each other stay in order, and without a query all do. What the user has typed in full, or the
// start of it, comes before characters that are only somewhere in a label. So to type the name of an item always finds
// it first.
func Rank(query string, ink style.Ink, count int, item func(i int) *widget.Item) []Ranked {
	query = strings.TrimSpace(query)
	found := make([]Ranked, 0, count)
	for i := range count {
		r, ok := Ranked{}, true
		if query != "" {
			r, ok = rank(query, item(i))
		}
		if !ok {
			continue
		}
		r.Index = i
		for j := range r.Matches {
			r.Matches[j].Ink = ink
		}
		found = append(found, r)
	}
	slices.SortStableFunc(found, func(a, b Ranked) int {
		return cmp.Or(cmp.Compare(b.rank, a.rank), cmp.Compare(b.score, a.score))
	})
	return found
}

func rank(query string, item *widget.Item) (best Ranked, ok bool) {
	take := func(rank, score int) {
		if !ok || rank > best.rank || rank == best.rank && score > best.score {
			best.rank, best.score, ok = rank, score, true
		}
	}
	match := func(rank int, content string) (parts []text.Range) {
		score, parts, matched := fuzzy.Match[text.Range](query, content)
		if matched {
			take(rank, score)
		}
		return parts
	}
	label := text.Strip(item.Label)
	typed, folded := strings.ToLower(query), strings.ToLower(label)
	bonus := 0
	if folded == typed {
		bonus = 2
	} else if strings.Contains(folded, typed) {
		bonus = 1
	}
	named := func(name string) {
		switch {
		case name == typed:
			take(rankWhole, bonus)
		case strings.HasPrefix(name, typed):
			take(rankStart, bonus-4*len(name)) // The shorter name is the closer one.
		}
	}
	named(folded)
	// Whatever the item is found by, its label shows which of the characters are in it.
	best.Matches = match(rankLabel, label)
	for _, keyword := range item.Keywords {
		named(strings.ToLower(keyword))
		match(rankKeyword, keyword)
	}
	if item.Group != "" {
		match(rankKeyword, text.Strip(item.Group)+" "+label)
	}
	match(rankDescription, text.Strip(item.Description))
	return best, ok
}
