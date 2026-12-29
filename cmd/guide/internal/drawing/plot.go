package drawing

import (
	"fmt"
	"math"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Temperatures plots hourly temperatures for a day, with a NaN gap
// from 10:00 to 12:00.
var Temperatures = component.View(func(c *state.Ctx) element.Node {
	th := state.Use(c, app.Theme)
	hour, setHour := state.UseState(c, 15)
	fill, setFill := state.UseState(c, true)

	said := fmt.Sprintf("%02d:00  no value", hour)
	if v := day[hour]; !math.IsNaN(v) {
		said = fmt.Sprintf("%02d:00  %.0f °C", hour, v)
	}
	var area style.Color
	if fill {
		area = style.Mix(th.BG, th.Warning, 0.3)
	}
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{Gap: 3},
			component.Text(said),
			component.Checkbox(component.ToggleProps{
				Label: "Fill", Value: state.Bind(fill, setFill),
			}),
		),
		component.Plot(component.PlotProps{
			Label: "Temperature", Height: 8,
			Values: day, Tone: style.Warning, Fill: area,
			Selected: state.Bind(hour, setHour),
		}),
	)
})

var gap = math.NaN()

var day = []float64{
	11, 10, 10, 9, 9, 10, 12, 14, 16, 18, gap, gap,
	gap, 24, 25, 26, 25, 24, 22, 19, 17, 15, 13, 12,
}

// Load appends a simulated metric every 250ms and keeps the last 60 samples.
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
