package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Tracks defines a 6-cell fixed column followed by two
// fractional columns in a 1:2 ratio.
func Tracks() element.Node {
	return component.Grid(component.Props{
		GridTemplateColumns: []style.Dimension{
			6, style.Fr(1), style.Fr(2),
		},
		Gap: 1,
	},
		cell("6"), cell("1fr"), cell("2fr"),
		cell("a"), cell("b"), cell("c"),
	)
}

func cell(label string) element.Node {
	return component.Text(label, style.Style{
		Material: style.Tint, Tone: style.Primary,
		TextAlign: style.Center,
	})
}

var months = []string{
	"January", "February", "March", "April",
	"May", "June", "July", "August",
	"September", "October", "November", "December",
}

// Year uses AutoFit and MinMax to fit as many month
// columns as available width allows.
func Year() element.Node {
	key := func(month string) string { return month }
	show := func(_ int, month string) element.Node {
		return component.Text(month, style.Style{
			Material: style.Panel, TextAlign: style.Center,
		})
	}
	return component.Grid(component.Props{
		GridTemplateColumns: []style.Dimension{
			style.AutoFit(style.MinMax(11, style.Fr(1))),
		},
		Gap: 1,
	},
		element.Each(months, key, show),
	)
}

// Dashboard demonstrates multi-column spans, multi-row
// spans, and explicit grid placement.
func Dashboard() element.Node {
	return component.Grid(component.Props{
		GridTemplateColumns: style.Repeat(2, style.Fr(1)),
		GridTemplateRows:    []style.Dimension{4, 4, 4},
		ColumnGap:           2,
	},
		tile("Requests", "1,204 a second", style.Style{
			ColumnSpan: 2,
		}),
		tile("Memory", "61%", style.Style{
			GridColumn: 2, GridRow: 2, RowSpan: 2,
		}),
		tile("Errors", "3", style.Style{}),
		tile("Queue", "17", style.Style{}),
	)
}

// tile renders a metric panel; FramePad insets the fill
// vertically to separate adjacent rows.
func tile(name, value string, at style.Style) element.Node {
	return component.Col(component.Props{
		Style: style.Merge(style.Style{
			Surface: style.Surface{Material: style.Panel},
			Border:  style.Border{Frame: style.FramePad},
			Padding: style.XY(1, 0),
		}, at),
	},
		component.Text(name),
		component.Text(value, style.Style{
			Attrs: style.Bold,
		}),
	)
}
