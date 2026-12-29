package collections

import (
	"strings"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

var rivers = strings.Fields("Amazon Amur Congo Danube Elbe " +
	"Ganges Indus Lena Loire Mekong Murray Niger Nile Ob " +
	"Oder Orinoco Rhine Rhone Seine Tagus Thames Volga")

// startingWith is a search of its own kind.
func startingWith(query string) []string {
	var found []string
	for _, river := range rivers {
		if strings.HasPrefix(
			strings.ToLower(river), strings.ToLower(query),
		) {
			found = append(found, river)
		}
	}
	return found
}

// Rivers searches by itself once the user has stopped
// typing, as it would if a server had the answer.
var Rivers = component.View(func(c *state.Ctx) element.Node {
	query, setQuery := state.UseState(c, "")
	asked := state.UseDebounce(c, query, 600*time.Millisecond)

	return component.List(component.ListProps[string]{
		Label: "Rivers", Height: style.Full,
		Items:   startingWith(asked),
		ItemKey: func(river string) string { return river },
		Filter: component.Filter{
			Show: true, Placeholder: "First letters",
			Query:   state.Bind(query, setQuery),
			Manual:  true,
			Loading: asked != query,
		},
	})
})
