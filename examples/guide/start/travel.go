package start

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Travel writes down the way of a click: down through the
// panel to the button, and back up.
var Travel = component.View(func(c *state.Ctx) element.Node {
	stop, setStop := state.UseState(c, false)
	way, note := state.UseReducer(c, addStep, nil)

	down := func(*event.MouseEvent) { note(wayDown) }
	arrive := func(ev *event.MouseEvent) {
		note("the button")
		if stop {
			ev.StopPropagation()
		}
	}
	up := func(*event.MouseEvent) { note("the panel, up") }
	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Stop at the button",
			Value: state.Bind(stop, setStop),
		}),
		component.Box(component.Props{
			Label: "Panel", Material: style.Panel,
			Padding: style.XY(2, 0), AlignItems: style.Start,
			Capture: event.Handlers{OnClick: down},
			OnClick: up,
		},
			component.Button(component.ButtonProps{
				Label: "Click me", OnClick: arrive,
			}),
		),
		component.Text(strings.Join(way, "\n")),
	)
})

const wayDown = "the panel, down"

// addStep returns way with another step. A way starts at the
// first element that the event gets to.
func addStep(way []string, step string) []string {
	if step == wayDown {
		way = nil
	}
	return append(slices.Clip(way), step)
}
