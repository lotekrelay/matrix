package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Floors brings the ninth floor into view. The offset is
// bound, so it can tell which floor is on top.
var Floors = component.View(func(c *state.Ctx) element.Node {
	at := state.UseBinding(c, state.Default(style.Point{}))
	ninth := state.UseRef[*element.Host](c, nil)
	find := func(*event.MouseEvent) {
		ninth.Current.ScrollIntoView(style.Center)
	}

	floors := make([]element.Node, 20)
	for i := range floors {
		p := component.Props{}
		if i == 8 {
			p.Ref, p.Material = ninth, style.Tint
		}
		floors[i] = component.Box(p,
			component.Text(fmt.Sprintf("Floor %d", i+1)))
	}
	return component.Col(component.Props{Gap: 1},
		component.ScrollView(component.ScrollViewProps{
			Label: "Floors", Height: 5, Scroll: at,
		}, floors...),
		component.Row(component.Props{
			Gap: 2, AlignItems: style.Center,
		},
			component.Button(component.ButtonProps{
				Label: "Find 9", OnClick: find,
			}),
			component.Text(
				fmt.Sprintf("Top: %d", at.Get().Y+1)),
		),
	)
})
