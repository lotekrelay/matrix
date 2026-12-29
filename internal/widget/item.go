package widget

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Item mirrors component.Item.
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

// Key returns i.ID if non-empty, or i.Label otherwise.
func (i *Item) Key() string {
	if i.ID != "" {
		return i.ID
	}
	return i.Label
}

// ItemShape constrains types with the same struct layout as component.Item, parameterized by its icon type I.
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

// ItemOf converts a component.Item value to an [Item].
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

// ItemAs converts i to a component.Item value.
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

// Option unpacks a component.Choice[T] into its [Item], Value, and original Choice.
type Option[T comparable, C any] struct {
	Item
	Value  T
	Choice C // Original choice value passed back to caller callbacks.
}

// Options unpacks choices into a slice of [Option] values using of.
func Options[T comparable, C any](choices []C, of func(choice C) (Item, T)) []Option[T, C] {
	options := make([]Option[T, C], len(choices))
	for i, choice := range choices {
		o := &options[i]
		o.Choice = choice
		o.Item, o.Value = of(choice)
	}
	return options
}

// All maps each element of items through of, preserving a nil slice.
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

// Entry mirrors component.Entry[T] and converts directly when T matches.
type Entry[T any] struct {
	Item    T
	Key     string
	Index   int
	Depth   int
	State   style.State
	Matches []text.Range
}

// EntryShape constrains types with the same struct layout as component.Entry[T].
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

// EntryAs converts e to a component.Entry[T] value.
func EntryAs[E EntryShape[T], T any](e Entry[T]) E { return E(e) }

// Filter mirrors component.Filter and is directly convertible to it.
type Filter struct {
	Show        bool
	Query       state.Prop[string]
	Placeholder string
	Empty       element.Node
	Manual      bool
	Loading     bool
}

// Parts mirrors component.Parts and is directly convertible to it.
type Parts struct {
	Title    string
	Subtitle string
	Header   element.Node
	Footer   element.Node
	Actions  element.Node
}

// Lines mirrors component.Lines and is directly convertible to it.
type Lines struct {
	LineNumbers bool
	Gutter      func(line int) element.Node
	Highlights  func(line int, content string) []text.Range
}

// ItemHead returns a fragment containing i's icon, highlighted label, and badge.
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

// ItemLine renders i on a single row with [ItemHead] followed by a trailing
// description from [ItemEnd]. Interactive states are left to the enclosing row
// (see [RowStyle]).
func ItemLine(th *style.Theme, i *Item, matches []text.Range) *element.Element {
	return Host("Item", Props{Style: style.Style{FlexDirection: style.Row, Gap: 1, FlexGrow: 1, MinWidth: style.Zero}},
		ItemHead(th, i, style.Ink{}, matches), ItemEnd(th, i))
}

// ItemEnd returns i's right-aligned description text, or nil if empty.
// It uses FlexBasis 0 so the description truncates before compressing the label.
func ItemEnd(th *style.Theme, i *Item) element.Node {
	if i.Description == "" {
		return nil
	}
	return Text(i.Description, style.Style{
		Ink: QuietIn(th, i.Disabled), TextWrap: style.WrapTruncate, FlexGrow: 1, FlexBasis: style.Zero,
		MinWidth: style.Zero, TextAlign: style.End,
	})
}
