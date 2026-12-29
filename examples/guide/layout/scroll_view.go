package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Stations is longer than the view that it is in, and
// its last line is wider.
func Stations() element.Node {
	stops := make([]element.Node, 0, 31)
	for i := range 30 {
		stops = append(stops,
			component.Text(fmt.Sprintf("Station %d", i+1)))
	}
	stops = append(stops, component.Text(
		"Terminus. The train ends here. All change, please.",
		style.Style{TextWrap: style.WrapNone},
	))
	return component.ScrollView(component.ScrollViewProps{
		Label: "Stations", Height: 6,
	}, stops...)
}
