package overlays

import (
	"fmt"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Bin has a toast with a way back. All have the same ID, so
// there is never more than one.
var Bin = component.View(func(c *state.Ctx) element.Node {
	toasts := state.Use(c, component.Toasts)
	thrown := state.UseBinding(c, state.Default(0))
	restore := func(*event.MouseEvent) {
		thrown.Set(0)
		toasts.Dismiss("bin")
	}
	throw := func(*event.MouseEvent) {
		thrown.Set(thrown.Get() + 1)
		toasts.Push(component.Toast{
			Notification: app.Notification{
				ID: "bin", Tone: style.Success,
				Title: fmt.Sprintf("Letters: %d", thrown.Get()+1),
				Body:  "They are in the bin",
			},
			Detail: "The bin is emptied at the end of the week.",
			Action: component.Button(component.ButtonProps{
				Label: "Put them back", Height: 1, OnClick: restore,
			}),
		})
	}

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Throw away", OnClick: throw,
		}),
		component.Text(fmt.Sprintf("%d in the bin", thrown.Get())),
	)
})
