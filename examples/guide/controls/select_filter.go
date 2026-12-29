package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Language has a search field in its list.
var Language = component.View(func(c *state.Ctx) element.Node {
	names := []string{
		"C", "Clojure", "Elixir", "Erlang", "Go", "Haskell",
		"Java", "Kotlin", "Lua", "OCaml", "Python", "Ruby",
		"Rust", "Scheme", "Swift", "Zig",
	}
	options := make([]component.Choice[string], len(names))
	for i, name := range names {
		options[i] = component.Choice[string]{
			Label: name, Value: name,
		}
	}

	return component.Select(component.SelectProps[string]{
		Label: "Language", Value: state.Default("Go"),
		Options: options,
		Filter: component.Filter{
			Show: true, Placeholder: "Search languages",
		},
	})
})
