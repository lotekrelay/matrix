package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Planet is an item. Items can be of any type.
type Planet struct {
	Name  string
	Moons string
}

var planets = []Planet{
	{"Mercury", "no moon"}, {"Venus", "no moon"},
	{"Earth", "one moon"}, {"Mars", "two moons"},
	{"Jupiter", "many moons"}, {"Saturn", "many moons"},
	{"Uranus", "many moons"}, {"Neptune", "many moons"},
}

// Planets has the key of the item that is selected.
var Planets = component.View(func(c *state.Ctx) element.Node {
	selected, choose := state.UseState(c, "Earth")
	said, say := state.UseState(c, "Pick a planet")
	name := func(p Planet) string { return p.Name }
	home := func(*event.MouseEvent) { choose("Earth") }

	return component.Col(component.Props{
		Gap: 1, Height: style.Full,
	},
		component.List(component.ListProps[Planet]{
			Label: "Planets", MinHeight: 3,
			Items: planets, ItemKey: name, ItemText: name,
			Selected: state.Bind(selected, choose),
			OnSelect: func(e component.Entry[Planet]) {
				say(e.Key + " has " + e.Item.Moons)
			},
			OnActivate: func(e component.Entry[Planet]) {
				say("Off to " + e.Key)
			},
		}),
		component.Row(component.Props{
			Gap: 2, FlexShrink: style.Off,
		},
			component.Button(component.ButtonProps{
				Label: "Home", OnClick: home,
			}),
			component.Text(said),
		),
	)
})
