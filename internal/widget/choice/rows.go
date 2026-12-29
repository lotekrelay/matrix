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

// typedKey identifies the synthetic custom-value row. The leading NUL prevents
// collisions with item keys derived from labels.
const typedKey = "\x00typed"

// source adapts a typed option slice to indexed [widget.Item] access.
type source struct {
	first any // Pointer to element 0 for memoization identity checks.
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

// rows holds the filtered, ranked items ready for display.
type rows struct {
	source
	search string        // Active local filter query (empty when filtering is manual).
	typed  string        // Custom value offered by the trailing row, or "" if none.
	found  []list.Ranked // Ranked matches; a trailing custom row uses Index == count.
	keys   []string      // Disambiguated key for each source item.
}

// useRows ranks items from s against query. When custom is true and no item
// matches query verbatim, a synthetic row is appended for the typed value.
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

// keysOf returns a unique key per item in s, appending a NUL-separated counter
// to disambiguate duplicates.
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

// key returns the key for row, or "" if row is out of range.
func (r *rows) key(row int) string {
	switch {
	case row < 0 || row >= len(r.found):
		return ""
	case r.isTyped(r.found[row]):
		return typedKey
	}
	return r.keys[r.found[row].Index]
}

// index returns the source item index for row, or -1 if out of range or the custom row.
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

// at resolves the highlighted row index: first by marked key, then by source
// item usual when no search is active, and finally the first enabled row (or -1).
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

// rowOf returns the visible row index of source item i, or -1.
func (r *rows) rowOf(i int) int {
	return slices.IndexFunc(r.found, func(f list.Ranked) bool { return f.Index == i })
}

// lines returns the total list height in lines for all source items, including
// group headings and row spacing.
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

// rowList configures a [list.List] backed by [rows].
type rowList struct {
	widget.Props
	handle   *state.RefObject[*element.Host]
	marked   string // Key of the currently highlighted row.
	mark     func(key string)
	loading  bool   // Show a trailing loading indicator when no search bar displays one.
	passive  bool   // Focus lives outside the list, which receives forwarded keys.
	general  string // Fallback heading for ungrouped items; omitted when empty.
	flat     bool   // Suppress group headings.
	height   func(i int) int
	draw     func(f list.Ranked, s style.State) element.Node
	activate func(f list.Ranked) // Invoked on click or Enter.
}

type ranked = widget.Entry[list.Ranked]

// element builds the [list.List] element for r.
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

// useTop scrolls a passive list to keep marked in view whenever the search query changes.
func useTop(c *state.Ctx, handle *state.RefObject[*element.Host], r *rows, marked string) {
	state.UseLayoutEffect(c, func() state.Cleanup {
		list.ScrollToItem(handle.Current, marked, style.AlignAuto)
		return nil
	}, state.On(r.search))
}

// finder manages an embedded filter input for controls that normally hold focus
// themselves. Pressing "/" focuses the input; Enter or Escape returns focus.
type finder struct {
	*rows
	field       *state.RefObject[*element.Host]
	control     *state.RefObject[*element.Host]
	id          string
	tone        style.Tone
	query       state.Binding[string]
	placeholder string
	loading     bool
	move        func(ev *event.KeyEvent) // Forwards navigation keys to the list.
	take        func() bool              // Commits the custom-typed row if highlighted; nil disables it.
}

// line renders the search bar with match counts when filtering is active.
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
			bar.Found-- // Exclude the synthetic custom-value row from match count.
		}
	}
	return bar.Element(th, *words)
}

// key handles filter-related shortcuts ("/" to focus, Escape to clear) pressed
// on the parent control, reporting whether ev was consumed.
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

// nothing renders the empty-state element: node if provided, otherwise a muted
// status line displaying line.
func nothing(th *style.Theme, node element.Node, line string) element.Node {
	if !widget.IsNothing(node) {
		return node
	}
	return widget.Host("Empty", widget.Props{Role: "status", Style: style.Style{
		Padding: style.XY(1, 0), FlexShrink: style.Off,
	}}, widget.Line(line, widget.Quiet(th)))
}
