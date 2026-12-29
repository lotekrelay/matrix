package overlays

import (
	"fmt"
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Tones renders buttons that push a toast for each tone.
var Tones = component.View(func(c *state.Ctx) element.Node {
	toasts := state.Use(c, component.Toasts)
	push := func(label, body string, tone style.Tone) element.Node {
		return component.Button(component.ButtonProps{
			Label: label, Tone: tone,
			OnClick: func(*event.MouseEvent) {
				toasts.Push(component.Toast{
					Notification: app.Notification{
						Title: label, Body: body, Tone: tone,
					},
				})
			},
		})
	}

	return component.Row(component.Props{
		Gap: 1, FlexWrap: style.On,
	},
		push("Note", "The kettle is on", style.Primary),
		push("Done", "The bread is baked", style.Success),
		push("Careful", "The plate is hot", style.Warning),
		push("Trouble", "The milk is sour", style.Danger),
	)
})

// Bin pushes a single replaceable toast (by fixed ID) with
// an undo Action and Detail text.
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

// Bell demonstrates ToastTrigger and subscribing to toast
// History.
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
