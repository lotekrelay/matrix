package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Equalizer has a slider for each band, upright.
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
