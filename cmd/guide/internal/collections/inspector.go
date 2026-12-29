package collections

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Ship is a sample struct inspected via reflection,
// including an unexported field and a pointer cycle.
type Ship struct {
	Name     string
	Launched time.Time
	Crew     []Sailor
	Cargo    map[string]int
	Sister   *Ship
	depth    float64
}

// Sailor represents a crew member on a Ship.
type Sailor struct {
	Name string
	Rank string
}

// Ships renders an inspector over two Ship structs that
// reference each other.
func Ships() element.Node {
	beagle := &Ship{
		Name:     "Beagle",
		Launched: time.Date(1820, 5, 11, 0, 0, 0, 0, time.UTC),
		Crew: []Sailor{
			{"FitzRoy", "Captain"}, {"Wickham", "Lieutenant"},
		},
		Cargo: map[string]int{"barrels": 40, "chronometers": 22},
		depth: 3.8,
	}
	beagle.Sister = &Ship{Name: "Barracouta", Sister: beagle}

	return component.Inspector(component.InspectorProps{
		Label: "ship", Value: beagle,
	})
}

// Lamp holds the live state displayed by Lamps.
type Lamp struct {
	On    bool
	Level float64
	Name  string
}

// Lamps renders controls bound to a Lamp value alongside
// a live Inspector.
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
