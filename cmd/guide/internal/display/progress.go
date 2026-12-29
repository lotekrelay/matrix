package display

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Bars demonstrates determinate, buffered, percentage,
// and indeterminate progress bars.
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

// Tea drives a progress bar with a 10-second timer.
var Tea = component.View(func(c *state.Ctx) element.Node {
	const limit = 10 * time.Second
	timer := state.UseTimer(c, state.TimerOptions{
		Running: true, Limit: limit,
	})
	again := func(*event.MouseEvent) { timer.Reset() }

	label, tone := "Brewing", style.Primary
	if timer.Done {
		label, tone = "Ready", style.Success
	}
	return component.Col(component.Props{Gap: 1},
		component.Progress(component.ProgressProps{
			Label: label, Tone: tone, ShowPercent: true,
			Value: timer.Elapsed.Seconds(),
			Max:   limit.Seconds(),
		}),
		component.Button(component.ButtonProps{
			Label: "Another cup", OnClick: again,
			AlignSelf: style.Start,
		}),
	)
})
