package controls

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Months has a search field above its options.
var Months = component.View(func(c *state.Ctx) element.Node {
	options := make([]component.Choice[time.Month], 12)
	for i := range options {
		month := time.Month(i + 1)
		options[i] = component.Choice[time.Month]{
			Label: month.String(), Value: month,
		}
	}

	return component.MultiSelect(
		component.MultiSelectProps[time.Month]{
			Label: "Months", Options: options,
			Filter: component.Filter{Show: true},
			Value:  state.Default([]time.Month{time.May}),
		},
	)
})
