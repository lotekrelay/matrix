package display

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

var rivers = []string{
	"Amazon", "Danube", "Ganges",
	"Mekong", "Rhine", "Volga",
}

// Rivers shows those that match, and by which letters.
var Rivers = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	query, setQuery := state.UseState(c, "ne")
	hit := style.Ink{FG: theme.Primary, Attrs: style.Bold}

	var found []element.Node
	for _, river := range rivers {
		_, parts, ok := text.Match(query, river)
		if !ok {
			continue
		}
		for i := range parts {
			parts[i].Ink = hit
		}
		found = append(found, component.RichText(
			component.Props{Key: river},
			text.Mark(river, style.Ink{}, parts...)...))
	}
	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "River",
			Value: state.Bind(query, setQuery),
		}),
		component.Col(component.Props{}, found...),
	)
})
