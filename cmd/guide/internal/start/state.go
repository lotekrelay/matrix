package start

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Counter demonstrates local component state with [state.UseState].
var Counter = component.View(func(c *state.Ctx) element.Node {
	count, setCount := state.UseState(c, 0)
	add := func(*event.MouseEvent) { setCount(count + 1) }
	reset := func(*event.MouseEvent) { setCount(0) }

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Add one", OnClick: add,
		}),
		component.Button(component.ButtonProps{
			Label: "Set to zero", OnClick: reset,
		}),
		component.Text(strconv.Itoa(count)),
	)
})

// Greeter owns the input's text state with [state.Bind] so it can transform and display it.
var Greeter = component.View(func(c *state.Ctx) element.Node {
	name, setName := state.UseState(c, "Ada")

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Name", Value: state.Bind(name, setName),
		}),
		component.Text("HELLO "+strings.ToUpper(name)),
	)
})

// VolumeProps configures a [Volume] control.
type VolumeProps struct {
	Value state.Prop[float64] // Volume level from 0 to 100.
}

// Volume renders a slider and mute checkbox that work as either
// a controlled or uncontrolled input via [state.UseBinding].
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

// QuietVolume renders an uncontrolled [Volume] initialized to 30.
func QuietVolume() element.Node {
	return Volume(VolumeProps{Value: state.Default(30.0)})
}
