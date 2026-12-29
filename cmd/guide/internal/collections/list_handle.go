package collections

import (
	"fmt"
	"strconv"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Pages demonstrates programmatic scrolling via a
// ListHandle ref.
var Pages = component.View(func(c *state.Ctx) element.Node {
	list := state.UseRef(c, component.ListHandle{})
	pages := state.UseMemo(c, func() []int {
		return make([]int, 1000)
	}, state.OnMount)
	jump := func(label, key string, to style.Align) element.Node {
		return component.Button(component.ButtonProps{
			Label: label,
			OnClick: func(*event.MouseEvent) {
				list.Current.ScrollToItem(key, to)
			},
		})
	}

	return component.Col(component.Props{
		Gap: 1, Height: style.Full,
	},
		component.Row(component.Props{
			Gap: 1, FlexShrink: style.Off,
		},
			jump("First", "0", style.Start),
			jump("500", "499", style.Center),
			jump("Last", "999", style.End),
		),
		component.List(component.ListProps[int]{
			Label: "Pages", MinHeight: 3, Ref: list, Items: pages,
			Render: func(e component.Entry[int]) element.Node {
				return component.Text(
					"Page " + strconv.Itoa(e.Index+1))
			},
		}),
	)
})

// Feed loads 50 additional items asynchronously whenever
// the visible range reaches the end.
var Feed = component.View(func(c *state.Ctx) element.Node {
	count, setCount := state.UseState(c, 50)
	loading, setLoading := state.UseState(c, false)
	wait := time.Duration(-1) // Negative duration disables the timeout.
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
