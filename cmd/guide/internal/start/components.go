package start

import (
	"slices"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// PersonProps configures a [Person] component.
type PersonProps struct {
	Name string
	Job  string
}

// Person renders a person's name alongside a role badge.
var Person = component.New(renderPerson)

func renderPerson(_ *state.Ctx, p PersonProps) element.Node {
	return component.Row(component.Props{Gap: 1},
		component.Text(p.Name, style.Style{Attrs: style.Bold}),
		component.Badge(component.BadgeProps{Label: p.Job}),
	)
}

// Team composes two [Person] components in a vertical column.
func Team() element.Node {
	return component.Col(component.Props{Gap: 1},
		Person(PersonProps{Name: "Ada", Job: "Engines"}),
		Person(PersonProps{Name: "Grace", Job: "Compilers"}),
	)
}

// Tasks renders a reversible checklist keyed with [element.Each]
// so checkbox state follows each task when the order changes.
var Tasks = component.View(func(c *state.Ctx) element.Node {
	tasks, setTasks := state.UseState(c, []string{
		"Water the plants", "Feed the cat", "Call home",
	})
	reverse := func(*event.MouseEvent) {
		next := slices.Clone(tasks)
		slices.Reverse(next)
		setTasks(next)
	}

	key := func(task string) string { return task }
	show := func(_ int, task string) element.Node {
		return component.Checkbox(component.ToggleProps{
			Label: task,
		})
	}
	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Col(component.Props{Gap: 1},
			element.Each(tasks, key, show),
		),
		component.Button(component.ButtonProps{
			Label: "Reverse", OnClick: reverse,
		}),
	)
})
