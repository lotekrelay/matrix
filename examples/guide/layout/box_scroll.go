package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

const verse = `The first line shows.
So does the second.
The third is the last to fit.
The fourth is below the edge,
and so is the fifth,
and the sixth and last.`

// Offset knows how far the box is scrolled. The wheel
// changes that, and so does the button.
var Offset = component.View(func(c *state.Ctx) element.Node {
	at, setAt := state.UseState(c, style.Point{})
	top := func(*event.MouseEvent) { setAt(style.Point{}) }

	return component.Col(component.Props{Gap: 1},
		component.Box(component.Props{
			Height:   3,
			Overflow: style.OverflowScroll,
			Scroll:   state.Bind(at, setAt),
		},
			component.Text(verse),
		),
		component.Row(component.Props{
			Gap: 2, AlignItems: style.Center,
		},
			component.Button(component.ButtonProps{
				Label: "To the top", OnClick: top,
			}),
			component.Text(fmt.Sprintf("%d down", at.Y)),
		),
	)
})
