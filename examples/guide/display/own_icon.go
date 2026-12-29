package display

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Favorites has a built-in icon and two of its own.
func Favorites() element.Node {
	return component.Row(component.Props{
		FlexWrap: style.On, Gap: 1, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Icon: component.IconPlay, Label: "Play",
		}),
		component.Button(component.ButtonProps{
			Icon: "★", Label: "Favorite",
		}),
		component.Badge(component.BadgeProps{
			Icon: "♪", Label: "Jazz", Tone: style.Primary,
		}),
	)
}
