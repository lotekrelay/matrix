package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Sides opens a drawer at each side of the terminal.
var Sides = component.View(func(c *state.Ctx) element.Node {
	open, setOpen := state.UseState(c, false)
	side, setSide := state.UseState(c, style.Left)
	from := func(label string, side style.Side) element.Node {
		return component.Button(component.ButtonProps{
			Label: label,
			OnClick: func(*event.MouseEvent) {
				setSide(side)
				setOpen(true)
			},
		})
	}

	return component.Row(component.Props{
		Gap: 1, FlexWrap: style.On,
	},
		from("Left", style.Left),
		from("Right", style.Right),
		from("Top", style.Top),
		from("Bottom", style.Bottom),
		from("Corner", style.Bottom|style.Right),
		component.Dialog(component.DialogProps{
			Title: "A drawer", Side: side,
			Open: state.Bind(open, setOpen),
		}, component.Text("It goes back where it came from.")),
	)
})
