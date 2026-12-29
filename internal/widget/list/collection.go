package list

import (
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fuzzy"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Collection holds shared properties for [List], [Table], and [Tree], matching
// component.Collection[T] with component.Entry[T] as E. Fields after OnRange
// are internal options for composite widgets that embed a list.
type Collection[T any, E widget.EntryShape[T]] struct {
	widget.Props
	Handle       state.Ref[*element.Host] // Ref for component.ListHandle, set via [widget.HandleRef].
	Items        []T
	ItemKey      func(item T) string
	ItemText     func(item T) string
	Selected     state.Prop[string]
	Filter       widget.Filter
	FollowEnd    bool
	ScrollMargin int
	Overscan     int
	OnSelect     func(E)
	OnActivate   func(E)
	OnRange      func(start, end int)

	Idle    func(item T) bool // Reports whether an item is unselectable; nil means all items are selectable.
	Passive bool              // Disables focus; key events arrive via [Key] and keep an active row.
	Wrap    bool              // Wraps navigation from the last item to the first and vice versa.
	Dense   bool              // Omits vertical row padding regardless of theme density.
}

// pane builds the base [pane] configuration for p before row data is attached.
func (p *Collection[T, E]) pane(c *state.Ctx, tag string) *pane {
	query := state.UseBinding(c, p.Filter.Query)
	v := &pane{
		Props: p.Props, handle: p.Handle, tag: tag, rowRole: "option", pad: rowPad(widget.UseTheme(c), p.Dense),
		filter: p.Filter, query: query, selected: state.UseBinding(c, p.Selected),
		follow: p.FollowEnd, margin: p.ScrollMargin, overscan: max(p.Overscan, 0), onRange: p.OnRange,
		passive: p.Passive, wrap: p.Wrap, mem: useMemory(c),
	}
	if !p.Filter.Manual {
		v.search = strings.TrimSpace(query.Get())
	}
	return v
}

// rowPad returns the vertical padding lines added per row. Non-compact rows use
// half a line above and below their text; adjacent rows overlap on the shared
// boundary line, adding one line per row. Dense lists and compact density use 0.
func rowPad(th *style.Theme, dense bool) int {
	if dense || th.Density == style.Compact {
		return 0
	}
	return 1
}

// Lines returns the total height in lines of a list with single-line rows,
// group headings, and inter-group gaps under th. Callers use it to size
// containers to fit a specific number of rows.
func Lines(th *style.Theme, rows, headings, groups int) int {
	pad := rowPad(th, false)
	return rows*(1+pad) + pad + headings + max(groups-1, 0)*groupGap(th, pad)
}

// groupGap returns the spacing in lines between adjacent groups.
func groupGap(th *style.Theme, pad int) int { return widget.Spaced(th, 0, 1, 1) + pad }

// arrangement identifies a row source by slice identity and ordering for cache invalidation.
type arrangement[T any] struct {
	items identity[T]
	order *order
}

// arrange binds the items in order o to v and returns a builder for row entries.
func (p *Collection[T, E]) arrange(v *pane, f *finder[T], o *order) func(row int, s style.State) widget.Entry[T] {
	v.rows = o.rows(len(p.Items))
	v.found = v.rows
	v.basis = arrangement[T]{identityOf(p.Items), o}
	v.plain = o == nil
	if o != nil {
		v.groups = o.groups
	}
	v.key = func(row int) string { i := o.item(row); return keyIn(p.ItemKey, p.Items[i], i) }
	v.find = func(key string) int { return f.row(o, key, p.ItemKey, v.mem.near) }
	if p.Idle != nil {
		v.idle = func(row int) bool { return p.Idle(p.Items[o.item(row)]) }
	}
	entry := func(row int, s style.State) widget.Entry[T] {
		i := o.item(row)
		return p.entry(v, p.Items[i], v.key(row), i, 0, s)
	}
	p.tell(v, entry)
	return entry
}

// entry constructs a [widget.Entry] for item with any fuzzy match ranges highlighted.
func (p *Collection[T, E]) entry(v *pane, item T, key string, i, depth int, s style.State) widget.Entry[T] {
	e := widget.Entry[T]{Item: item, Key: key, Index: i, Depth: depth, State: s}
	if v.search != "" {
		_, e.Matches, _ = fuzzy.Match[text.Range](v.search, textIn(p.ItemText, item))
		for i := range e.Matches {
			e.Matches[i].Ink = MatchInk(v.theme)
		}
	}
	return e
}

// tell wires p's item text and selection/activation callbacks into v.
func (p *Collection[T, E]) tell(v *pane, entry func(row int, s style.State) widget.Entry[T]) {
	v.name = func(row int) string { return textIn(p.ItemText, entry(row, 0).Item) }
	v.chosen = func(row int) {
		if p.OnSelect != nil {
			p.OnSelect(widget.EntryAs[E](entry(row, style.Selected)))
		}
	}
	if p.OnActivate != nil {
		v.activate = func(row int) { p.OnActivate(widget.EntryAs[E](entry(row, style.Selected))) }
	}
}

// label renders an entry's text on a single truncated line with match highlights.
func (p *Collection[T, E]) label(e *widget.Entry[T]) *element.Element {
	ink := style.Ink{}
	if e.State.Has(style.Selected) {
		ink.Attrs = style.Bold
	}
	return widget.RichText(widget.Props{Style: style.Style{TextWrap: style.WrapTruncate, FlexGrow: 1}},
		text.Mark(textIn(p.ItemText, e.Item), ink, e.Matches...)...)
}
