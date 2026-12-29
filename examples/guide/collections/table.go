package collections

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Peak is a row of the table.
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

// Peaks has a column as wide as it says, and two that share
// what is left.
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
