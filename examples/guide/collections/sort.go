package collections

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Song is a row that can be put in order in two ways.
type Song struct {
	Title   string
	Seconds int
}

var songs = []Song{
	{"Overture", 312}, {"Lullaby", 145}, {"March", 198},
	{"Waltz", 251}, {"Nocturne", 274}, {"Finale", 420},
}

func songTitle(s Song) string { return s.Title }

func songSeconds(s Song) int { return s.Seconds }

// Songs has the order of its table, to show it and to undo it.
var Songs = component.View(func(c *state.Ctx) element.Node {
	sort, setSort := state.UseState(c, component.Sort{
		Column: "Length", Descending: true,
	})
	undo := func(*event.MouseEvent) { setSort(component.Sort{}) }

	return component.Col(component.Props{
		Gap: 1, Height: style.Full,
	},
		component.Table(component.TableProps[Song]{
			Label: "Songs", MinHeight: 3, FlexGrow: 1,
			Items: songs, ItemKey: songTitle, ItemText: songTitle,
			Sort: state.Bind(sort, setSort),
			Columns: []component.Column[Song]{
				{
					Title:   "Song",
					Compare: component.CompareOrdered(songTitle),
				},
				{
					Title: "Length", Width: 11, Align: style.End,
					Cell: func(e component.Entry[Song]) element.Node {
						s := e.Item.Seconds
						return component.Text(
							fmt.Sprintf("%d:%02d", s/60, s%60))
					},
					Compare: component.CompareOrdered(songSeconds),
				},
			},
		}),
		component.Button(component.ButtonProps{
			Label:      "In the order of the program",
			FlexShrink: style.Off, AlignSelf: style.Start,
			Disabled: sort.Column == "", OnClick: undo,
		}),
	)
})
