package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Lamp is the state of the component below.
type Lamp struct {
	On    bool
	Level float64
	Name  string
}

// Lamps shows its state as it is, next to what changes it.
var Lamps = component.View(func(c *state.Ctx) element.Node {
	lamp := state.UseBinding(c, state.Default(Lamp{
		Level: 40, Name: "Desk",
	}))

	return component.Col(component.Props{Gap: 1},
		component.Switch(component.ToggleProps{
			Label: "On",
			Value: lamp.Field(func(l *Lamp) *bool { return &l.On }),
		}),
		component.Slider(component.SliderProps{
			Label: "Level",
			Value: lamp.Field(func(l *Lamp) *float64 {
				return &l.Level
			}),
		}),
		component.Inspector(component.InspectorProps{
			Label: "lamp", Value: lamp.Get(), MinHeight: 4,
			FlexShrink: style.Off,
		}),
	)
})
