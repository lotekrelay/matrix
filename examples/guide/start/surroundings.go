package start

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Two parts of what surrounds a component.
var (
	scheme = state.Select(app.Theme,
		func(t style.Theme) string { return t.Scheme.String() })
	wide = state.Select(app.Viewport,
		func(s style.Size) bool { return s.W >= 120 })
)

// Surroundings renders again only when one of the two parts
// has changed.
var Surroundings = component.View(func(c *state.Ctx) element.Node {
	width := "narrow"
	if state.Use(c, wide) {
		width = "wide"
	}
	return component.Text(
		"A " + width + " terminal, " + state.Use(c, scheme))
})
