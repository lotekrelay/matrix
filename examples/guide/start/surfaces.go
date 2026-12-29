package start

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Surfaces shows materials and tones, and below them panels
// from sunk to raised.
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

// level is a neutral panel that is raised or sunk in.
func level(e style.Elevation) element.Node {
	return sample(strconv.Itoa(int(e)), style.Surface{
		Material: style.Panel, Elevation: e,
	})
}

// sample is a box made of s.
func sample(name string, s style.Surface) element.Node {
	return component.Box(component.Props{
		Surface: s, Padding: style.XY(1, 1),
		FlexGrow: 1, FlexBasis: style.Zero,
	}, component.Text(name))
}
