package overlays

import (
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

var rooms = strings.Fields("Attic Bath Cellar Garden Hall " +
	"Kitchen Library Pantry Study")

// Rooms picks one from a drawer that is as wide as it says.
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
