package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Ticket demonstrates a bordered box with a centered
// title and inner padding.
func Ticket() element.Node {
	return component.Box(component.Props{
		Width:   style.Full,
		Padding: style.XY(2, 1),
		Border: style.Border{
			Frame:      style.FrameRounded,
			Title:      "Night train",
			TitleAlign: style.Center,
		},
	},
		component.Text("Vienna to Venice", style.Style{
			Attrs: style.Bold,
		}),
		component.Text("21:27, coach 403, berth 6"),
	)
}

// Materials compares the four surface materials.
func Materials() element.Node {
	return component.Col(component.Props{},
		sample("Plain", style.Plain),
		sample("Panel", style.Panel),
		sample("Tint", style.Tint),
		sample("Solid", style.Solid),
	)
}

func sample(name string, m style.Material) element.Node {
	return component.Box(component.Props{
		Padding:  style.XY(2, 0),
		Material: m,
		Tone:     style.Success,
	},
		component.Text(name),
	)
}

const verse = `The first line shows.
So does the second.
The third is the last to fit.
The fourth is below the edge,
and so is the fifth,
and the sixth and last.`

// Offset binds a scrollable box's offset to state so it
// can be displayed and reset.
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
