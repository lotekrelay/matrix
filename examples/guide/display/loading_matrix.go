package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Waves fill a space that is empty until something comes.
func Waves() element.Node {
	return component.Row(component.Props{
		Gap: 4, AlignItems: style.End,
	},
		component.LoadingMatrix(component.LoadingMatrixProps{
			Label: "Map",
		}),
		component.LoadingMatrix(component.LoadingMatrixProps{
			Label: "Terrain", Size: 5,
			Tone: style.Secondary,
		}),
	)
}
