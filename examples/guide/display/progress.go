package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Bars are the forms that progress can take.
func Bars() element.Node {
	return component.Col(component.Props{Gap: 1},
		component.Progress(component.ProgressProps{
			Label: "Pages", Value: 3, Max: 8,
		}),
		component.Progress(component.ProgressProps{
			Label: "Film", Value: 0.3, Buffer: 0.6,
		}),
		component.Progress(component.ProgressProps{
			Label: "Disk", Value: 0.92, ShowPercent: true,
			Tone: style.Danger,
		}),
		component.Progress(component.ProgressProps{
			Label: "Search", Indeterminate: true,
		}),
	)
}
