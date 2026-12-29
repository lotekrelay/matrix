package controls

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Tip binds a horizontal Slider with tick marks to a tip calculation.
var Tip = component.View(func(c *state.Ctx) element.Node {
	tip, setTip := state.UseState(c, 10.0)
	const bill = 40.0

	return component.Col(component.Props{Gap: 1},
		component.Slider(component.SliderProps{
			Label: "Tip in percent", ShowValue: true,
			Min: 0, Max: 20, Step: 1, Ticks: 4,
			Value: state.Bind(tip, setTip),
		}),
		component.Text(fmt.Sprintf(
			"$%.2f and a tip of $%.2f", bill, bill*tip/100,
		)),
	)
})

// Equalizer displays three vertical sliders arranged in a row.
func Equalizer() element.Node {
	band := func(label string, gain float64) element.Node {
		return component.Slider(component.SliderProps{
			Label: label, FlexDirection: style.Column,
			Height: 8, Min: -6, Max: 6, Step: 1,
			Ticks: 2, ShowValue: true,
			Value: state.Default(gain),
		})
	}
	return component.Row(component.Props{Gap: 3},
		band("Low", 3), band("Mid", 0), band("High", -2),
	)
}
