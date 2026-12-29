package display

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Spinners demonstrates built-in and custom spinner
// frame sets.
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

// Waves demonstrates LoadingMatrix placeholders.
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

// Still toggles reduced motion for loading indicators
// inside a ThemeProvider.
var Still = component.View(func(c *state.Ctx) element.Node {
	still, setStill := state.UseState(c, false)
	seed := style.Seed{Motion: style.MotionFull}
	if still {
		seed.Motion = style.MotionReduced
	}

	return component.Col(component.Props{Gap: 1},
		component.Switch(component.ToggleProps{
			Label: "Reduced motion",
			Value: state.Bind(still, setStill),
		}),
		component.ThemeProvider(component.ThemeProviderProps{
			Seed: state.Bind(seed, nil), Gap: 1,
		},
			component.Spinner(component.SpinnerProps{
				Label: "Loading",
			}),
			component.Progress(component.ProgressProps{
				Label: "Search", Indeterminate: true,
			}),
			component.LoadingMatrix(component.LoadingMatrixProps{
				AlignSelf: style.Start,
			}),
		),
	)
})
