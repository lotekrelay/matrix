package start

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Stopwatch counts seconds. It stops by itself after ten.
var Stopwatch = component.View(func(c *state.Ctx) element.Node {
	seconds, setSeconds := state.UseState(c, 0)
	running, setRunning := state.UseState(c, false)

	every, limit := time.Duration(0), time.Duration(-1)
	if running {
		every, limit = time.Second, 10*time.Second
	}
	state.UseInterval(c, every, func() {
		setSeconds(seconds + 1)
	})
	state.UseTimeout(c, limit, func() { setRunning(false) })

	label := "Start"
	if running {
		label = "Stop"
	}
	toggle := func(*event.MouseEvent) { setRunning(!running) }
	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: label, OnClick: toggle,
		}),
		component.Text(fmt.Sprintf("%d s", seconds)),
	)
})
