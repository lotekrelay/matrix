package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// panel returns a filled box with a title above what is in it.
func panel(title string, content element.Node) element.Node {
	return component.Col(component.Props{
		Height: style.Full, Padding: style.XY(1, 0),
		Material: style.Panel,
		Border:   style.Border{Frame: style.FramePad},
	},
		component.Text(title, style.Style{Attrs: style.Bold}),
		content,
	)
}

// Panels has two panels with a gap between them, and no
// line. The notes come and go, and the draft stays as it is.
var Panels = component.View(func(c *state.Ctx) element.Node {
	shown, show := state.UseState(c, true)

	var notes element.Node
	if shown {
		notes = panel("Notes",
			component.Text("Ada likes it short."))
	}
	return component.Col(component.Props{Gap: 1},
		component.SplitPane(component.SplitPaneProps{
			Label: "Draft and notes", Height: 5,
			Material: style.Plain,
			MinFirst: 12, MinSecond: 10,
		},
			panel("Draft",
				component.Input(component.InputProps{
					Label: "Greeting", Placeholder: "Dear Ada",
					Material: style.Plain,
				}),
			),
			notes,
		),
		component.Checkbox(component.ToggleProps{
			Label: "Notes", Value: state.Bind(shown, show),
		}),
	)
})
