package collections

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Pages is a list that buttons scroll.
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
