package drawing

import (
	"fmt"
	"math"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Temperatures shows a day by the hour. The sensor was off
// from ten to twelve.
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
