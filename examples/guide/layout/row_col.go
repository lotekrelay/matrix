package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

var places = []struct {
	name  string
	align style.Align
}{
	{"Start", style.Start},
	{"Center", style.Center},
	{"End", style.End},
	{"SpaceBetween", style.SpaceBetween},
	{"SpaceEvenly", style.SpaceEvenly},
}

// Alignment moves three children along a row.
var Alignment = component.View(func(c *state.Ctx) element.Node {
	at, setAt := state.UseState(c, 0)
	next := func(*event.MouseEvent) {
		setAt((at + 1) % len(places))
	}

	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Row(component.Props{
			Width:          style.Full,
			Gap:            1,
			JustifyContent: places[at].align,
			Material:       style.Panel,
		},
			letter("A"), letter("B"), letter("C"),
		),
		component.Text("JustifyContent: "+places[at].name),
		component.Button(component.ButtonProps{
			Label: "Next", OnClick: next,
		}),
	)
})

func letter(l string) element.Node {
	return component.Badge(component.BadgeProps{Label: l})
}
