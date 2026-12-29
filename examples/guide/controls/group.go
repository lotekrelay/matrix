package controls

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Zoom joins the buttons that change one number, which goes
// from 25 to 200.
var Zoom = component.View(func(c *state.Ctx) element.Node {
	zoom, setZoom := state.UseState(c, 100)
	by := func(n int) func(*event.MouseEvent) {
		return func(*event.MouseEvent) { setZoom(zoom + n) }
	}
	reset := func(*event.MouseEvent) { setZoom(100) }

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.ButtonGroup(component.Props{Label: "Zoom"},
			component.Button(component.ButtonProps{
				Icon: component.IconMinus, Tooltip: "Smaller",
				OnClick: by(-25), Disabled: zoom == 25,
			}),
			component.Button(component.ButtonProps{
				Label: "Fit", OnClick: reset,
			}),
			component.Button(component.ButtonProps{
				Icon: component.IconPlus, Tooltip: "Larger",
				OnClick: by(25), Disabled: zoom == 200,
			}),
		),
		component.Text(strconv.Itoa(zoom)+"%"),
	)
})
