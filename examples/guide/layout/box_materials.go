package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Materials is the same box, made of different things.
func Materials() element.Node {
	return component.Col(component.Props{},
		sample("Plain", style.Plain),
		sample("Panel", style.Panel),
		sample("Tint", style.Tint),
		sample("Solid", style.Solid),
	)
}

func sample(name string, m style.Material) element.Node {
	return component.Box(component.Props{
		Padding:  style.XY(2, 0),
		Material: m,
		Tone:     style.Success,
	},
		component.Text(name),
	)
}
