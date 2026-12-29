package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Letters demonstrates a horizontal SplitPane with
// minimum widths on both panes.
func Letters() element.Node {
	return component.SplitPane(component.SplitPaneProps{
		Label: "List and letter", Height: 7,
		MinFirst: 6, MinSecond: 12,
	},
		component.Col(component.Props{},
			component.Text("Ada", style.Style{
				Attrs: style.Bold,
			}),
			component.Text("Grace"),
			component.Text("Edsger"),
		),
		component.Text("The engine is nearly done. "+
			"Come and see it on Thursday."),
	)
}

// Ratio binds the split ratio to state so it can be
// displayed and reset.
var Ratio = component.View(func(c *state.Ctx) element.Node {
	share, setShare := state.UseState(c, 0.5)
	halve := func(*event.MouseEvent) { setShare(0.5) }

	return component.Col(component.Props{
		AlignItems: style.Start,
	},
		component.SplitPane(component.SplitPaneProps{
			Label: "Two halves",
			Width: style.Full, Height: 5,
			Ratio: state.Bind(share, setShare),
		},
			component.Text(percent(share)),
			component.Text(percent(1-share)),
		),
		component.Button(component.ButtonProps{
			Label: "Halve it", OnClick: halve,
		}),
	)
})

func percent(share float64) string {
	return fmt.Sprintf("%.0f%%", share*100)
}

// Nested places a vertical SplitPane inside the second
// pane of a horizontal one.
func Nested() element.Node {
	return component.SplitPane(component.SplitPaneProps{
		Label: "Left and right", Height: 9,
		Ratio: state.Default(0.4),
	},
		component.Text("Left"),
		component.SplitPane(component.SplitPaneProps{
			Label:         "Above and below",
			FlexDirection: style.Column,
		},
			component.Text("Above"),
			component.Text("Below"),
		),
	)
}

// panel wraps content in a titled surface box.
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

// Panels uses a plain divider and collapses the second
// pane without losing state in the first.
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
