package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// doorStyle is how a door looks, whatever happens to it.
var doorStyle = style.Style{
	Width: style.Full, Padding: style.XY(2, 0),
	Material: style.Panel,
	When: style.When{
		style.Hovered: {Material: style.Tint},
		style.FocusVisible: {
			Material: style.Tint, Tone: style.Primary,
		},
		style.Pressed: {
			Material: style.Solid, Tone: style.Primary,
		},
		style.Disabled: {Elevation: -3},
	},
}

// Doors react to the mouse and the focus without rendering.
func Doors() element.Node {
	return component.Col(component.Props{Gap: 1},
		component.Box(component.Props{
			Label: "Left door", Focusable: true, Style: doorStyle,
		}, component.Text("Left door")),
		component.Box(component.Props{
			Label: "Right door", Focusable: true, Style: doorStyle,
		}, component.Text("Right door")),
		component.Box(component.Props{
			Label: "Locked door", Focusable: true, Disabled: true,
			Style: doorStyle,
		}, component.Text("Locked door")),
	)
}
