package choice

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Choices is component.Choices[T], with component.Choice[T] as C and component.Entry[C] as E.
type Choices[T comparable, C any, E widget.EntryShape[C]] struct {
	Options  []widget.Option[T, C]
	Render   func(E) element.Node
	Filter   widget.Filter
	OnCustom func(query string)
}

func (p *Choices[T, C, E]) source() source {
	return sourceOf(p.Options, func(o *widget.Option[T, C]) *widget.Item { return &o.Item })
}

// indexOf returns the first option that stands for value, or -1.
func (p *Choices[T, C, E]) indexOf(value T) int {
	return slices.IndexFunc(p.Options, func(o widget.Option[T, C]) bool { return o.Value == value })
}

// isMissing reports whether value is no answer. The zero value is one if an option stands for it.
func (p *Choices[T, C, E]) isMissing(value T) bool {
	var zero T
	return value == zero && p.indexOf(value) < 0
}

// content returns what is in a row after its mark. The State that a Render is given has [style.Selected] for what is
// chosen, and [style.Focused] for the row that the keys are on. The function line draws the item without one. With off
// it cannot be chosen at the moment, whatever the item says.
func (p *Choices[T, C, E]) content(
	th *style.Theme, words *widget.Words, r *rows, f list.Ranked, s style.State, chosen, off bool,
	line func(th *style.Theme, i *widget.Item, matches []text.Range) *element.Element,
) element.Node {
	if r.isTyped(f) {
		return widget.Line(words.UseTyped(r.typed), style.Ink{FG: th.Primary})
	}
	o := &p.Options[f.Index]
	if p.Render != nil {
		return p.Render(widget.EntryAs[E](widget.Entry[C]{
			Item: o.Choice, Key: o.Key(), Index: f.Index, Matches: f.Matches,
			State: s&^style.Selected | style.Selected.If(chosen) | style.Disabled.If(off),
		}))
	}
	item := o.Item
	item.Disabled = item.Disabled || off
	return element.Fragment(line(th, &item, f.Matches), groupOf(th, r, &item))
}

// groupOf returns the group of an item for its row, while there are no headings that say it.
func groupOf(th *style.Theme, r *rows, i *widget.Item) element.Node {
	if r.search == "" || i.Group == "" {
		return nil
	}
	return widget.Fixed(i.Group, widget.QuietIn(th, i.Disabled))
}

// optionLine returns a row of a list, with what marks it before its content.
func optionLine(mark, content element.Node) *element.Element {
	return widget.Host("Option", widget.Props{Style: style.Style{
		FlexDirection: style.Row, Gap: 1, FlexGrow: 1, MinWidth: style.Zero,
	}}, mark, content)
}

// checkMark returns the mark of a row that is chosen or not. That for what is typed has a plus.
func checkMark(th *style.Theme, tone style.Tone, chosen, typed bool) element.Node {
	ink := style.Ink{FG: widget.Accent(th, tone, style.Primary), Attrs: style.Bold}
	switch {
	case typed:
		return widget.Fixed("+", ink)
	case chosen:
		return widget.Fixed(widget.IconCheck.Glyph(), ink)
	}
	return widget.Fixed(" ", style.Ink{})
}

// itemWidth returns how many cells an item takes up in a line.
func itemWidth(i *widget.Item) int {
	n := text.Width(i.Label)
	for _, part := range []string{i.Icon.Glyph(), i.Badge, i.Description} {
		if part != "" {
			n += 1 + text.Width(part)
		}
	}
	return n
}

// typeAhead finds an option by the start of its label, as it is typed.
type typeAhead struct {
	typed string
	last  time.Time
}

// typePause is the time after which what is typed is the start of another label.
const typePause = time.Second

// isActive reports whether what is typed now goes on from what was typed before.
func (a *typeAhead) isActive(now time.Time) bool { return a.typed != "" && now.Sub(a.last) < typePause }

// find returns the option that typed leads to from the one at, or -1. The same character again goes on to the next one
// that starts with it.
func (a *typeAhead) find(typed string, now time.Time, s source, at int) int {
	if !a.isActive(now) {
		a.typed = ""
	}
	a.typed, a.last = a.typed+strings.ToLower(typed), now
	start, from := a.typed, max(at, 0)
	first, size := utf8.DecodeRuneInString(start)
	if strings.Trim(start, string(first)) == "" {
		if start = start[:size]; at >= 0 {
			from = at + 1
		}
	}
	for n := range s.count {
		i := (from + n) % s.count
		item := s.item(i)
		if !item.Disabled && strings.HasPrefix(strings.ToLower(text.Strip(item.Label)), start) {
			return i
		}
	}
	return -1
}

// useQuery returns what is in the search field, for reading and changing it, and for the field itself. When the user
// types, the mark goes to the best match.
func useQuery(c *state.Ctx, filter *widget.Filter, mark func(key string)) (query, field state.Binding[string]) {
	query = state.UseBinding(c, filter.Query)
	return query, query.OnChange(func(string) { mark("") })
}
