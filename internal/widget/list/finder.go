package list

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/text"
)

// order maps row indices to item indices and optional group metadata.
// Values are immutable after construction so pointer equality checks cache hits.
// A nil order represents all items in their original slice order.
type order struct {
	items  []int // Item index for each row; nil means identity mapping.
	groups []group
}

// rows returns the row count for a backing slice of length items.
func (o *order) rows(items int) int {
	if o == nil || o.items == nil {
		return items
	}
	return len(o.items)
}

// item returns the backing slice index for row.
func (o *order) item(row int) int {
	if o == nil || o.items == nil {
		return row
	}
	return o.items[row]
}

// each returns a newly allocated slice of item indices for all rows.
func (o *order) each(items int) []int {
	all := make([]int, o.rows(items))
	for row := range all {
		all[row] = o.item(row)
	}
	return all
}

// identity identifies a slice by its first element pointer and length.
// In-place mutations keep the same identity.
type identity[T any] struct {
	first *T
	count int
}

func identityOf[T any](items []T) identity[T] {
	if len(items) == 0 {
		return identity[T]{}
	}
	return identity[T]{&items[0], len(items)}
}

// finder caches full-slice computations (filtering, sorting, grouping, and key
// lookup) for a collection. Each stage is a pure function of its inputs and
// resets when the backing items slice changes.
type finder[T any] struct {
	of    identity[T]
	items []T

	texts []string // Cached plain text per item, populated on first query.
	query string
	found *order // Cached filter result for query.

	sorted struct {
		from   *order
		column string
		up     *order // Ascending order.
		down   *order // Descending order, computed lazily from up.
	}
	grouped struct {
		from   *order
		gap    int
		result *order
	}
	last struct { // Single-entry cache for the most recent key lookup.
		in  *order
		key string
		row int
	}
}

// take updates the backing slice and clears cached results if its identity changed.
func (f *finder[T]) take(items []T) {
	if of := identityOf(items); of != f.of {
		*f = finder[T]{of: of, items: items, last: f.last}
		f.last.in, f.last.key = nil, ""
	}
}

// filter returns an order containing items matching query, preserving their relative order.
func (f *finder[T]) filter(query string, textOf func(item T) string) *order {
	if query == "" {
		return nil
	}
	if f.found != nil && f.query == query {
		return f.found
	}
	if f.texts == nil {
		f.texts = make([]string, len(f.items))
		for i, item := range f.items {
			f.texts[i] = textIn(textOf, item)
		}
	}
	// Narrow within the previous match set when the new query refines the old one.
	var among *order
	if f.found != nil && uni.NewQuery(f.query).Matches(query) {
		among = f.found
	}
	q, found := uni.NewQuery(query), []int{}
	for row := range among.rows(len(f.items)) {
		if i := among.item(row); q.Matches(f.texts[i]) {
			found = append(found, i)
		}
	}
	f.query, f.found = query, &order{items: found}
	return f.found
}

// sort returns the rows of from ordered by compare for column. Equal items
// preserve their relative input order in both ascending and descending modes.
func (f *finder[T]) sort(from *order, column string, down bool, compare func(a, b T) int) *order {
	s := &f.sorted
	if s.up == nil || s.from != from || s.column != column {
		items := from.each(len(f.items))
		slices.SortStableFunc(items, func(a, b int) int { return compare(f.items[a], f.items[b]) })
		s.from, s.column, s.up, s.down = from, column, &order{items: items}, nil
	}
	if !down {
		return s.up
	}
	if s.down == nil {
		items := slices.Clone(s.up.items)
		slices.Reverse(items)
		for i := 0; i < len(items); {
			end := i + 1
			for end < len(items) && compare(f.items[items[i]], f.items[items[end]]) == 0 {
				end++
			}
			slices.Reverse(items[i:end])
			i = end
		}
		s.down = &order{items: items}
	}
	return s.down
}

// group clusters rows by groupOf in order of first appearance, with gap lines
// separating adjacent groups.
func (f *finder[T]) group(from *order, gap int, groupOf func(item T) string) *order {
	g := &f.grouped
	if g.result != nil && g.from == from && g.gap == gap {
		return g.result
	}
	rows := from.rows(len(f.items))
	var titles []string
	var sizes []int
	known := make(map[string]int)
	in := make([]int32, rows)
	apart := false // True if any group's items are non-contiguous and require reordering.
	at := -1
	for row := range rows {
		title := groupOf(f.items[from.item(row)])
		if at < 0 || title != titles[at] {
			i, ok := known[title]
			if !ok {
				i = len(titles)
				known[title] = i
				titles, sizes = append(titles, title), append(sizes, 0)
			}
			apart = apart || ok
			at = i
		}
		in[row] = int32(at)
		sizes[at]++
	}

	result := &order{groups: make([]group, len(titles))}
	if from != nil {
		result.items = from.items
	}
	first, lines := 0, 0
	for i, title := range titles {
		if i > 0 {
			lines += gap
		}
		if title != "" {
			lines++
		}
		result.groups[i] = group{title: title, first: first, lines: lines}
		first += sizes[i]
	}
	if apart {
		result.items = make([]int, rows)
		next := make([]int, len(titles))
		for i := range next {
			next[i] = result.groups[i].first
		}
		for row, i := range in {
			result.items[next[i]] = from.item(row)
			next[i]++
		}
	}
	g.from, g.gap, g.result = from, gap, result
	return result
}

// row returns the row index in o whose item matches key, or -1 if absent.
// It checks the last lookup cache and the hint index near before scanning.
func (f *finder[T]) row(o *order, key string, keyOf func(item T) string, near int) int {
	if key == "" {
		return -1
	}
	l := &f.last
	if l.in == o && l.key == key && l.key != "" {
		return l.row
	}
	rows := o.rows(len(f.items))
	is := func(row int) bool { i := o.item(row); return keyIn(keyOf, f.items[i], i) == key }
	switch i, err := strconv.Atoi(key); {
	case near >= 0 && near < rows && is(near):
	case keyOf == nil && (err != nil || i < 0 || i >= len(f.items)):
		near = -1
	case keyOf == nil && (o == nil || o.items == nil):
		near = i
	default:
		for near = rows - 1; near >= 0 && !is(near); near-- {
		}
	}
	l.in, l.key, l.row = o, key, near
	return near
}

// keyIn returns the key for item, defaulting to the decimal index i when keyOf is nil.
func keyIn[T any](keyOf func(item T) string, item T, i int) string {
	if keyOf != nil {
		return keyOf(item)
	}
	return strconv.Itoa(i)
}

// textIn returns the plain, stripped display text for item.
func textIn[T any](textOf func(item T) string, item T) string {
	if textOf != nil {
		return text.Strip(textOf(item))
	}
	if s, ok := any(item).(string); ok {
		return text.Strip(s)
	}
	return text.Strip(fmt.Sprint(item))
}
