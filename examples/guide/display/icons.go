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

// Icons is every built-in icon, with its name.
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
