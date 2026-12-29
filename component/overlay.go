package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/overlay"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Parts defines optional chrome shared by [Card], [Dialog], and [Confirm].
type Parts struct {
	Title    string       // Heading text.
	Subtitle string       // Secondary text displayed below Title.
	Header   element.Node // Custom header rendered instead of Title and Subtitle.
	Footer   element.Node // Leading content rendered below the body.
	Actions  element.Node // Trailing action controls rendered below the body.
}

// CardProps configures a [Card].
type CardProps struct {
	Props
	Parts
	OnClose func() // Callback for the close button; nil omits the close button.
}

// Card wraps children in a styled container panel. In Text Mode, a default Card renders with a thin border and inner
// padding, and fills its background when Material, Elevation, Tone, or OnClick is set. In Pixel Mode, it renders as a
// raised surface unless Elevation is [style.Flat].
func Card(props CardProps, children ...element.Node) *element.Element {
	return widget.Card(widget.CardProps{
		Props: widget.Props(props.Props), Parts: widget.Parts(props.Parts), OnClose: props.OnClose,
	}, children...)
}

// DialogProps configures a [Dialog].
type DialogProps struct {
	Props
	Parts
	Open       state.Prop[bool] // Controls whether the dialog is visible.
	Side       style.Side       // Terminal edge to anchor the dialog as a drawer; zero centers it.
	NoBackdrop bool             // Disables dimming of content behind the dialog.
	NoClose    bool             // Omits the close button.
}

// Dialog renders a modal [Card] overlay that traps focus while open. Pressing Escape, clicking the close button, or
// clicking outside dismisses it.
func Dialog(props DialogProps, children ...element.Node) *element.Element {
	return overlay.Dialog(overlay.DialogProps{
		Props: widget.Props(props.Props), Parts: widget.Parts(props.Parts), Open: props.Open, Side: props.Side,
		NoBackdrop: props.NoBackdrop, NoClose: props.NoClose,
	}, children...)
}

// ConfirmProps configures a [Confirm] prompt.
type ConfirmProps struct {
	Props
	Parts
	Value    state.Prop[bool] // Currently highlighted choice.
	Yes      string           // Label for the true option; defaults to [Locale].
	No       string           // Label for the false option; defaults to [Locale].
	OnSubmit func(yes bool)   // Called with the user's chosen answer.
}

// Confirm renders a yes/no confirmation prompt that also accepts the y and n keys. Setting FlexDirection to [style.Row]
// displays it on a single row.
func Confirm(props ConfirmProps, children ...element.Node) *element.Element {
	return overlay.Confirm(overlay.ConfirmProps{
		Props: widget.Props(props.Props), Parts: widget.Parts(props.Parts), Value: props.Value, Yes: props.Yes,
		No: props.No, OnSubmit: props.OnSubmit,
	}, children...)
}

// PopoverProps configures a [Popover].
type PopoverProps struct {
	Props                     // Props applied to the floating panel.
	Open     state.Prop[bool] // Controls whether the popover is visible.
	Content  element.Node     // Content rendered inside the popover panel.
	Side     style.Side       // Preferred side of the trigger to open on; defaults to the bottom.
	Anchor   style.Rect       // Explicit screen rectangle to anchor beside instead of the trigger.
	NonModal bool             // Keeps focus unchanged and allows pointer events to pass through to elements behind the popover.
}

// Popover renders a floating panel anchored beside trigger. Clicking trigger toggles it; pressing Escape or clicking
// outside closes it.
func Popover(props PopoverProps, trigger element.Node) *element.Element {
	return overlay.Popover(overlay.PopoverProps{
		Props: widget.Props(props.Props), Open: props.Open, Content: props.Content, Side: props.Side,
		Anchor: props.Anchor, NonModal: props.NonModal,
	}, trigger)
}
