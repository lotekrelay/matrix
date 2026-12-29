package content

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// request is a line as a server prints it, with the escape
// sequences for its colors.
func request(n int) string {
	status := "\x1b[32m200\x1b[0m"
	if n%5 == 4 {
		status = "\x1b[1;31m500\x1b[0m"
	}
	return fmt.Sprintf("%s GET /items/%d", status, n)
}

// Log grows by a line at a time and keeps the last 200.
var Log = component.View(func(c *state.Ctx) element.Node {
	lines, setLines := state.UseState(c, []string{request(0)})
	next, setNext := state.UseState(c, 1)
	paused, setPaused := state.UseState(c, false)

	every := 400 * time.Millisecond
	label := "Pause"
	if paused {
		every, label = 0, "Go on"
	}
	state.UseInterval(c, every, func() {
		all := append(lines[:len(lines):len(lines)], request(next))
		setLines(all[max(len(all)-200, 0):])
		setNext(next + 1)
	})
	toggle := func(*event.MouseEvent) { setPaused(!paused) }

	return component.Col(component.Props{Gap: 1},
		component.Stream(component.StreamProps{
			Label: "Requests", Content: lines, ANSI: true,
			Height: 7,
		}),
		component.Button(component.ButtonProps{
			Label: label, OnClick: toggle,
			AlignSelf: style.Start,
		}),
	)
})
