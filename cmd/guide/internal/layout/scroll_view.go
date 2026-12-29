package layout

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Stations demonstrates vertical and horizontal scrolling
// inside a fixed-height ScrollView.
func Stations() element.Node {
	stops := make([]element.Node, 0, 31)
	for i := range 30 {
		stops = append(stops,
			component.Text(fmt.Sprintf("Station %d", i+1)))
	}
	stops = append(stops, component.Text(
		"Terminus. The train ends here. All change, please.",
		style.Style{TextWrap: style.WrapNone},
	))
	return component.ScrollView(component.ScrollViewProps{
		Label: "Stations", Height: 6,
	}, stops...)
}

// Arrivals appends a line each second and stays pinned to
// the bottom with FollowEnd.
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

// Floors binds the scroll offset and uses a ref to scroll
// floor 9 into view.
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
