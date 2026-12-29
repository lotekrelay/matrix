package collections

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Arrivals gets a line every second, and stays at the end.
var Arrivals = component.View(func(c *state.Ctx) element.Node {
	on, setOn := state.UseState(c, true)
	lines := state.UseBinding(c, state.Default([]string{
		"Train 1 has arrived", "Train 2 has arrived",
	}))
	every := time.Duration(0) // Zero stops it.
	if on {
		every = time.Second
	}
	state.UseInterval(c, every, func() {
		lines.Update(func(all []string) []string {
			next := len(all) + 1
			return append(all[:len(all):len(all)],
				fmt.Sprintf("Train %d has arrived", next))
		})
	})

	return component.Col(component.Props{
		Gap: 1, Height: style.Full,
	},
		component.Switch(component.ToggleProps{
			Label: "Trains run", FlexShrink: style.Off,
			Value: state.Bind(on, setOn),
		}),
		component.List(component.ListProps[string]{
			Label: "Arrivals", MinHeight: 3,
			Items: lines.Get(), FollowEnd: true,
		}),
	)
})
