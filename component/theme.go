package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ThemeProviderProps configures a [ThemeProvider].
type ThemeProviderProps struct {
	Props
	Seed state.Prop[style.Seed] // Theme overrides applied over the enclosing theme; descendants can modify it via [app.ThemeSeed].
}

// ThemeProvider renders a [Box] that applies a scoped theme to its descendants.
func ThemeProvider(props ThemeProviderProps, children ...element.Node) *element.Element {
	return widget.ThemeProvider(widget.ThemeProviderProps{
		Props: widget.Props(props.Props), Seed: props.Seed,
	}, children...)
}
