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

// Collection is component.Collection[T], with component.Entry[T] as E. What comes after OnRange is for components that
// have a list inside.
type Collection[T any, E widget.EntryShape[T]] struct {
	widget.Props
	Handle       state.Ref[*element.Host] // The Ref for a component.ListHandle, as of [widget.HandleRef].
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

	Idle    func(item T) bool // Reports whether an item cannot be selected. Nil is none.
	Passive bool              // Never has the focus. Its keys come through [Key], and are always on some item.
	Wrap    bool              // Goes on from the other end after the last item.
	Dense   bool              // Rows have no space above and below, whatever the theme leaves.
}

// pane returns the pane for p, without what depends on the rows.
func (p *Collection[T, E]) pane(c *state.Ctx, tag string) *pane {
	query := state.UseBinding(c, p.Filter.Query)
	v := &pane{
		Props: p.Props, handle: p.Handle, tag: tag, rowRole: "option", pad: rowPad(widget.UseTheme(c), p.Dense),
		filter: p.Filter, query: query, selected: state.UseBinding(c, p.Selected),
		follow: p.FollowEnd, margin: p.ScrollMargin, overscan: max(p.Overscan, 0), onRange: p.OnRange,
		passive: p.Passive, wrap: p.Wrap, mem: useMemory(c),
	}
	if !p.Filter.Manual {
		v.search = strings.TrimSpace(query.Get()) // White space around it is no part of what is looked for.
	}
	return v
}

// rowPad returns the lines of space that a row has beside those of what is in it. A row on a page has space above and
// below its text. Here that is half a line on each side: two rows next to each other share the line between them, so
// it comes to one line a row. Where space is short there is none.
func rowPad(th *style.Theme, dense bool) int {
	if dense || th.Density == style.Compact {
		return 0
	}
	return 1
}

// Lines returns how many lines a list has for rows of one line each, in a number of groups of which some have a
// heading. Something that is as high as its list, or that has room for so many rows, sizes itself by it.
func Lines(th *style.Theme, rows, headings, groups int) int {
	pad := rowPad(th, false)
	return rows*(1+pad) + pad + headings + max(groups-1, 0)*groupGap(th, pad)
}

// groupGap returns the lines between two groups of a list whose rows have pad lines of space.
func groupGap(th *style.Theme, pad int) int { return widget.Spaced(th, 0, 1, 1) + pad }

// arrangement is what the rows of a [pane] come from. Another one has other rows.
type arrangement[T any] struct {
	items identity[T]
	order *order
}

// arrange has the rows of v be the items in the order o. It returns a function for the entry of a row in a state.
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

// entry returns an item in a state, with what the query has found in it.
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

// tell has v call the handlers of p.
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

// label returns the text of an entry in a single line.
func (p *Collection[T, E]) label(e *widget.Entry[T]) *element.Element {
	ink := style.Ink{}
	if e.State.Has(style.Selected) {
		ink.Attrs = style.Bold
	}
	return widget.RichText(widget.Props{Style: style.Style{TextWrap: style.WrapTruncate, FlexGrow: 1}},
		text.Mark(textIn(p.ItemText, e.Item), ink, e.Matches...)...)
}
