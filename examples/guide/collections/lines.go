package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Shift is a day, and who works early and late.
type Shift [3]string

var shifts = []Shift{
	{"Mon", "Ada", "Grace"}, {"Tue", "Grace", "Alan"},
	{"Wed", "Alan", "Ada"}, {"Thu", "Ada", "Alan"},
	{"Fri", "Grace", "Ada"},
}

// Shifts has lines between its cells if it has a border.
var Shifts = component.View(func(c *state.Ctx) element.Node {
	lines, setLines := state.UseState(c, true)
	frame := style.FrameNone
	if lines {
		frame = style.FrameRounded
	}
	column := func(title string, i int) component.Column[Shift] {
		return component.Column[Shift]{
			Title: title,
			Cell: func(e component.Entry[Shift]) element.Node {
				return component.Text(e.Item[i])
			},
		}
	}

	return component.Col(component.Props{
		Gap: 1, Height: style.Full,
	},
		component.Switch(component.ToggleProps{
			Label: "Lines", FlexShrink: style.Off,
			Value: state.Bind(lines, setLines),
		}),
		component.Table(component.TableProps[Shift]{
			Label: "Shifts", Items: shifts, MinHeight: 5,
			Border: style.Border{Frame: frame},
			Columns: []component.Column[Shift]{
				column("Day", 0),
				column("Early", 1),
				column("Late", 2),
			},
		}),
	)
})
