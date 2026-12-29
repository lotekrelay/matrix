package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Dish is on the menu under a heading.
type Dish struct{ Name, Course string }

var dishes = []Dish{
	{"Tomato soup", "Starters"}, {"Olives", "Starters"},
	{"Bread and butter", "Starters"},
	{"Mushroom risotto", "Mains"}, {"Trout", "Mains"},
	{"Pumpkin curry", "Mains"}, {"Potato gratin", "Mains"},
	{"Lemon tart", "Desserts"}, {"Plum cake", "Desserts"},
	{"Rice pudding", "Desserts"},
}

// Menu is a list to search, with a heading for each course.
func Menu() element.Node {
	name := func(d Dish) string { return d.Name }
	return component.List(component.ListProps[Dish]{
		Label: "Menu", Height: style.Full,
		Items: dishes, ItemKey: name, ItemText: name,
		Group: func(d Dish) string { return d.Course },
		Filter: component.Filter{
			Show: true, Placeholder: "Find a dish",
			Empty: component.Text("The kitchen has no such dish"),
		},
	})
}
