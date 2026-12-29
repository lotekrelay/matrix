package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Labels demonstrates badges for each semantic tone and
// solid material.
func Labels() element.Node {
	badge := func(l string, tone style.Tone) element.Node {
		return component.Badge(component.BadgeProps{
			Label: l, Tone: tone,
		})
	}
	return component.Row(component.Props{
		FlexWrap: style.On, Gap: 1,
	},
		badge("Draft", style.Neutral),
		badge("New", style.Primary),
		badge("Beta", style.Secondary),
		badge("Passed", style.Success),
		badge("Slow", style.Warning),
		badge("Failed", style.Danger),
		component.Badge(component.BadgeProps{
			Label: "Done", Icon: component.IconCheck,
			Tone: style.Success, Material: style.Solid,
		}),
	)
}

// Unread demonstrates a numeric count badge capped at Max.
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
