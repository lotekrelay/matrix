package display

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Tea takes ten seconds, and then it is ready.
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
