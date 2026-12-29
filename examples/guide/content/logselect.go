package content

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// LogSearch searches a log and tells which lines of it are
// selected.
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
