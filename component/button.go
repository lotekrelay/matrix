package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// ButtonProps are the props of a [Button].
type ButtonProps struct {
	Props
	Icon    Icon         // Icon before the label.
	Command *Command     // Command to run. The button has its label, its icon and its Disabled unless it sets its own. For its keys to work there is [UseCommands].
	Action  state.Action // Runs when the button is pressed. Until it has ended the button is busy, and cannot be pressed again.
	Submit  bool         // Submits the [Form] around it, with the Action in place of that of the form if there is one.
}

// Button is something to press. OnClick is called for Enter and Space as well. Its Material sets how much it stands out:
// [style.Solid] for the main action, [style.Tint] for others, and [style.Plain] for one that looks like text. A Height
// of 1 makes it a single row.
func Button(props ButtonProps, children ...element.Node) *element.Element {
	return widget.Button(widget.ButtonProps{
		Props: widget.Props(props.Props), Icon: widget.Icon(props.Icon), Action: props.Action, Submit: props.Submit,
		Command: widget.CommandOf(props.Command, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	}, children...)
}

// ButtonGroup joins buttons into a bar along its FlexDirection.
func ButtonGroup(props Props, children ...element.Node) *element.Element {
	return widget.ButtonGroup(widget.Props(props), children...)
}
