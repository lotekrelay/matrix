package start

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Garden has a theme of its own, which starts out rose.
func Garden() element.Node {
	return component.ThemeProvider(component.ThemeProviderProps{
		Seed:     state.Default(style.Seed{Primary: 0xD9577B}),
		Material: style.Panel, Padding: style.XY(2, 1),
	}, Look())
}

// Look changes the theme that it is drawn with.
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
