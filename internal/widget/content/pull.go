package content

import (
	"time"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// pullTime is the auto-scroll interval while dragging a selection past a container edge.
const pullTime = 50 * time.Millisecond

// pull drives edge auto-scrolling while a selection drag is held outside a scroll container,
// since a stationary pointer emits no further move events.
type pull struct {
	to  func(at style.Point) // updates the held pointer position during a drag
	end func()               // stops auto-scrolling on mouse release
}

// usePull manages edge auto-scrolling for the node returned by node (which may be nil).
// After each scroll step, it calls goOn with the current pointer cell.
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
