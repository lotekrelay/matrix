package collections

import (
	"fmt"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Animal is a recursive node in the Animals tree.
type Animal struct {
	Name  string
	Kinds []Animal
}

var animals = []Animal{
	{"Mammals", []Animal{
		{"Cats", []Animal{{"Lion", nil}, {"Lynx", nil}}},
		{"Whales", []Animal{{"Orca", nil}, {"Narwhal", nil}}},
	}},
	{"Birds", []Animal{
		{"Owls", []Animal{{"Barn owl", nil}}}, {"Penguins", nil},
	}},
	{"Reptiles", []Animal{{"Geckos", nil}, {"Turtles", nil}}},
}

// Animals renders a tree with rounded branch lines and
// initially expanded nodes.
func Animals() element.Node {
	name := func(a Animal) string { return a.Name }
	return component.Tree(component.TreeProps[Animal]{
		Label: "Animals", Height: style.Full,
		Items: animals, ItemKey: name, ItemText: name,
		Children: func(a Animal) []Animal { return a.Kinds },
		Expanded: state.Default([]string{"Mammals", "Cats"}),
		Branches: style.FrameRounded,
	})
}

// Part represents a component in a hierarchical bill of
// materials.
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

// Bicycle renders a tree with custom expand/collapse icons
// and custom row rendering.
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

// Period represents a year, month, or day formatted with
// Layout.
type Period struct {
	Start  time.Time
	Layout string
}

// String formats p using its Layout.
func (p Period) String() string {
	return p.Start.Format(p.Layout)
}

// below returns the child periods of p: months for a year,
// or days for a month.
func below(p Period) []Period {
	var all []Period
	if p.Layout == "2006" {
		for m := range 12 {
			all = append(all, Period{
				p.Start.AddDate(0, m, 0), "January",
			})
		}
		return all
	}
	end := p.Start.AddDate(0, 1, 0)
	for d := p.Start; d.Before(end); d = d.AddDate(0, 0, 1) {
		all = append(all, Period{d, "Mon 2"})
	}
	return all
}

// Calendar renders a 100-year tree that generates month
// and day nodes lazily.
func Calendar() element.Node {
	var years []Period
	for y := range 100 {
		years = append(years, Period{
			time.Date(2000+y, 1, 1, 0, 0, 0, 0, time.UTC), "2006",
		})
	}
	return component.Tree(component.TreeProps[Period]{
		Label: "Calendar", Items: years,
		Height: style.Full,
		ItemKey: func(p Period) string {
			return p.Start.Format(p.Layout + " 2006-01-02")
		},
		Children: below,
		Leaf:     func(p Period) bool { return p.Layout == "Mon 2" },
	})
}
