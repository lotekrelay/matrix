package layout

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Arrivals gets another line every second, and keeps the
// latest in view.
var Arrivals = component.View(func(c *state.Ctx) element.Node {
	count, add := state.UseReducer(c,
		func(n, more int) int { return n + more }, 4)
	state.UseInterval(c, time.Second, func() { add(1) })

	lines := make([]element.Node, count)
	for i := range lines {
		lines[i] = component.Text(
			fmt.Sprintf("Parcel %d has arrived", i+1))
	}
	return component.ScrollView(component.ScrollViewProps{
		Label: "Arrivals", Height: 6, FollowEnd: true,
	}, lines...)
})
