package start

import (
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Surfaces displays material and tone combinations alongside
// neutral panels across the elevation range.
func Surfaces() element.Node {
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{Gap: 1},
			sample("Tint", style.Surface{
				Material: style.Tint, Tone: style.Primary,
			}),
			sample("Solid", style.Surface{
				Material: style.Solid, Tone: style.Primary,
			}),
			sample("Danger", style.Surface{
				Material: style.Tint, Tone: style.Danger,
			}),
		),
		component.Row(component.Props{Gap: 1},
			level(-5), level(-1), level(1), level(3), level(5),
		),
	)
}

func level(e style.Elevation) element.Node {
	return sample(strconv.Itoa(int(e)), style.Surface{
		Material: style.Panel, Elevation: e,
	})
}

func sample(name string, s style.Surface) element.Node {
	return component.Box(component.Props{
		Surface: s, Padding: style.XY(1, 1),
		FlexGrow: 1, FlexBasis: style.Zero,
	}, component.Text(name))
}

// doorStyle defines state overrides applied without re-rendering.
var doorStyle = style.Style{
	Width: style.Full, Padding: style.XY(2, 0),
	Material: style.Panel,
	When: style.When{
		style.Hovered: {Material: style.Tint},
		style.FocusVisible: {
			Material: style.Tint, Tone: style.Primary,
		},
		style.Pressed: {
			Material: style.Solid, Tone: style.Primary,
		},
		style.Disabled: {Elevation: -3},
	},
}

// Doors demonstrates state-driven styles via [style.When] without re-rendering.
func Doors() element.Node {
	return component.Col(component.Props{Gap: 1},
		component.Box(component.Props{
			Label: "Left door", Focusable: true, Style: doorStyle,
		}, component.Text("Left door")),
		component.Box(component.Props{
			Label: "Right door", Focusable: true, Style: doorStyle,
		}, component.Text("Right door")),
		component.Box(component.Props{
			Label: "Locked door", Focusable: true, Disabled: true,
			Style: doorStyle,
		}, component.Text("Locked door")),
	)
}

// Report demonstrates theme colors, rounded borders, and style composition
// with [style.Merge].
var Report = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	line := style.Style{
		FG:       theme.FGSecondary,
		TextWrap: style.WrapTruncate,
	}
	failed := style.Merge(line, style.Style{
		FG: theme.Danger, Attrs: style.Bold,
	})
	return component.Box(component.Props{
		Padding: style.XY(1, 0),
		Border: style.Border{
			Frame: style.FrameRounded, Color: theme.Primary,
			Title: "Report",
		},
	},
		component.Text("12 tests passed", line),
		component.Text("1 test failed", failed),
		component.Text("3 tests skipped", line, style.Style{
			Attrs: style.Italic,
		}),
	)
})
