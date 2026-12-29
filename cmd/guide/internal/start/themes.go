package start

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Swatches displays semantic colors and settings from the active [app.Theme].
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

// Garden wraps [Look] in a scoped [component.ThemeProvider] starting with a rose primary color.
func Garden() element.Node {
	return component.ThemeProvider(component.ThemeProviderProps{
		Seed:     state.Default(style.Seed{Primary: 0xD9577B}),
		Material: style.Panel, Padding: style.XY(2, 1),
	}, Look())
}

// Look edits the nearest [app.ThemeSeed] binding to update primary color and density.
var Look = component.View(func(c *state.Ctx) element.Node {
	seed := state.Use(c, app.ThemeSeed)
	primary := seed.Field(func(s *style.Seed) *style.Color {
		return &s.Primary
	})
	density := seed.Field(func(s *style.Seed) *style.Density {
		return &s.Density
	})
	compact := density.Map(
		func(d style.Density) bool { return d == style.Compact },
		func(on bool) style.Density {
			if on {
				return style.Compact
			}
			return style.Comfortable
		},
	)
	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.RadioGroup(component.RadioGroupProps[style.Color]{
			Label: "Primary", Value: primary,
			Options: []component.Choice[style.Color]{
				{Label: "Leaf", Value: 0x3FA66B},
				{Label: "Rose", Value: 0xD9577B},
				{Label: "Sky", Value: 0x3E8EDE},
			},
		}),
		component.Checkbox(component.ToggleProps{
			Label: "Compact", Value: compact,
		}),
		component.Button(component.ButtonProps{
			Label: "Plant", Material: style.Solid,
			Tone: style.Primary,
		}),
	)
})
