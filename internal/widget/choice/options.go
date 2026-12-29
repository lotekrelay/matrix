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

// Choices holds the shared option-list props for component.Choices[T],
// parameterized by option type C (component.Choice[T]) and entry type E (component.Entry[C]).
type Choices[T comparable, C any, E widget.EntryShape[C]] struct {
	Options  []widget.Option[T, C]
	Render   func(E) element.Node
	Filter   widget.Filter
	OnCustom func(query string)
}

func (p *Choices[T, C, E]) source() source {
	return sourceOf(p.Options, func(o *widget.Option[T, C]) *widget.Item { return &o.Item })
}

// indexOf returns the index of the first option matching value, or -1.
func (p *Choices[T, C, E]) indexOf(value T) int {
	return slices.IndexFunc(p.Options, func(o widget.Option[T, C]) bool { return o.Value == value })
}

// isMissing reports whether value is unset. A zero value counts as set if an
// option explicitly represents it.
func (p *Choices[T, C, E]) isMissing(value T) bool {
	var zero T
	return value == zero && p.indexOf(value) < 0
}

// content renders the row body after its leading indicator. Custom Render
// callbacks receive [style.Selected] when chosen and [style.Focused] when the
// keyboard cursor is on the row; otherwise line renders the default item layout.
// Setting off disables the option regardless of its item state.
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

// groupOf renders an inline group tag for i while active filtering hides group headings.
func groupOf(th *style.Theme, r *rows, i *widget.Item) element.Node {
	if r.search == "" || i.Group == "" {
		return nil
	}
	return widget.Fixed(i.Group, widget.QuietIn(th, i.Disabled))
}

// optionLine lays out a list row with its leading indicator before content.
func optionLine(mark, content element.Node) *element.Element {
	return widget.Host("Option", widget.Props{Style: style.Style{
		FlexDirection: style.Row, Gap: 1, FlexGrow: 1, MinWidth: style.Zero,
	}}, mark, content)
}

// checkMark renders the leading status glyph: "+" for a custom-typed option,
// a check icon when chosen, or a blank spacer otherwise.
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

// itemWidth returns the single-line cell width of i including its optional parts.
func itemWidth(i *widget.Item) int {
	n := text.Width(i.Label)
	for _, part := range []string{i.Icon.Glyph(), i.Badge, i.Description} {
		if part != "" {
			n += 1 + text.Width(part)
		}
	}
	return n
}

// typeAhead matches options by typed label prefixes within a short time window.
type typeAhead struct {
	typed string
	last  time.Time
}

// typePause is the idle timeout after which the type-ahead prefix resets.
const typePause = time.Second

// isActive reports whether the buffered type-ahead prefix is still within typePause.
func (a *typeAhead) isActive(now time.Time) bool { return a.typed != "" && now.Sub(a.last) < typePause }

// find returns the index of the next enabled option matching the accumulated
// prefix starting from at, or -1. Repeating the same rune cycles through
// options starting with that rune.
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

// useQuery binds the filter query state and returns a field binding that clears
// the row highlight on edit so the cursor jumps to the top match.
func useQuery(c *state.Ctx, filter *widget.Filter, mark func(key string)) (query, field state.Binding[string]) {
	query = state.UseBinding(c, filter.Query)
	return query, query.OnChange(func(string) { mark("") })
}
