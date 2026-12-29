package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Notices share a style, and lay another one over it.
func Notices() element.Node {
	notice := style.Style{
		Padding: style.XY(1, 0), Material: style.Tint,
	}
	good := style.Style{Tone: style.Success}
	bad := style.Style{Tone: style.Danger}
	loud := style.Style{Attrs: style.Bold}

	return component.Col(component.Props{Gap: 1},
		component.Text("The door is closed", notice),
		component.Text("The door is locked", notice, good),
		component.Text("It is open", notice, bad, loud),
	)
}
