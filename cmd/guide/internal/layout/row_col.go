package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

var places = []struct {
	name  string
	align style.Align
}{
	{"Start", style.Start},
	{"Center", style.Center},
	{"End", style.End},
	{"SpaceBetween", style.SpaceBetween},
	{"SpaceEvenly", style.SpaceEvenly},
}

// Alignment cycles through JustifyContent modes on a row.
var Alignment = component.View(func(c *state.Ctx) element.Node {
	at, setAt := state.UseState(c, 0)
	next := func(*event.MouseEvent) {
		setAt((at + 1) % len(places))
	}

	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Row(component.Props{
			Width:          style.Full,
			Gap:            1,
			JustifyContent: places[at].align,
			Material:       style.Panel,
		},
			letter("A"), letter("B"), letter("C"),
		),
		component.Text("JustifyContent: "+places[at].name),
		component.Button(component.ButtonProps{
			Label: "Next", OnClick: next,
		}),
	)
})

func letter(l string) element.Node {
	return component.Badge(component.BadgeProps{Label: l})
}

// Shares demonstrates FlexGrow, FlexBasis, and FlexShrink
// inside horizontal rows.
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

var herbs = []string{
	"Basil", "Chives", "Dill", "Lovage", "Marjoram",
	"Mint", "Oregano", "Parsley", "Rosemary", "Sage",
	"Thyme",
}

// Herbs demonstrates a wrapping row of badges.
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
