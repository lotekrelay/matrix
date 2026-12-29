package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

var herbs = []string{
	"Basil", "Chives", "Dill", "Lovage", "Marjoram",
	"Mint", "Oregano", "Parsley", "Rosemary", "Sage",
	"Thyme",
}

// Herbs goes on in another line where one is full.
func Herbs() element.Node {
	key := func(herb string) string { return herb }
	show := func(_ int, herb string) element.Node {
		return component.Badge(component.BadgeProps{
			Label: herb,
		})
	}
	return component.Row(component.Props{
		FlexWrap: style.On, ColumnGap: 2, RowGap: 1,
	},
		element.Each(herbs, key, show),
	)
}
