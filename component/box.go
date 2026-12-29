package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Box lays out children, below each other unless its style says otherwise. A Material turns it into a surface, and an
// Overflow of [style.OverflowScroll] lets it scroll.
func Box(props Props, children ...element.Node) *element.Element {
	return widget.Box(widget.Props(props), children...)
}

// Row is a [Box] with children side by side.
func Row(props Props, children ...element.Node) *element.Element {
	return widget.Row(widget.Props(props), children...)
}

// Col is a [Box] with children below each other.
func Col(props Props, children ...element.Node) *element.Element {
	return widget.Col(widget.Props(props), children...)
}

// Grid is a [Box] with children in rows and columns.
func Grid(props Props, children ...element.Node) *element.Element {
	return widget.Grid(widget.Props(props), children...)
}

// Spacer takes up the space left over in a [Row] or [Col].
func Spacer() *element.Element {
	return widget.Spacer()
}

// Divider is a line, horizontal unless its FlexDirection is [style.Column], with its Label in the middle.
func Divider(props Props) *element.Element {
	return widget.Divider(widget.Props(props))
}

// Text shows content in the given styles, laid over each other. [RichText] takes other props, and several styles in one
// text.
func Text(content string, styles ...style.Style) *element.Element {
	return widget.Text(content, styles...)
}

// RichText shows spans as one paragraph.
func RichText(props Props, spans ...text.Span) *element.Element {
	return widget.RichText(widget.Props(props), spans...)
}

// Responsive shows what render returns for the size it is given. If only styles differ, [style.When] does it without
// rendering.
func Responsive(props Props, render func(size style.Size) element.Node) *element.Element {
	return widget.Responsive(widget.ResponsiveProps{Props: widget.Props(props), Render: render})
}

// SplitPaneProps are the props of a [SplitPane].
type SplitPaneProps struct {
	Props
	Ratio     state.Prop[float64] // Share of the space that the first pane has, from 0 to 1. Nil starts at a half.
	MinFirst  int                 // Fewest cells for the first pane.
	MinSecond int                 // Fewest cells for the second pane.
}

// SplitPane shows two panes, side by side unless its FlexDirection is [style.Column]. The user moves the line between
// them with the mouse or the arrow keys. Panes that are side by side keep a cell of space toward the line, so that what
// is in them is not up against it. With a Material of [style.Plain] there is only a cell of space between the panes,
// and the line shows while the user is at it. A pane that is nil leaves the room to the other one, which keeps its
// state.
func SplitPane(props SplitPaneProps, first, second element.Node) *element.Element {
	return widget.SplitPane(widget.SplitPaneProps{
		Props: widget.Props(props.Props), Ratio: props.Ratio, MinFirst: props.MinFirst, MinSecond: props.MinSecond,
	}, first, second)
}

// DockProps are the props of a [Dock].
type DockProps struct {
	Props
	Ratios state.Prop[map[string]float64] // Ratio of each split pane, by its ID.
}

// Dock keeps the ratios of the split panes inside it that have an ID, to save and restore a layout.
func Dock(props DockProps, children ...element.Node) *element.Element {
	return widget.Dock(widget.DockProps{Props: widget.Props(props.Props), Ratios: props.Ratios}, children...)
}
