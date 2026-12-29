package overlays

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Tones pushes a toast of each tone.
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
