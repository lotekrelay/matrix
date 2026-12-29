package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Draft has buttons that stand out more or less.
var Draft = component.View(func(c *state.Ctx) element.Node {
	last, setLast := state.UseState(c, "nothing yet")
	press := func(what string) func(*event.MouseEvent) {
		return func(*event.MouseEvent) { setLast(what) }
	}
	row := component.Props{
		Gap: 1, FlexWrap: style.On, AlignItems: style.Center,
	}

	return component.Col(component.Props{Gap: 1},
		component.Row(row,
			component.Button(component.ButtonProps{
				Label: "Publish", Material: style.Solid,
				OnClick: press("Publish"),
			}),
			component.Button(component.ButtonProps{
				Label: "Preview", OnClick: press("Preview"),
			}),
			component.Button(component.ButtonProps{
				Label: "Skip", Material: style.Plain,
				OnClick: press("Skip"),
			}),
		),
		component.Row(row,
			component.Button(component.ButtonProps{
				Label: "Delete", Icon: component.IconClose,
				Tone: style.Danger, OnClick: press("Delete"),
			}),
			component.Button(component.ButtonProps{
				Label: "Undo", Disabled: true,
			}),
			component.Button(component.ButtonProps{
				Label: "One row", Height: 1,
				OnClick: press("One row"),
			}),
		),
		component.Text("Pressed: "+last),
	)
})
