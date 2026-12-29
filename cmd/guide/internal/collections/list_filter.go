package collections

import (
	"fmt"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Dish represents a menu item belonging to a course.
type Dish struct{ Name, Course string }

var dishes = []Dish{
	{"Tomato soup", "Starters"}, {"Olives", "Starters"},
	{"Bread and butter", "Starters"},
	{"Mushroom risotto", "Mains"}, {"Trout", "Mains"},
	{"Pumpkin curry", "Mains"}, {"Potato gratin", "Mains"},
	{"Lemon tart", "Desserts"}, {"Plum cake", "Desserts"},
	{"Rice pudding", "Desserts"},
}

// Menu renders a filterable list grouped by course.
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

var rivers = strings.Fields("Amazon Amur Congo Danube Elbe " +
	"Ganges Indus Lena Loire Mekong Murray Niger Nile Ob " +
	"Oder Orinoco Rhine Rhone Seine Tagus Thames Volga")

// startingWith returns all rivers whose names start with
// query (case-insensitive).
func startingWith(query string) []string {
	var found []string
	for _, river := range rivers {
		if strings.HasPrefix(
			strings.ToLower(river), strings.ToLower(query),
		) {
			found = append(found, river)
		}
	}
	return found
}

// Rivers demonstrates manual filtering with a debounced
// query and loading state.
var Rivers = component.View(func(c *state.Ctx) element.Node {
	query, setQuery := state.UseState(c, "")
	asked := state.UseDebounce(c, query, 600*time.Millisecond)

	return component.List(component.ListProps[string]{
		Label: "Rivers", Height: style.Full,
		Items:   startingWith(asked),
		ItemKey: func(river string) string { return river },
		Filter: component.Filter{
			Show: true, Placeholder: "First letters",
			Query:   state.Bind(query, setQuery),
			Manual:  true,
			Loading: asked != query,
		},
	})
})

// Arrivals appends an item every second and auto-scrolls
// using FollowEnd.
var Arrivals = component.View(func(c *state.Ctx) element.Node {
	on, setOn := state.UseState(c, true)
	lines := state.UseBinding(c, state.Default([]string{
		"Train 1 has arrived", "Train 2 has arrived",
	}))
	every := time.Duration(0) // Zero disables the interval.
	if on {
		every = time.Second
	}
	state.UseInterval(c, every, func() {
		lines.Update(func(all []string) []string {
			next := len(all) + 1
			return append(all[:len(all):len(all)],
				fmt.Sprintf("Train %d has arrived", next))
		})
	})

	return component.Col(component.Props{
		Gap: 1, Height: style.Full,
	},
		component.Switch(component.ToggleProps{
			Label: "Trains run", FlexShrink: style.Off,
			Value: state.Bind(on, setOn),
		}),
		component.List(component.ListProps[string]{
			Label: "Arrivals", MinHeight: 3,
			Items: lines.Get(), FollowEnd: true,
		}),
	)
})
