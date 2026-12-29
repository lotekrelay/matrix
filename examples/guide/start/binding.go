package start

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// VolumeProps are the props of a Volume.
type VolumeProps struct {
	Value state.Prop[float64] // How loud it is, up to 100.
}

// Volume is a control. Its caller has the value if it binds
// one, and otherwise the control keeps it.
var Volume = component.New(renderVolume)

func renderVolume(c *state.Ctx, p VolumeProps) element.Node {
	value := state.UseBinding(c, p.Value)
	silent := value.Map(
		func(v float64) bool { return v == 0 },
		func(on bool) float64 {
			if on {
				return 0
			}
			return 50
		},
	)
	return component.Col(component.Props{Gap: 1},
		component.Slider(component.SliderProps{
			Label: fmt.Sprintf("Volume %.0f", value.Get()),
			Value: value,
		}),
		component.Checkbox(component.ToggleProps{
			Label: "Silent", Value: silent,
		}),
	)
}

// QuietVolume starts at 30 and keeps its own value.
func QuietVolume() element.Node {
	return Volume(VolumeProps{Value: state.Default(30.0)})
}
