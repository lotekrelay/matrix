package overlays

import (
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Bell has a button for the list of all toasts there were.
var Bell = component.View(func(c *state.Ctx) element.Node {
	toasts := state.Use(c, component.Toasts)
	past := len(state.Use(c, toasts.History()))
	ring := func(*event.MouseEvent) {
		toasts.Push(component.Toast{
			Notification: app.Notification{Title: "Ding"},
		})
	}

	return component.Row(component.Props{
		Gap: 1, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Ring", OnClick: ring,
		}),
		component.ToastTrigger(component.ButtonProps{
			Tooltip: "All toasts",
		}),
		component.Text(strconv.Itoa(past)+" on the list"),
	)
})
