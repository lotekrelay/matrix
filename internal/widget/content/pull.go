package content

import (
	"time"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// pullTime is the time between two steps of a selection that is held past an edge.
const pullTime = 50 * time.Millisecond

// pull has a selection go on while the mouse holds it past the edge of what scrolls. A mouse that rests there is not
// heard of.
type pull struct {
	to  func(at style.Point) // The mouse has moved to a cell of the screen with the selection held.
	end func()               // It has let go.
}

// usePull returns the pull for a selection in what the function node returns, which may be nil. After each step it
// calls goOn with the cell that the mouse is on.
func usePull(c *state.Ctx, node func() *dom.Node, goOn func(at style.Point)) pull {
	pulling, setPulling := state.UseState(c, false)
	held := state.UseRef(c, style.Point{})
	root, urgently := runtime.Of(c), widget.Urgently(c)
	toward := func(dry bool) bool {
		n := node()
		return n != nil && root.Events().ScrollToward(n, held.Current, dry)
	}
	every := time.Duration(0)
	if pulling {
		every = pullTime
	}
	state.UseInterval(c, every, func() {
		urgently(func() { toward(false) })
		urgently(func() {
			setPulling(toward(true))
			goOn(held.Current)
		})
	})
	return pull{
		to: func(at style.Point) {
			held.Current = at
			setPulling(toward(true))
		},
		end: func() { setPulling(false) },
	}
}
