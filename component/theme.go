package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ThemeProviderProps are the props of a [ThemeProvider].
type ThemeProviderProps struct {
	Props
	Seed state.Prop[style.Seed] // What differs from the theme around it. Components inside can change it with [app.ThemeSeed].
}

// ThemeProvider is a [Box] with a theme of its own for what is inside.
func ThemeProvider(props ThemeProviderProps, children ...element.Node) *element.Element {
	return widget.ThemeProvider(widget.ThemeProviderProps{
		Props: widget.Props(props.Props), Seed: props.Seed,
	}, children...)
}
