package choice

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// typedKey is the key of the row that stands for what is typed. No item has it, as a label has no such character.
const typedKey = "\x00typed"

// source is the items that there are to choose from.
type source struct {
	first any // Address of the first one, which tells these items from others.
	count int
	item  func(i int) *widget.Item
}

func sourceOf[I any](items []I, item func(i *I) *widget.Item) source {
	s := source{count: len(items), item: func(i int) *widget.Item { return item(&items[i]) }}
	if len(items) > 0 {
		s.first = &items[0]
	}
	return s
}

// rows is the items that a query has found, in the order in which they show.
type rows struct {
	source
	search string        // What was searched for.
	typed  string        // What the last row offers to take as it is. If it is empty, there is no such row.
	found  []list.Ranked // The Index of the last row is count if it is the one for typed.
	keys   []string      // Key of each item.
}

// useRows returns the rows for what is in a search field. With custom they offer to take that as it is.
func useRows(c *state.Ctx, s source, filter *widget.Filter, query string, custom bool) *rows {
	query = strings.TrimSpace(query)
	search := query
	if filter.Manual {
		search = ""
	}
	th := widget.UseTheme(c)
	ink := list.MatchInk(th)
	return state.UseMemo(c, func() *rows {
		r := &rows{source: s, search: search, keys: keysOf(s)}
		r.found = list.Rank(search, ink, s.count, s.item)
		if custom && query != "" && !r.has(query) {
			r.typed = query
			r.found = append(r.found, list.Ranked{Index: s.count})
		}
		return r
	}, state.On(s.first, s.count, search, query, custom, ink))
}

// has reports whether an item has the given label.
func (r *rows) has(label string) bool {
	for i := range r.count {
		if text.Strip(r.item(i).Label) == label {
			return true
		}
	}
	return false
}

// keysOf returns the keys of all items. Those that share one are told apart by their number.
func keysOf(s source) []string {
	keys, seen := make([]string, s.count), make(map[string]int, s.count)
	for i := range keys {
		key := s.item(i).Key()
		seen[key]++
		if n := seen[key]; n > 1 {
			key += "\x00" + strconv.Itoa(n)
		}
		keys[i] = key
	}
	return keys
}

// key returns the key of a row, or "" for -1.
func (r *rows) key(row int) string {
	switch {
	case row < 0 || row >= len(r.found):
		return ""
	case r.isTyped(r.found[row]):
		return typedKey
	}
	return r.keys[r.found[row].Index]
}

// index returns the item in a row, or -1 for -1 and where there is none.
func (r *rows) index(row int) int {
	if row < 0 || r.isTyped(r.found[row]) {
		return -1
	}
	return r.found[row].Index
}

func (r *rows) isTyped(f list.Ranked) bool { return f.Index == r.count }

func (r *rows) isIdle(row int) bool {
	return !r.isTyped(r.found[row]) && r.item(r.found[row].Index).Disabled
}

// at returns the row that is marked: the one with the key, or else the one of the item usual while nothing is searched
// for, or else the first that can be chosen. It is -1 if there is none.
func (r *rows) at(marked string, usual int) int {
	if marked != "" {
		if row := slices.IndexFunc(r.found, func(f list.Ranked) bool {
			if r.isTyped(f) {
				return marked == typedKey
			}
			return r.keys[f.Index] == marked
		}); row >= 0 {
			return row
		}
	}
	if r.search == "" && usual >= 0 {
		if row := r.rowOf(usual); row >= 0 {
			return row
		}
	}
	return widget.Step(len(r.found), -1, 1, false, r.isIdle)
}

// rowOf returns the row of an item, or -1.
func (r *rows) rowOf(i int) int {
	return slices.IndexFunc(r.found, func(f list.Ranked) bool { return f.Index == i })
}

// lines returns how many lines all items take up in a list, with their headings and the space of the rows.
func (r *rows) lines(th *style.Theme) int {
	groups := make(map[string]bool)
	headings := 0
	for i := range r.count {
		group := r.item(i).Group
		if !groups[group] && group != "" {
			headings++
		}
		groups[group] = true
	}
	return list.Lines(th, r.count, headings, len(groups))
}

// rowList is how a list shows [rows].
type rowList struct {
	widget.Props
	handle   *state.RefObject[*element.Host]
	marked   string // Key of the row that is.
	mark     func(key string)
	loading  bool   // Says at the end that there are more to come, where no search field above does.
	passive  bool   // The focus is elsewhere, and so the keys come from there.
	general  string // Heading of the items without a group. If it is empty, they have none.
	flat     bool   // Leaves out the headings.
	height   func(i int) int
	draw     func(f list.Ranked, s style.State) element.Node
	activate func(f list.Ranked) // Called on a click, and on Enter.
}

