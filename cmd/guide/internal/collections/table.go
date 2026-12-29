package collections

import (
	"fmt"
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Peak represents a mountain row in the Peaks table.
type Peak struct {
	Name   string
	Range  string
	Meters int
}

var peaks = []Peak{
	{"Everest", "Himalaya", 8849},
	{"Aconcagua", "Andes", 6961},
	{"Denali", "Alaska", 6190},
	{"Kilimanjaro", "Tanzania", 5895},
	{"Elbrus", "Caucasus", 5642},
	{"Mont Blanc", "Alps", 4806},
}

// Peaks renders a table combining a fixed-width column
// with fractional-width columns.
func Peaks() element.Node {
	type entry = component.Entry[Peak]
	return component.Table(component.TableProps[Peak]{
		Label: "Peaks", Height: style.Full, Items: peaks,
		ItemKey: func(p Peak) string { return p.Name },
		Columns: []component.Column[Peak]{
			{Title: "Peak", Width: style.Fr(3),
				Cell: func(e entry) element.Node {
					return component.Text(e.Item.Name, style.Style{
						Attrs:    style.Bold,
						TextWrap: style.WrapTruncate,
					})
				}},
			{Title: "Range", Width: style.Fr(2),
				Cell: func(e entry) element.Node {
					return component.Text(e.Item.Range, style.Style{
						TextWrap: style.WrapTruncate,
					})
				}},
			{Title: "Meters", Width: 8, Align: style.End,
				Cell: func(e entry) element.Node {
					return component.Text(strconv.Itoa(e.Item.Meters))
				}},
		},
	})
}

// Song represents a track row in the sortable Songs table.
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

// Songs renders a sortable table with a bound Sort state
// and a reset button.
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

// Shift stores a weekday and its early and late workers.
type Shift [3]string

var shifts = []Shift{
	{"Mon", "Ada", "Grace"}, {"Tue", "Grace", "Alan"},
	{"Wed", "Alan", "Ada"}, {"Thu", "Ada", "Alan"},
	{"Fri", "Grace", "Ada"},
}

// Shifts renders a table whose outer border and cell grid
// lines can be toggled.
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
