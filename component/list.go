package component

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ScrollViewProps are the props of a [ScrollView].
type ScrollViewProps struct {
	Props
	FollowEnd      bool // Stays at the end while content is added, unless the user has scrolled up.
	HideScrollbar  bool // Leaves out the scrollbar.
	HorizontalStep int  // Cells to scroll sideways at a time. Zero is 4.
}

// ScrollView scrolls through children with the wheel, the keys and a scrollbar.
func ScrollView(props ScrollViewProps, children ...element.Node) *element.Element {
	return widget.ScrollView(widget.ScrollViewProps{
		Props: widget.Props(props.Props), FollowEnd: props.FollowEnd, HideScrollbar: props.HideScrollbar,
		HorizontalStep: props.HorizontalStep,
	}, children...)
}

// Collection is what [List], [Table] and [Tree] have in common: [Props] with items, one of which is selected, and a
// [Filter]. Only the items that show are drawn, so there can be any number of them.
type Collection[T any] struct {
	Props
	Ref          state.Ref[ListHandle] // Gets hold of the view while it is mounted.
	Items        []T                   // The items in order.
	ItemKey      func(item T) string   // Returns the identity of an item. Nil is its index as a decimal, for items that are never reordered.
	ItemText     func(item T) string   // Returns the text of an item, to search and to show if nothing else draws it. Nil is [fmt.Sprint].
	Selected     state.Prop[string]    // Key of the item that is selected. If it is empty, none is.
	Filter       Filter                // Search field for the items. Matches stay in order.
	FollowEnd    bool                  // Stays at the end while items are added, unless the user has scrolled up.
	ScrollMargin int                   // Rows to keep in view above and below the item that is selected.
	Overscan     int                   // Items to draw above and below those that show.
	OnSelect     func(Entry[T])        // Called when the user has selected another item.
	OnActivate   func(Entry[T])        // Called when the user presses Enter on an item, or clicks on it.
	OnRange      func(start, end int)  // Called when other items are drawn, with the index of the first and the one after the last.
}

// ListHandle is a mounted [List], [Table] or [Tree]. The zero handle does nothing.
type ListHandle struct {
	*element.Host
}

// ScrollToItem scrolls so that the item with a key shows, as [element.Host.ScrollIntoView] does.
func (h ListHandle) ScrollToItem(key string, align style.Align) {
	list.ScrollToItem(h.Host, key, align)
}

// ListProps are the props of a [List].
type ListProps[T any] struct {
	Collection[T]
	Render    func(Entry[T]) element.Node // Draws an item. Nil draws its text.
	RowHeight func(item T, width int) int // Estimates the rows of an item that has not been drawn yet. Nil is one.
	Group     func(item T) string         // Returns the heading to list an item under. The current one stays at the top.
}

// List shows items of any height below each other.
func List[T any](props ListProps[T]) *element.Element {
	return list.List(list.Props[T, Entry[T]]{
		Collection: list.Collection[T, Entry[T]]{
			Props: widget.Props(props.Props), Handle: widget.HandleRef(props.Ref), Items: props.Items,
			ItemKey: props.ItemKey, ItemText: props.ItemText, Selected: props.Selected,
			Filter: widget.Filter(props.Filter), FollowEnd: props.FollowEnd, ScrollMargin: props.ScrollMargin,
			Overscan: props.Overscan, OnSelect: props.OnSelect, OnActivate: props.OnActivate, OnRange: props.OnRange,
		},
		Render: props.Render, RowHeight: props.RowHeight, Group: props.Group,
	})
}

// Column is a column of a [Table].
type Column[T any] struct {
	Title   string                      // Heading.
	Width   style.Dimension             // Width, such as 20 or Fr(2). Auto is Fr(1).
	Align   style.Align                 // Place of heading and cells in the column.
	Cell    func(Entry[T]) element.Node // Draws the cell for an item.
	Compare func(a, b T) int            // Compares two items by the column. Nil does not let the user sort by it.
}

// CompareOrdered returns a Compare for a [Column] by what key returns for an item.
func CompareOrdered[T any, K cmp.Ordered](key func(item T) K) func(a, b T) int {
	return list.CompareOrdered(key)
}

// Sort is the order of a [Table].
type Sort struct {
	Column     string // Title of the column to sort by. If it is empty, items stay in order.
	Descending bool   // Sorts from the highest to the lowest.
}

