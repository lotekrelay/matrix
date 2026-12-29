package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Hints attaches tooltips to focusable controls and a
// non-focusable row.
func Hints() element.Node {
	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Button(component.ButtonProps{
			Label: "Print", Tooltip: "Two pages, on both sides",
		}),
		component.Input(component.InputProps{
			Label: "Code", Width: 16,
			Tooltip: "It is on the back of the card",
		}),
		component.Row(component.Props{
			Gap: 1, Tooltip: "Nobody has it at the moment",
		},
			component.Badge(component.BadgeProps{
				Label: "Free", Tone: style.Success,
			}),
			component.Text("Meeting room"),
		),
	)
}
