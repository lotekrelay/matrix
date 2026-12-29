package collections

import (
	"fmt"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Part is of a machine, and has parts itself.
type Part struct {
	Name  string
	Count int
	Parts []Part
}

var bicycle = Part{"Bicycle", 1, []Part{
	{"Frame", 1, nil},
	{"Wheel", 2, []Part{
		{"Rim", 1, nil}, {"Spoke", 32, nil}, {"Hub", 1, nil},
	}},
	{"Drive", 1, []Part{
		{"Crank", 2, nil}, {"Chain", 1, nil},
	}},
}}

// Bicycle has icons of its own, and draws its items.
var Bicycle = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	name := func(p Part) string { return p.Name }

	line := func(e component.Entry[Part]) element.Node {
		var title style.Style
		if e.Depth == 0 {
			title.Attrs = style.Bold
		}
		return component.Row(component.Props{Gap: 1},
			component.Text(e.Item.Name, title),
			component.Text(fmt.Sprintf("×%d", e.Item.Count),
				style.Style{FG: theme.FGSecondary}),
		)
	}
	return component.Tree(component.TreeProps[Part]{
		Label: "Parts", Height: style.Full,
		Items: []Part{bicycle}, ItemKey: name, ItemText: name,
		Children:   func(p Part) []Part { return p.Parts },
		Expanded:   state.Default([]string{"Bicycle", "Wheel"}),
		OpenIcon:   component.IconMinus,
		ClosedIcon: component.IconPlus,
		Render:     line,
	})
})
