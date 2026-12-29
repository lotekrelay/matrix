package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Unread counts messages, but shows no more than 99.
var Unread = component.View(func(c *state.Ctx) element.Node {
	count, setCount := state.UseState(c, 98)
	add := func(*event.MouseEvent) { setCount(count + 1) }

	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Row(component.Props{Gap: 1},
			component.Text("Inbox"),
			component.Badge(component.BadgeProps{
				Count: count, Max: 99, Tone: style.Primary,
			}),
		),
		component.Button(component.ButtonProps{
			Label: "Send one", OnClick: add,
		}),
	)
})
