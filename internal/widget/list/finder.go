package list

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/text"
)

// order is which items are in the rows. It never changes once it is made, so that it can be told from another one by
// its address. A nil one has all items as they are.
type order struct {
	items  []int // The item in each row. Nil has all of them as they are.
	groups []group
}

// rows returns how many rows there are for a number of items.
func (o *order) rows(items int) int {
	if o == nil || o.items == nil {
		return items
	}
	return len(o.items)
}

// item returns the index of the item in a row.
func (o *order) item(row int) int {
	if o == nil || o.items == nil {
		return row
	}
	return o.items[row]
}

// each returns the items of all rows, in memory of its own.
func (o *order) each(items int) []int {
	all := make([]int, o.rows(items))
	for row := range all {
		all[row] = o.item(row)
	}
	return all
}

// identity tells a slice from others. Items that are changed in place are the same slice.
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

// finder remembers what has been found out about the items of a collection by looking at all of them. Every step is a
// function of what it is given, so it does not matter for which render it was done.
type finder[T any] struct {
	of    identity[T]
	items []T

	texts []string // Text of each item, once there was a query.
	query string
	found *order // The items that query matches.

	sorted struct {
		from   *order
		column string
		up     *order // From the lowest to the highest.
		down   *order // The other way around, once that was asked for.
	}
	grouped struct {
		from   *order
		gap    int
		result *order
	}
	last struct { // The row that was asked for last.
		in  *order
		key string
		row int
	}
}

// take has the finder deal with items from now on.
func (f *finder[T]) take(items []T) {
	if of := identityOf(items); of != f.of {
		*f = finder[T]{of: of, items: items, last: f.last}
		f.last.in, f.last.key = nil, ""
	}
}

// filter returns the items that query matches, in their order.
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
	// What did not match the start of a query does not match the rest of it either.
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

// sort returns the rows of from in the order of compare, which belongs to the column of a name. Items that are equal
// stay in their order either way.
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

// group returns the rows of from with those of a group next to each other, in the order in which the groups first
// appear. There are gap lines between two of them.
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
	apart := false // The items of a group are not next to each other.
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

// row returns the row of o that has the item with a key, or -1. Mostly that is known: it is the row of the last time,
// or the one that the user has gone to, which is near.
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

// keyIn returns the key of the item at index i.
func keyIn[T any](keyOf func(item T) string, item T, i int) string {
	if keyOf != nil {
		return keyOf(item)
	}
	return strconv.Itoa(i)
}

// textIn returns the text of an item, as it is on the screen.
func textIn[T any](textOf func(item T) string, item T) string {
	if textOf != nil {
		return text.Strip(textOf(item))
	}
	if s, ok := any(item).(string); ok {
		return text.Strip(s)
	}
	return text.Strip(fmt.Sprint(item))
}
