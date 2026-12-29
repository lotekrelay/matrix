package overlays

import (
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Sides renders buttons that open a drawer from each
// terminal edge or corner.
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

var rooms = strings.Fields("Attic Bath Cellar Garden Hall " +
	"Kitchen Library Pantry Study")

// Rooms renders a fixed-width navigation drawer containing
// a selectable room list.
var Rooms = component.View(func(c *state.Ctx) element.Node {
	room, setRoom := state.UseState(c, "Hall")
	open, setOpen := state.UseState(c, false)
	show := func(*event.MouseEvent) { setOpen(true) }

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Rooms", OnClick: show,
		}),
		component.Text("You are in the "+room),
		component.Dialog(component.DialogProps{
			Title: "Rooms", Side: style.Left, Width: 26,
			Open: state.Bind(open, setOpen),
		},
			component.List(component.ListProps[string]{
				Label: "Rooms", Items: rooms,
				ItemKey:  func(room string) string { return room },
				Selected: state.Bind(room, setRoom),
				OnActivate: func(component.Entry[string]) {
					setOpen(false)
				},
			}),
		),
	)
})