// ranked is a row as the list draws it.
type ranked = widget.Entry[list.Ranked]

// element returns the list.
func (p rowList) element(r *rows) *element.Element {
	l := list.Props[list.Ranked, ranked]{}
	l.Props, l.Passive, l.Wrap = p.Props, p.passive, true
	if p.handle != nil {
		l.Handle = p.handle
	}
	l.Items = r.found
	l.ItemKey = func(f list.Ranked) string {
		if r.isTyped(f) {
			return typedKey
		}
		return r.keys[f.Index]
	}
	l.ItemText = func(f list.Ranked) string {
		if r.isTyped(f) {
			return r.typed
		}
		return r.item(f.Index).Label
	}
	l.Idle = func(f list.Ranked) bool { return !r.isTyped(f) && r.item(f.Index).Disabled }
	l.Selected = state.Bind(p.marked, p.mark)
	l.Filter.Loading = p.loading
	l.Render = func(e ranked) element.Node { return p.draw(e.Item, e.State) }
	l.OnActivate = func(e ranked) { p.activate(e.Item) }
	if p.height != nil {
		l.RowHeight = func(f list.Ranked, _ int) int {
			if r.isTyped(f) {
				return 1
			}
			return p.height(f.Index)
		}
	}
	if r.search == "" && !p.flat {
		l.Group = func(f list.Ranked) string {
			if r.isTyped(f) {
				return ""
			}
			return cmp.Or(r.item(f.Index).Group, p.general)
		}
	}
	return list.List(l)
}

// useTop has a passive list show its marked row whenever something else is searched for.
func useTop(c *state.Ctx, handle *state.RefObject[*element.Host], r *rows, marked string) {
	state.UseLayoutEffect(c, func() state.Cleanup {
		list.ScrollToItem(handle.Current, marked, style.AlignAuto)
		return nil
	}, state.On(r.search))
}

// finder is the search field of a control that has the focus itself most of the time. The user comes to the field with
// a slash, and leaves it with Enter or Escape.
type finder struct {
	*rows
	field       *state.RefObject[*element.Host]
	control     *state.RefObject[*element.Host]
	id          string
	tone        style.Tone
	query       state.Binding[string]
	placeholder string
	loading     bool
	move        func(ev *event.KeyEvent) // Goes through the rows by a key.
	take        func() bool              // Takes what is typed, if the mark is on the row for that. Nil never does.
}

// line returns the field, with how many items match what is in it.
func (f *finder) line(th *style.Theme, words *widget.Words) *element.Element {
	p := widget.Props{ID: widget.SuffixID(f.id, "filter"), Ref: f.field}
	p.OnKeyDown = func(ev *event.KeyEvent) {
		switch {
		case widget.IsKey(ev, event.KeyEscape):
			if f.query.Get() != "" {
				f.query.Set("")
			}
			f.control.Current.Focus()
		case widget.IsKey(ev, event.KeyEnter):
			if f.take == nil || !f.take() {
				f.control.Current.Focus()
			}
		case widget.IsRowKey(ev):
			f.move(ev)
		default:
			return
		}
		widget.Take(ev)
	}
	bar := input.SearchBar{
		Props: p, Tone: f.tone, Query: f.query, Placeholder: f.placeholder, Loading: f.loading,
	}
	if f.search != "" {
		bar.Counts, bar.Found = true, len(f.found)
		if f.typed != "" {
			bar.Found-- // That row is no match.
		}
	}
	return bar.Element(th, *words)
}

// key deals with a key that was pressed on the control and is about the field. It reports whether it was one.
func (f *finder) key(ev *event.KeyEvent) bool {
	switch {
	case ev.Matches("/"):
		f.field.Current.Focus()
	case widget.IsKey(ev, event.KeyEscape) && f.query.Get() != "":
		f.query.Set("")
	default:
		return false
	}
	return true
}

// nothing returns what shows in place of rows when there are none: node, or else a line that says so.
func nothing(th *style.Theme, node element.Node, line string) element.Node {
	if !widget.IsNothing(node) {
		return node
	}
	return widget.Host("Empty", widget.Props{Role: "status", Style: style.Style{
		Padding: style.XY(1, 0), FlexShrink: style.Off,
	}}, widget.Line(line, widget.Quiet(th)))
}
