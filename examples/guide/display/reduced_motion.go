package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Still reduces motion for what is inside of a provider.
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
