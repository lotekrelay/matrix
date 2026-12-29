package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/overlay"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Parts are what a [Card], a [Dialog] and a [Confirm] have around their content.
type Parts struct {
	Title    string       // Heading.
	Subtitle string       // Smaller text below it.
	Header   element.Node // Shown in place of the two.
	Footer   element.Node // Shown below the content, at the start.
	Actions  element.Node // Shown below the content, at the end.
}

// CardProps are the props of a [Card].
type CardProps struct {
	Props
	Parts
	OnClose func() // Called by the close button. Nil has none.
}

// Card is a panel around children. In Text Mode one that nothing else is said about is a region of the page, with a
// thin line around it and room inside. With a Material, an Elevation or a Tone, or with an OnClick, it is filled. In
// Pixel Mode it is raised unless its Elevation is [style.Flat].
func Card(props CardProps, children ...element.Node) *element.Element {
	return widget.Card(widget.CardProps{
		Props: widget.Props(props.Props), Parts: widget.Parts(props.Parts), OnClose: props.OnClose,
	}, children...)
}

// DialogProps are the props of a [Dialog].
type DialogProps struct {
	Props
	Parts
	Open       state.Prop[bool] // Whether it is on the screen.
	Side       style.Side       // Side of the terminal to slide in from and stay at, as a drawer; zero is the middle.
	NoBackdrop bool             // Does not dim what is behind it.
	NoClose    bool             // Leaves out the close button.
}

// Dialog is a [Card] above everything else that keeps the focus while it is open. Escape, the close button and a click
// outside of it close it.
func Dialog(props DialogProps, children ...element.Node) *element.Element {
	return overlay.Dialog(overlay.DialogProps{
		Props: widget.Props(props.Props), Parts: widget.Parts(props.Parts), Open: props.Open, Side: props.Side,
		NoBackdrop: props.NoBackdrop, NoClose: props.NoClose,
	}, children...)
}

// ConfirmProps are the props of a [Confirm].
type ConfirmProps struct {
	Props
	Parts
	Value    state.Prop[bool] // Answer that is highlighted.
	Yes      string           // Label of the answer true; empty is that of the [Locale].
	No       string           // Label of the answer false; empty is that of the [Locale].
	OnSubmit func(yes bool)   // Called with the answer the user gives.
}

// Confirm asks a question to be answered with yes or no, also by the keys y and n. With a FlexDirection of
// [style.Row] it takes a single row.
func Confirm(props ConfirmProps, children ...element.Node) *element.Element {
	return overlay.Confirm(overlay.ConfirmProps{
		Props: widget.Props(props.Props), Parts: widget.Parts(props.Parts), Value: props.Value, Yes: props.Yes,
		No: props.No, OnSubmit: props.OnSubmit,
	}, children...)
}

// PopoverProps are the props of a [Popover].
type PopoverProps struct {
	Props                     // Those of the panel.
	Open     state.Prop[bool] // Whether it is on the screen.
	Content  element.Node     // What it shows.
	Side     style.Side       // Side of the trigger to open on if there is room; zero is the bottom.
	Anchor   style.Rect       // Cells to open beside instead of the trigger.
	NonModal bool             // Leaves the focus where it is, and what is behind it to the mouse.
}

// Popover shows a panel beside trigger. A click on trigger opens and closes it, and Escape and a click outside of it
// close it.
func Popover(props PopoverProps, trigger element.Node) *element.Element {
	return overlay.Popover(overlay.PopoverProps{
		Props: widget.Props(props.Props), Open: props.Open, Content: props.Content, Side: props.Side,
		Anchor: props.Anchor, NonModal: props.NonModal,
	}, trigger)
}
