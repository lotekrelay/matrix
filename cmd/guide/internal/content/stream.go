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

// request formats a simulated server log line with ANSI color codes.
func request(n int) string {
	status := "\x1b[32m200\x1b[0m"
	if n%5 == 4 {
		status = "\x1b[1;31m500\x1b[0m"
	}
	return fmt.Sprintf("%s GET /items/%d", status, n)
}

// Log appends simulated request lines over time and retains the last 200.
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

// LogSearch renders a searchable log stream and reports the selected line range.
var LogSearch = component.View(func(c *state.Ctx) element.Node {
	lines, setLines := state.UseState(c, component.LineRange{})

	said := "No lines selected"
	if n := lines.End - lines.Start; n > 0 {
		said = fmt.Sprintf("Selected %d from line %d",
			n, lines.Start+1)
	}
	return component.Col(component.Props{Gap: 1},
		component.Stream(component.StreamProps{
			Label: "Boot", Content: boot, Height: 7,
			LineNumbers: true,
			Search:      component.Filter{Show: true},
			Selected:    state.Bind(lines, setLines),
		}),
		component.Text(said),
	)
})

var boot = []string{
	"starting oven 2.1", "reading config",
	"warning: no cache dir", "listening on :8080",
	"worker 1 ready", "worker 2 ready",
	"warning: clock is off by 2s", "worker 3 ready",
	"all workers ready", "serving",
}
