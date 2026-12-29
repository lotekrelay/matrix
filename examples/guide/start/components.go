package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// PersonProps are the props of a Person.
type PersonProps struct {
	Name string
	Job  string
}

// Person shows who someone is.
var Person = component.New(renderPerson)

func renderPerson(_ *state.Ctx, p PersonProps) element.Node {
	return component.Row(component.Props{Gap: 1},
		component.Text(p.Name, style.Style{Attrs: style.Bold}),
		component.Badge(component.BadgeProps{Label: p.Job}),
	)
}

// Team is made of two of them.
func Team() element.Node {
	return component.Col(component.Props{Gap: 1},
		Person(PersonProps{Name: "Ada", Job: "Engines"}),
		Person(PersonProps{Name: "Grace", Job: "Compilers"}),
	)
}
