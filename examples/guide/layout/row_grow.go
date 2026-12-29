package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Shares divides rows among their children.
func Shares() element.Node {
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{Gap: 1},
			share("fixed", style.Style{Width: 9}),
			share("the rest", style.Style{FlexGrow: 1}),
		),
		component.Row(component.Props{Gap: 1},
			share("one", style.Style{
				FlexGrow: 1, FlexBasis: style.Zero,
			}),
			share("two", style.Style{
				FlexGrow: 2, FlexBasis: style.Zero,
			}),
		),
		component.Row(component.Props{Gap: 1},
			share("gives way if it must", style.Style{}),
			share("does not", style.Style{
				FlexShrink: style.Off,
			}),
		),
	)
}

func share(label string, size style.Style) element.Node {
	look := style.Style{
		Material: style.Tint, Tone: style.Primary,
		Padding:  style.XY(1, 0),
		TextWrap: style.WrapTruncate,
	}
	return component.Text(label, look, size)
}
