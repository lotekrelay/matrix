package widget

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Item is component.Item.
type Item struct {
	ID          string
	Label       string
	Icon        Icon
	Badge       string
	Description string
	Group       string
	Keywords    []string
	Disabled    bool
}

// Key returns the identity of i among the others.
func (i *Item) Key() string {
	if i.ID != "" {
		return i.ID
	}
	return i.Label
}

// ItemShape is what component.Item looks like, with component.Icon as I.
type ItemShape[I ~string] interface {
	~struct {
		ID          string
		Label       string
		Icon        I
		Badge       string
		Description string
		Group       string
		Keywords    []string
		Disabled    bool
	}
}

// ItemOf returns a component.Item as an [Item].
func ItemOf[S ItemShape[I], I ~string](item S) Item {
	i := struct {
		ID          string
		Label       string
		Icon        I
		Badge       string
		Description string
		Group       string
		Keywords    []string
		Disabled    bool
	}(item)
	return Item{i.ID, i.Label, Icon(i.Icon), i.Badge, i.Description, i.Group, i.Keywords, i.Disabled}
}

// ItemAs returns i as a component.Item.
func ItemAs[S ItemShape[I], I ~string](i Item) S {
	return S(struct {
		ID          string
		Label       string
		Icon        I
		Badge       string
		Description string
		Group       string
		Keywords    []string
		Disabled    bool
	}{i.ID, i.Label, I(i.Icon), i.Badge, i.Description, i.Group, i.Keywords, i.Disabled})
}

// Option is a component.Choice[T], which is a C, taken apart.
type Option[T comparable, C any] struct {
	Item
	Value  T
	Choice C // The choice itself, for functions of the user that want one.
}

// Options returns choices taken apart by the function of.
func Options[T comparable, C any](choices []C, of func(choice C) (Item, T)) []Option[T, C] {
	options := make([]Option[T, C], len(choices))
	for i, choice := range choices {
		o := &options[i]
		o.Choice = choice
		o.Item, o.Value = of(choice)
	}
	return options
}

// All returns what of makes of each item, for slices of a type of package component.
func All[T, U any](items []T, of func(item T) U) []U {
	if items == nil {
		return nil
	}
	all := make([]U, len(items))
	for i, item := range items {
		all[i] = of(item)
	}
	return all
}

// Entry is component.Entry[T], which converts to it if T is a type of the caller.
type Entry[T any] struct {
	Item    T
	Key     string
	Index   int
	Depth   int
	State   style.State
	Matches []text.Range
}

// EntryShape is what component.Entry[T] looks like.
type EntryShape[T any] interface {
	~struct {
		Item    T
		Key     string
		Index   int
		Depth   int
		State   style.State
		Matches []text.Range
	}
}

// EntryAs returns e as a component.Entry[T], for a function of the user that takes one.
func EntryAs[E EntryShape[T], T any](e Entry[T]) E { return E(e) }

// Filter is component.Filter, which converts to it.
type Filter struct {
	Show        bool
	Query       state.Prop[string]
	Placeholder string
	Empty       element.Node
	Manual      bool
	Loading     bool
}

// Parts is component.Parts, which converts to it.
type Parts struct {
	Title    string
	Subtitle string
	Header   element.Node
	Footer   element.Node
	Actions  element.Node
}

// Lines is component.Lines, which converts to it.
type Lines struct {
	LineNumbers bool
	Gutter      func(line int) element.Node
	Highlights  func(line int, content string) []text.Range
}

// ItemHead returns the icon of i, its label in ink with matches marked, and its badge, for a row that has them.
func ItemHead(th *style.Theme, i *Item, ink style.Ink, matches []text.Range) *element.Element {
	var icon, badge element.Node
	if i.Icon != "" {
		icon = Fixed(i.Icon.Glyph(), style.Ink{})
	}
	if i.Badge != "" {
		badge = Fixed(i.Badge, QuietIn(th, i.Disabled))
	}
	label := RichText(Props{Style: style.Style{TextWrap: style.WrapTruncate}}, text.Mark(i.Label, ink, matches...)...)
	return element.Fragment(icon, label, badge)
}

// ItemLine returns i in a single line: its [ItemHead], and its description at the end if there is room. It has no
// states of its own, as [RowStyle] is for what is around it.
func ItemLine(th *style.Theme, i *Item, matches []text.Range) *element.Element {
	return Host("Item", Props{Style: style.Style{FlexDirection: style.Row, Gap: 1, FlexGrow: 1, MinWidth: style.Zero}},
		ItemHead(th, i, style.Ink{}, matches), ItemEnd(th, i))
}

// ItemEnd returns the description of i for the end of its row, or nil. It has what the rest leaves, so that the label
// is not cut for it.
func ItemEnd(th *style.Theme, i *Item) element.Node {
	if i.Description == "" {
		return nil
	}
	return Text(i.Description, style.Style{
		Ink: QuietIn(th, i.Disabled), TextWrap: style.WrapTruncate, FlexGrow: 1, FlexBasis: style.Zero,
		MinWidth: style.Zero, TextAlign: style.End,
	})
}
