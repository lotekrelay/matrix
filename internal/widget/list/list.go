package list

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Props are the props of a component.List.
type Props[T any, E widget.EntryShape[T]] struct {
	Collection[T, E]
	Render    func(E) element.Node
	RowHeight func(item T, width int) int
	Group     func(item T) string
}

// List is component.List.
func List[T any, E widget.EntryShape[T]](p Props[T, E]) *element.Element {
	return widget.Render("List", p.Key, renderList[T, E], p)
}

func renderList[T any, E widget.EntryShape[T]](c *state.Ctx, p Props[T, E]) element.Node {
	th := widget.UseTheme(c)
	f := useFinder(c, p.Items)
	v := p.pane(c, "List")
	if widget.Fills(&p.Style) {
		v.FlexGrow = 1
	}
	o := f.filter(v.search, p.ItemText)
	if p.Group != nil {
		// With space around the rows, the line after a group is the half line that ends its last row.
		v.gap = groupGap(th, v.pad)
		o = f.group(o, v.gap, p.Group)
	}
	entry := p.arrange(v, f, o)
	v.custom = p.Render != nil
	if p.RowHeight != nil && v.custom {
		v.estimate = func(row, width int) int { return p.RowHeight(p.Items[o.item(row)], width) }
	}
	v.draw = func(row int, s style.State, _ style.Border) []element.Node {
		e := entry(row, s)
		if p.Render != nil {
			return []element.Node{p.Render(widget.EntryAs[E](e))}
		}
		return []element.Node{p.label(&e)}
	}
	return v.render(c)
}

// useFinder returns the finder of a component, for items.
func useFinder[T any](c *state.Ctx, items []T) *finder[T] {
	f := state.UseMemo(c, func() *finder[T] { return new(finder[T]) }, state.OnMount)
	f.take(items)
	return f
}
