package start

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Swatches shows some colors of the theme, and its settings.
var Swatches = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	swatch := func(name string, color style.Color) element.Node {
		return component.Row(component.Props{Gap: 1},
			component.Text("████", style.Style{FG: color}),
			component.Text(name),
		)
	}
	return component.Col(component.Props{Gap: 1},
		component.Col(component.Props{},
			swatch("Primary", theme.Primary),
			swatch("Secondary", theme.Secondary),
			swatch("Success", theme.Success),
			swatch("Danger", theme.Danger),
			swatch("FGSecondary", theme.FGSecondary),
		),
		component.Col(component.Props{},
			component.Text("Scheme: "+theme.Scheme.String()),
			component.Text("Render: "+theme.Render.String()),
		),
	)
})
