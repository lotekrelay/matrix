package collections

import (
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Planet is a sample list item type.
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

// Planets renders a selectable list of planets with
// selection and activation handlers.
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

// Mail represents an email item rendered with
// variable-height rows.
type Mail struct{ From, Subject, Body string }

var mails = []Mail{
	{"Ada", "Notes on the engine", "It weaves algebraic " +
		"patterns just as the loom weaves flowers and leaves."},
	{"Grace", "Found the bug", "It was a moth. It is " +
		"taped into the log book now."},
	{"Edsger", "On the last program", "Testing shows the " +
		"presence of bugs, and never their absence."},
	{"Barbara", "Types", "What is true of a thing has to " +
		"be true of everything that takes its place."},
}

// Mails renders a filterable list with custom rows that
// expand when selected.
var Mails = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	subject := func(m Mail) string { return m.Subject }

	row := func(e component.Entry[Mail]) element.Node {
		from := style.Style{FG: theme.FGSecondary}
		if e.State.Has(style.Hovered) {
			from.FG = theme.Primary
		}
		var body element.Node
		if e.State.Has(style.Selected) {
			body = component.Text(e.Item.Body)
		}
		return component.Col(component.Props{},
			component.Text(e.Item.From, from),
			component.RichText(component.Props{},
				text.Mark(e.Item.Subject, style.Ink{
					Attrs: style.Bold,
				}, e.Matches...)...),
			body,
		)
	}
	return component.List(component.ListProps[Mail]{
		Label: "Mail", Height: style.Full,
		Items: mails, ItemKey: subject, ItemText: subject,
		Selected: state.Default("Found the bug"),
		Filter:   component.Filter{Show: true},
		Render:   row,
	})
})

// Squares renders a virtualized list of 100,000 items.
var Squares = component.View(func(c *state.Ctx) element.Node {
	numbers := state.UseMemo(c, func() []int {
		all := make([]int, 100_000)
		for i := range all {
			all[i] = i + 1
		}
		return all
	}, state.OnMount)

	return component.List(component.ListProps[int]{
		Label: "Squares", Height: style.Full,
		Items: numbers,
		ItemText: func(n int) string {
			return strconv.Itoa(n) + "² = " + strconv.Itoa(n*n)
		},
	})
})
