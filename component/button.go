package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// ButtonProps configures a [Button].
type ButtonProps struct {
	Props
	Icon    Icon         // Icon displayed before the label.
	Command *Command     // Command invoked on press; supplies default Label, Icon, and Disabled values. Register shortcuts separately with [UseCommands].
	Action  state.Action // Action run on press; marks the button busy and ignores further presses until it completes.
	Submit  bool         // Submits the enclosing [Form], using Action in place of the form's own action if set.
}

// Button renders an interactive button that invokes OnClick on click, Enter, or Space. Material controls its visual
// emphasis: [style.Solid] for primary actions, [style.Tint] for secondary actions, and [style.Plain] for text-style
// buttons. Set Height to 1 for a single-row button.
func Button(props ButtonProps, children ...element.Node) *element.Element {
	return widget.Button(widget.ButtonProps{
		Props: widget.Props(props.Props), Icon: widget.Icon(props.Icon), Action: props.Action, Submit: props.Submit,
		Command: widget.CommandOf(props.Command, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	}, children...)
}

// ButtonGroup joins child buttons into a contiguous bar along FlexDirection.
func ButtonGroup(props Props, children ...element.Node) *element.Element {
	return widget.ButtonGroup(widget.Props(props), children...)
}
