package start

import (
	"slices"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Tasks can be turned around. A check mark is state of its
// checkbox, which the key keeps with the task.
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
