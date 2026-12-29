package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Labels says what each tone is for.
func Labels() element.Node {
	badge := func(l string, tone style.Tone) element.Node {
		return component.Badge(component.BadgeProps{
			Label: l, Tone: tone,
		})
	}
	return component.Row(component.Props{
		FlexWrap: style.On, Gap: 1,
	},
		badge("Draft", style.Neutral),
		badge("New", style.Primary),
		badge("Beta", style.Secondary),
		badge("Passed", style.Success),
		badge("Slow", style.Warning),
		badge("Failed", style.Danger),
		component.Badge(component.BadgeProps{
			Label: "Done", Icon: component.IconCheck,
			Tone: style.Success, Material: style.Solid,
		}),
	)
}
