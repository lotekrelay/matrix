package display

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Spinners have a label, and frames of the library or of
// their own.
func Spinners() element.Node {
	return component.Col(component.Props{},
		component.Spinner(component.SpinnerProps{
			Label: "Loading",
		}),
		component.Spinner(component.SpinnerProps{
			Label:  "Reading",
			Frames: component.SpinnerLine,
		}),
		component.Spinner(component.SpinnerProps{
			Label: "Sending", Tone: style.Success,
			Frames: component.SpinnerPoints,
		}),
		component.Spinner(component.SpinnerProps{
			Label: "Growing",
			Frames: component.SpinnerFrames{
				Glyphs: []string{"▁", "▃", "▅", "▇", "▅"},
				Every:  150 * time.Millisecond,
			},
		}),
	)
}
