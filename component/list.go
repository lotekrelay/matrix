package component

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ScrollViewProps configures a [ScrollView].
type ScrollViewProps struct {
	Props
	FollowEnd      bool // Pins scrolling to the bottom as content grows, unless the user scrolls up.
	HideScrollbar  bool // Hides the scrollbar.
	HorizontalStep int  // Columns scrolled per horizontal step; zero defaults to 4.
}

// ScrollView renders a scrollable container supporting mouse wheel, keyboard, and scrollbar navigation.
func ScrollView(props ScrollViewProps, children ...element.Node) *element.Element {
	return widget.ScrollView(widget.ScrollViewProps{
		Props: widget.Props(props.Props), FollowEnd: props.FollowEnd, HideScrollbar: props.HideScrollbar,
		HorizontalStep: props.HorizontalStep,
	}, children...)
}

// Collection holds common props shared by [List], [Table], and [Tree]. Rendering is virtualized so only visible items
// (plus Overscan) are drawn.
type Collection[T any] struct {
	Props
	Ref          state.Ref[ListHandle] // Receives a [ListHandle] while the view is mounted.
	Items        []T                   // Ordered slice of items.
	ItemKey      func(item T) string   // Returns a stable key for an item; nil uses its decimal index (suitable only for fixed-order slices).
	ItemText     func(item T) string   // Returns searchable text and default display text for an item; nil uses [fmt.Sprint].
	Selected     state.Prop[string]    // Key of the selected item; empty means no selection.
	Filter       Filter                // Search bar for filtering items while preserving their original order.
	FollowEnd    bool                  // Pins scrolling to the bottom as items are appended, unless the user scrolls up.
	ScrollMargin int                   // Minimum rows kept visible above and below the selected item.
	Overscan     int                   // Extra items rendered above and below the visible viewport.
	OnSelect     func(Entry[T])        // Called when the selected item changes.
	OnActivate   func(Entry[T])        // Called when an item is clicked or activated with Enter.
	OnRange      func(start, end int)  // Called when the visible item range [start, end) changes.
}

// ListHandle provides programmatic scrolling for a mounted [List], [Table], or [Tree]. Its zero value is a no-op.
type ListHandle struct {
	*element.Host
}

// ScrollToItem scrolls the view to bring the item with key into view using align, matching
// [element.Host.ScrollIntoView].
func (h ListHandle) ScrollToItem(key string, align style.Align) {
	list.ScrollToItem(h.Host, key, align)
}

// ListProps configures a [List].
type ListProps[T any] struct {
	Collection[T]
	Render    func(Entry[T]) element.Node // Renders an item; nil renders its ItemText.
	RowHeight func(item T, width int) int // Estimates the height in rows of an unmeasured item; nil defaults to 1.
	Group     func(item T) string         // Returns the group heading for an item; the active group header sticks to the top.
}

// List renders a virtualized vertical list of variable-height items.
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

// Column defines a single column in a [Table].
type Column[T any] struct {
	Title   string                      // Column header text.
	Width   style.Dimension             // Column width (for example, 20 or Fr(2)); Auto defaults to Fr(1).
	Align   style.Align                 // Alignment of the header and cells within the column.
	Cell    func(Entry[T]) element.Node // Renders the cell content for a row item.
	Compare func(a, b T) int            // Comparator used to sort by this column; nil disables sorting on the column.
}

// CompareOrdered returns a [Column] comparator that orders items by the value returned by key.
func CompareOrdered[T any, K cmp.Ordered](key func(item T) K) func(a, b T) int {
	return list.CompareOrdered(key)
}

// Sort describes the active sort order of a [Table].
type Sort struct {
	Column     string // Title of the sorted column; empty keeps input order.
	Descending bool   // Reverses the sort order to highest-first.
}

// TableProps configures a [Table].
type TableProps[T any] struct {
	Collection[T]
	Columns []Column[T]      // Column definitions ordered left to right.
	Sort    state.Prop[Sort] // Active row sort order.
}

// Table renders items in rows across defined columns. When a [style.Border] is set, internal grid lines are drawn
// between cells as well.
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

// TreeProps configures a [Tree], where Items are the root nodes.
type TreeProps[T any] struct {
	Collection[T]
	Children   func(item T) []T            // Returns the child items of item.
	Leaf       func(item T) bool           // Reports whether item has no children without calling Children; nil invokes Children for each visible item.
	Expanded   state.Prop[[]string]        // Keys of currently expanded items.
	Render     func(Entry[T]) element.Node // Renders an item; nil renders its ItemText.
	Branches   style.Frame                 // Box-drawing characters for tree guide lines; zero disables branch lines.
	OpenIcon   Icon                        // Icon for expanded items; defaults to [IconChevronDown].
	ClosedIcon Icon                        // Icon for collapsed items with children; defaults to [IconChevronRight].
}

// Tree renders a hierarchical, expandable list of items.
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

// TabsProps configures [Tabs].
type TabsProps struct {
	Props
	Panels      []Panel            // Tab panels in display order.
	Selected    state.Prop[string] // ID of the active tab; defaults to the first enabled tab when empty.
	KeepMounted bool               // Keeps inactive tabs mounted inside an [element.Activity] to preserve their state.
}

// Tabs renders a tab bar and displays the active panel's content.
func Tabs(props TabsProps) *element.Element {
	return list.Tabs(list.TabsProps{
		Props: widget.Props(props.Props), Selected: props.Selected, KeepMounted: props.KeepMounted,
		Panels: widget.All(props.Panels, func(panel Panel) list.Panel {
			return list.Panel{Item: widget.ItemOf(panel.Item), Content: panel.Content}
		}),
	})
}

// AccordionProps configures an [Accordion].
type AccordionProps struct {
	Props
	Panels   []Panel              // Collapsible sections in display order.
	Expanded state.Prop[[]string] // IDs of currently expanded sections.
	Multiple bool                 // Allows multiple sections to be expanded simultaneously.
}

// Accordion renders a vertical list of collapsible sections.
func Accordion(props AccordionProps) *element.Element {
	return list.Accordion(list.AccordionProps{
		Props: widget.Props(props.Props), Expanded: props.Expanded, Multiple: props.Multiple,
		Panels: widget.All(props.Panels, func(panel Panel) list.Panel {
			return list.Panel{Item: widget.ItemOf(panel.Item), Content: panel.Content}
		}),
	})
}
