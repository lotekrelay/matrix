package controls

import (
	"maps"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Sound binds a Checkbox, Switch, and Toggle to the same boolean state.
var Sound = component.View(func(c *state.Ctx) element.Node {
	on := state.UseBinding(c, state.Default(true))
	status := "The sound is off"
	if on.Get() {
		status = "The sound is on"
	}

	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Checkbox", Value: on,
		}),
		component.Switch(component.ToggleProps{
			Label: "Switch", Value: on,
		}),
		component.Toggle(component.ToggleProps{
			Label: "Toggle", Value: on,
			AlignSelf: style.Start,
		}),
		component.Text(status),
	)
})

// Backup demonstrates style.Mixed on a parent checkbox when only some children are selected.
var Backup = component.View(func(c *state.Ctx) element.Node {
	folders := []string{"Documents", "Music", "Pictures"}
	saved := state.UseBinding(c, state.Default(
		map[string]bool{"Music": true},
	))
	set := func(on bool, names ...string) {
		saved.Update(func(m map[string]bool) map[string]bool {
			m = maps.Clone(m)
			for _, name := range names {
				m[name] = on
			}
			return m
		})
	}
	n := 0
	for _, folder := range folders {
		if saved.Get()[folder] {
			n++
		}
	}

	all, some := n == len(folders), n > 0 && n < len(folders)
	key := func(folder string) string { return folder }
	show := func(_ int, folder string) element.Node {
		return component.Checkbox(component.ToggleProps{
			Label: folder,
			Value: state.Bind(saved.Get()[folder],
				func(on bool) { set(on, folder) }),
		})
	}
	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Everything", State: style.Mixed.If(some),
			Value: state.Bind(all, func(on bool) {
				set(on, folders...)
			}),
		}),
		component.Col(component.Props{
			Gap: 1, Padding: style.Edges{Left: 3},
		}, element.Each(folders, key, show)),
	)
})
