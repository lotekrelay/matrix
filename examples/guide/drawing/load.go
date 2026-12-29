package drawing

import (
	"math"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Load grows by a value at a time and keeps the last 60.
var Load = component.View(func(c *state.Ctx) element.Node {
	running, setRunning := state.UseState(c, true)
	count, setCount := state.UseState(c, 30)

	var every time.Duration // Zero stops the timer.
	if running {
		every = 250 * time.Millisecond
	}
	state.UseInterval(c, every, func() { setCount(count + 1) })

	var values []float64
	for i := max(count-60, 0); i < count; i++ {
		x := float64(i)
		values = append(values,
			50+30*math.Sin(x/6)+10*math.Sin(x*1.7))
	}
	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Running", Value: state.Bind(running, setRunning),
		}),
		component.Plot(component.PlotProps{
			Label: "Load", Height: 8, Values: values,
		}),
	)
})
