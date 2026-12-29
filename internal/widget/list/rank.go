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

// MatchInk returns the highlight ink used for query match ranges.
func MatchInk(th *style.Theme) style.Ink { return style.Ink{FG: th.Primary, Attrs: style.Bold} }

// Ranked describes a search match returned by [Rank].
type Ranked struct {
	Index   int          // Index of the matched item.
	Matches []text.Range // Highlighted match ranges within the item's label.

	rank, score int
}

// Match tiers ordered from lowest to highest priority.
const (
	rankDescription = iota
	rankKeyword     // Fuzzy match on a keyword or group name.
	rankLabel
	rankStart // Prefix match on the label or a keyword.
	rankWhole // Exact match on the label or a keyword.
)

// Rank filters and sorts count items by relevance to query, best matches first,
// applying ink to matched label ranges. Equal-scoring items preserve their input
// order; an empty query returns all items in order. Exact and prefix matches on
// labels or keywords rank above fuzzy subsequence matches.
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
			take(rankStart, bonus-4*len(name)) // Prefer shorter prefix matches.
		}
	}
	named(folded)
	// Always compute label match ranges so matching characters highlight even if ranked by another field.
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
