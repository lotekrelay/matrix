package collections

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Feed has fifty items at first. Whenever the last one is
// drawn it gets fifty more, which take a while.
var Feed = component.View(func(c *state.Ctx) element.Node {
	count, setCount := state.UseState(c, 50)
	loading, setLoading := state.UseState(c, false)
	wait := time.Duration(-1) // A negative time stops it.
	if loading {
		wait = 800 * time.Millisecond
	}
	state.UseTimeout(c, wait, func() {
		setCount(count + 50)
		setLoading(false)
	})
	reach := func(_, end int) {
		if end == count {
			setLoading(true)
		}
	}

	return component.List(component.ListProps[int]{
		Label: "Feed", Height: style.Full,
		Items:   make([]int, count),
		Filter:  component.Filter{Loading: loading},
		OnRange: reach,
		Render: func(e component.Entry[int]) element.Node {
			return component.Text(
				fmt.Sprintf("Post %d of %d", e.Index+1, count))
		},
	})
})
