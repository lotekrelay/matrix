package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Inks is what can be done to characters.
func Inks() element.Node {
	return component.Col(component.Props{},
		component.Text("Bold", style.Style{
			Attrs: style.Bold,
		}),
		component.Text("Italic and dim", style.Style{
			Attrs: style.Italic | style.Dim,
		}),
		component.Text("Struck through", style.Style{
			Attrs: style.Strikethrough,
		}),
		component.Text("Double underline", style.Style{
			Underline: style.UnderlineDouble,
		}),
		component.Text("A speling mistake", style.Style{
			Underline:      style.UnderlineCurly,
			UnderlineColor: 0xE05561,
		}),
		component.Text("A link to go.dev", style.Style{
			Link:      "https://go.dev",
			Underline: style.UnderlineDotted,
		}),
		component.Text("From one color to another", style.Style{
			AlignSelf: style.Start,
			Gradient:  []style.Color{0xE05561, 0x4D8BF0},
		}),
	)
}
