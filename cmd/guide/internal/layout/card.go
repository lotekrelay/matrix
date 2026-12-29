package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Invitation demonstrates a card with all standard slots.
var Invitation = component.View(func(c *state.Ctx) element.Node {
	answer, setAnswer := state.UseState(c, "No answer yet")
	accept := func(*event.MouseEvent) {
		setAnswer("Accepted")
	}

	return component.Card(component.CardProps{
		Title:    "Dinner",
		Subtitle: "Friday at eight",
		Footer:   component.Text(answer),
		Actions: component.Button(component.ButtonProps{
			Label: "Accept", OnClick: accept,
			Material: style.Solid, Tone: style.Primary,
		}),
	},
		component.Text("There will be soup."),
	)
})

// Looks compares flat, raised, tinted, and solid cards.
func Looks() element.Node {
	return component.Grid(component.Props{
		GridTemplateColumns: []style.Dimension{
			style.AutoFit(style.MinMax(16, style.Fr(1))),
		},
		ColumnGap: 1,
	},
		card("Flat", style.Surface{
			Elevation: style.Flat,
		}),
		card("Raised", style.Surface{
			Elevation: style.MaxElevation,
		}),
		card("Tint", style.Surface{
			Material: style.Tint, Tone: style.Success,
		}),
		card("Solid", style.Surface{
			Material: style.Solid, Tone: style.Danger,
		}),
	)
}

func card(name string, look style.Surface) element.Node {
	return component.Card(component.CardProps{
		Title: name, Subtitle: "A subtitle",
		Surface: look, Padding: style.XY(1, 0),
	})
}

// Tip demonstrates a dismissible card with a custom
// header.
var Tip = component.View(func(c *state.Ctx) element.Node {
	open, setOpen := state.UseState(c, true)
	show := func(*event.MouseEvent) { setOpen(true) }

	if !open {
		return component.Button(component.ButtonProps{
			Label: "Show the tip", OnClick: show,
			AlignSelf: style.Start,
		})
	}
	return component.Card(component.CardProps{
		Header: component.Row(component.Props{Gap: 1},
			component.Badge(component.BadgeProps{
				Label: "Tip", Tone: style.Warning,
			}),
			component.Text("Watering"),
		),
		OnClose: func() { setOpen(false) },
	},
		component.Text("Water plants in the evening."),
	)
})
