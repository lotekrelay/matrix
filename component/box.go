package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Box lays out children vertically unless its style sets another direction. Setting Material renders it as a surface,
// and setting Overflow to [style.OverflowScroll] enables scrolling.
func Box(props Props, children ...element.Node) *element.Element {
	return widget.Box(widget.Props(props), children...)
}

// Row returns a [Box] that lays out children horizontally.
func Row(props Props, children ...element.Node) *element.Element {
	return widget.Row(widget.Props(props), children...)
}

// Col returns a [Box] that lays out children vertically.
func Col(props Props, children ...element.Node) *element.Element {
	return widget.Col(widget.Props(props), children...)
}

// Grid returns a [Box] that arranges children in rows and columns.
func Grid(props Props, children ...element.Node) *element.Element {
	return widget.Grid(widget.Props(props), children...)
}

// Spacer expands to fill remaining space in a [Row] or [Col].
func Spacer() *element.Element {
	return widget.Spacer()
}

// Divider renders a separator line with an optional centered Label. It is horizontal unless FlexDirection is
// [style.Column].
func Divider(props Props) *element.Element {
	return widget.Divider(widget.Props(props))
}

// Text renders content with styles merged in order. Use [RichText] when you need full [Props] or mixed styles within
// a single text block.
func Text(content string, styles ...style.Style) *element.Element {
	return widget.Text(content, styles...)
}

// RichText renders spans as a single paragraph.
func RichText(props Props, spans ...text.Span) *element.Element {
	return widget.RichText(widget.Props(props), spans...)
}

// Responsive invokes render with the element's allocated size. When only styles vary by size, prefer [style.When] to
// avoid re-rendering.
func Responsive(props Props, render func(size style.Size) element.Node) *element.Element {
	return widget.Responsive(widget.ResponsiveProps{Props: widget.Props(props), Render: render})
}

// SplitPaneProps configures a [SplitPane].
type SplitPaneProps struct {
	Props
	Ratio     state.Prop[float64] // Fraction of space given to the first pane, in [0, 1]; defaults to 0.5 when nil.
	MinFirst  int                 // Minimum size in cells for the first pane.
	MinSecond int                 // Minimum size in cells for the second pane.
}

// SplitPane displays two resizable panes separated by a divider, arranged side by side unless FlexDirection is
// [style.Column]. Users drag the divider with the mouse or move it with the arrow keys. Horizontal panes keep a
// one-cell margin next to the divider. With Material set to [style.Plain], only a one-cell gap separates the panes and
// the divider appears while interacting with it. Passing nil for one pane gives all space to the other without losing
// its state.
func SplitPane(props SplitPaneProps, first, second element.Node) *element.Element {
	return widget.SplitPane(widget.SplitPaneProps{
		Props: widget.Props(props.Props), Ratio: props.Ratio, MinFirst: props.MinFirst, MinSecond: props.MinSecond,
	}, first, second)
}

// DockProps configures a [Dock].
type DockProps struct {
	Props
	Ratios state.Prop[map[string]float64] // Split-pane ratios keyed by pane ID.
}

// Dock tracks and restores the ratios of descendant [SplitPane] elements that have an ID.
func Dock(props DockProps, children ...element.Node) *element.Element {
	return widget.Dock(widget.DockProps{Props: widget.Props(props.Props), Ratios: props.Ratios}, children...)
}
