package collections

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Ship is a type that knows nothing of the inspector.
type Ship struct {
	Name     string
	Launched time.Time
	Crew     []Sailor
	Cargo    map[string]int
	Sister   *Ship
	depth    float64
}

// Sailor is part of a crew.
type Sailor struct {
	Name string
	Rank string
}

// Ships are two that point to each other.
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
