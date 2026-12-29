package display

import (
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

var icons = []component.Icon{
	component.IconPlus, component.IconMinus,
	component.IconReset, component.IconTheme,
	component.IconClose, component.IconCheck,
	component.IconSearch, component.IconPlay,
	component.IconPause, component.IconChevronLeft,
	component.IconChevronRight, component.IconChevronUp,
	component.IconChevronDown,
}

// Icons renders a grid of all built-in icons with their
// names.
func Icons() element.Node {
	key := func(icon component.Icon) string {
		return string(icon)
	}
	show := func(_ int, icon component.Icon) element.Node {
		name := strings.Trim(string(icon), ":")
		return component.Row(component.Props{Gap: 2},
			component.Text(icon.Glyph(), style.Style{
				Attrs: style.Bold,
			}),
			component.Text(name),
		)
	}
	return component.Grid(component.Props{
		GridTemplateColumns: []style.Dimension{
			style.AutoFit(style.MinMax(17, style.Fr(1))),
		},
	},
		element.Each(icons, key, show),
	)
}

// Favorites mixes a built-in icon with custom glyph
// strings.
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
