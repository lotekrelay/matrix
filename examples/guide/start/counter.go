package start

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Counter remembers a number.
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
