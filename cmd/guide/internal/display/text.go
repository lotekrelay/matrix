package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Notices demonstrates composing multiple styles on
// component.Text.
func Notices() element.Node {
	notice := style.Style{
		Padding: style.XY(1, 0), Material: style.Tint,
	}
	good := style.Style{Tone: style.Success}
	bad := style.Style{Tone: style.Danger}
	loud := style.Style{Attrs: style.Bold}

	return component.Col(component.Props{Gap: 1},
		component.Text("The door is closed", notice),
		component.Text("The door is locked", notice, good),
		component.Text("It is open", notice, bad, loud),
	)
}

// Fitting demonstrates text wrapping modes and horizontal
// alignment.
func Fitting() element.Node {
	const long = "A sentence that needs more than one line"
	box := style.Style{Width: 24, Material: style.Panel}

	return component.Col(component.Props{Gap: 1},
		component.Text(long, box, style.Style{
			TextWrap: style.WrapWord,
		}),
		component.Text(long, box, style.Style{
			TextWrap: style.WrapChar,
		}),
		component.Text(long, box, style.Style{
			TextWrap: style.WrapTruncate,
		}),
		component.Col(component.Props{},
			component.Text("Start", box),
			component.Text("Center", box, style.Style{
				TextAlign: style.Center,
			}),
			component.Text("End", box, style.Style{
				TextAlign: style.End,
			}),
		),
	)
}

// Inks demonstrates text attributes, underline styles,
// hyperlinks, and color gradients.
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