// TableProps are the props of a [Table].
type TableProps[T any] struct {
	Collection[T]
	Columns []Column[T]      // Columns from left to right.
	Sort    state.Prop[Sort] // Order of the rows.
}

// Table shows a row for each item, with a cell in each column. If it has a [style.Border], there are lines between the
// cells as well.
func Table[T any](props TableProps[T]) *element.Element {
	return list.Table(list.TableProps[T, Entry[T], Sort]{
		Collection: list.Collection[T, Entry[T]]{
			Props: widget.Props(props.Props), Handle: widget.HandleRef(props.Ref), Items: props.Items,
			ItemKey: props.ItemKey, ItemText: props.ItemText, Selected: props.Selected,
			Filter: widget.Filter(props.Filter), FollowEnd: props.FollowEnd, ScrollMargin: props.ScrollMargin,
			Overscan: props.Overscan, OnSelect: props.OnSelect, OnActivate: props.OnActivate, OnRange: props.OnRange,
		},
		Columns: widget.All(props.Columns, func(column Column[T]) list.Column[T, Entry[T]] {
			return list.Column[T, Entry[T]](column)
		}),
		Sort: props.Sort,
	})
}

// TreeProps are the props of a [Tree]. Its Items are the roots.
type TreeProps[T any] struct {
	Collection[T]
	Children   func(item T) []T            // Returns the items below one.
	Leaf       func(item T) bool           // Reports whether there are none, without getting them. Nil calls Children for every item that shows.
	Expanded   state.Prop[[]string]        // Keys of the items that show what is below them.
	Render     func(Entry[T]) element.Node // Draws an item. Nil draws its text.
	Branches   style.Frame                 // Characters of the lines between items. Without one there are no lines.
	OpenIcon   Icon                        // Icon of an item that is expanded. If it is empty, that is [IconChevronDown].
	ClosedIcon Icon                        // Icon of an item that is not, but could be. If it is empty, that is [IconChevronRight].
}

// Tree shows items of any type with other items below them, which the user can show and hide.
func Tree[T any](props TreeProps[T]) *element.Element {
	return list.Tree(list.TreeProps[T, Entry[T]]{
		Collection: list.Collection[T, Entry[T]]{
			Props: widget.Props(props.Props), Handle: widget.HandleRef(props.Ref), Items: props.Items,
			ItemKey: props.ItemKey, ItemText: props.ItemText, Selected: props.Selected,
			Filter: widget.Filter(props.Filter), FollowEnd: props.FollowEnd, ScrollMargin: props.ScrollMargin,
			Overscan: props.Overscan, OnSelect: props.OnSelect, OnActivate: props.OnActivate, OnRange: props.OnRange,
		},
		Children: props.Children, Leaf: props.Leaf, Expanded: props.Expanded, Render: props.Render,
		Branches: props.Branches, OpenIcon: widget.Icon(props.OpenIcon), ClosedIcon: widget.Icon(props.ClosedIcon),
	})
}

// TabsProps are the props of [Tabs].
type TabsProps struct {
	Props
	Panels      []Panel            // The tabs with their content.
	Selected    state.Prop[string] // ID of the tab that shows. If it is empty, that is the first one that is not disabled.
	KeepMounted bool               // Hides the other tabs in an [element.Activity] instead of unmounting them, so that they keep their state.
}

// Tabs shows one of several panels, and a bar to switch between them.
func Tabs(props TabsProps) *element.Element {
	return list.Tabs(list.TabsProps{
		Props: widget.Props(props.Props), Selected: props.Selected, KeepMounted: props.KeepMounted,
		Panels: widget.All(props.Panels, func(panel Panel) list.Panel {
			return list.Panel{Item: widget.ItemOf(panel.Item), Content: panel.Content}
		}),
	})
}

// AccordionProps are the props of an [Accordion].
type AccordionProps struct {
	Props
	Panels   []Panel              // The sections with their content.
	Expanded state.Prop[[]string] // IDs of the sections that show their content.
	Multiple bool                 // Lets several of them do so at a time.
}

// Accordion shows the headings of panels below each other. The user can show and hide the content of each.
func Accordion(props AccordionProps) *element.Element {
	return list.Accordion(list.AccordionProps{
		Props: widget.Props(props.Props), Expanded: props.Expanded, Multiple: props.Multiple,
		Panels: widget.All(props.Panels, func(panel Panel) list.Panel {
			return list.Panel{Item: widget.ItemOf(panel.Item), Content: panel.Content}
		}),
	})
}
