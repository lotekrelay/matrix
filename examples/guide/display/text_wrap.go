package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Fitting shows a line that is too long in three ways,
// and short ones at three places.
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
