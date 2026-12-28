package list

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Column is component.Column[T], with component.Entry[T] as E.
type Column[T any, E widget.EntryShape[T]] struct {
	Title   string
	Width   style.Dimension
	Align   style.Align
	Cell    func(E) element.Node
	Compare func(a, b T) int
}

// CompareOrdered is component.CompareOrdered.
func CompareOrdered[T any, K cmp.Ordered](key func(item T) K) func(a, b T) int {
	return func(a, b T) int { return cmp.Compare(key(a), key(b)) }
}

// Sort is component.Sort, which converts to it.
type Sort struct {
	Column     string
	Descending bool
}

// SortShape is what component.Sort looks like.
type SortShape interface {
	~struct {
		Column     string
		Descending bool
	}
}

// next returns the order after a click on the heading of a column: from the lowest, then from the highest, and then as
// the items were given.
func (s Sort) next(column string) Sort {
	switch {
	case s.Column != column:
		return Sort{Column: column}
	case !s.Descending:
		return Sort{Column: column, Descending: true}
	}
	return Sort{}
}

// TableProps are the props of a component.Table, with component.Sort as S.
type TableProps[T any, E widget.EntryShape[T], S SortShape] struct {
	Collection[T, E]
	Columns []Column[T, E]
	Sort    state.Prop[S]
}

// Table is component.Table.
func Table[T any, E widget.EntryShape[T], S SortShape](p TableProps[T, E, S]) *element.Element {
	return widget.Render("Table", p.Key, renderTable[T, E, S], p)
}

func renderTable[T any, E widget.EntryShape[T], S SortShape](c *state.Ctx, p TableProps[T, E, S]) element.Node {
	th := widget.UseTheme(c)
	f := useFinder(c, p.Items)
	sort := state.UseBinding(c, p.Sort)
	v := p.pane(c, "Table")
	v.Props, v.rowRole, v.custom, v.marks = v.As("grid"), "row", true, true

	o := f.filter(v.search, p.ItemText)
	by := Sort(sort.Get())
	for i := range p.Columns {
		if col := &p.Columns[i]; by.Column != "" && col.Title == by.Column && col.Compare != nil {
			o, v.sorted = f.sort(o, by.Column, by.Descending, col.Compare), by
			break
		}
	}
	entry := p.arrange(v, f, o)

	g := gridOf(th, &p.Border)
	for i := range p.Columns {
		g.add(p.Columns[i].Width, i == len(p.Columns)-1)
	}
	v.look = g.style()
	v.draw = func(row int, s style.State, mark style.Border) []element.Node {
		e := entry(row, s)
		cells := make([]element.Node, len(p.Columns))
		for i := range p.Columns {
			col := &p.Columns[i]
			var content element.Node
			if col.Cell != nil {
				content = col.Cell(widget.EntryAs[E](e))
			} else {
				content = p.label(&e)
			}
			if i > 0 {
				mark = noMark
			}
			cells[i] = widget.Host("Cell", widget.Props{Role: "gridcell", Style: g.cell(i, col.Align, mark)}, content)
		}
		return cells
	}

	headings := make([]element.Node, len(p.Columns))
	for i := range p.Columns {
		col := &p.Columns[i]
		look := g.cell(i, col.Align, noMark)
		if col.Compare == nil {
			headings[i] = v.heading(th, col.Title, "", look, nil)
			continue
		}
		mark := "↕"
		if by.Column == col.Title && by.Column != "" {
			if mark = "↑"; by.Descending {
				mark = "↓"
			}
		}
		headings[i] = v.heading(th, col.Title, mark, look, func(*event.MouseEvent) { sort.Set(S(by.next(col.Title))) })
	}
	line := g.style()
	line.BG, line.FG, line.FlexShrink = th.BGSecondary, th.FGSecondary, style.Off
	v.head = widget.Host("Header", widget.Props{Role: "row", Style: line}, headings...)
	if g.lines == (lines{}) {
		return v.render(c)
	}
	v.head = element.Fragment(v.head, g.rule())
	return g.around(c, v)
}

// heading returns the heading of a column. One to sort by has a mark for the order, and is something to press.
func (p *pane) heading(
	th *style.Theme, title, mark string, look style.Style, sort func(*event.MouseEvent),
) element.Node {
	ink := style.Ink{Attrs: style.Bold}
	props := widget.Props{Role: "columnheader", Label: title, Style: look}
	var sign element.Node
	if sort != nil {
		sign = widget.Fixed(mark, ink)
		if mark == "↕" {
			sign = widget.Fixed(mark, style.Ink{FG: th.FGDisabled})
		} else {
			props.FG = th.FGHighlight
		}
		props.Focusable, props.MouseShape = true, style.MouseShapePointer
		props.When = style.When{
			style.Hovered: {Ink: style.Ink{FG: widget.Accent(th, p.Tone, style.Primary)}},
			style.FocusVisible: {Border: style.Border{
				Frame: style.FrameBar, Color: widget.Accent(th, p.Tone, style.Primary),
			}},
		}
		props.OnClick = sort
		props.OnMouseDown = func(ev *event.MouseEvent) {
			// Whoever sorts with the mouse goes on with the rows.
			ev.PreventDefault()
			p.mem.host.Current.Focus()
		}
	}
	return widget.Host("Heading", props, widget.Host("Heading", widget.Props{Style: style.Style{
		FlexDirection: style.Row, Gap: 1, JustifyContent: look.AlignItems,
	}}, widget.Line(title, ink), sign))
}
