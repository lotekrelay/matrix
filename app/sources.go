package app

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Environment contexts and reactive sources readable via [state.Use].
var (
	// Current provides the active [*App] instance.
	Current *state.Context[*App] = state.NewContext[*App](nil)

	// Theme provides the active [style.Theme] for rendering.
	Theme *state.Context[style.Theme] = runtime.Theme

	// ThemeSeed provides a mutable binding to the [style.Seed] from the nearest
	// theme provider or root.
	//
	//	seed := state.Use(c, app.ThemeSeed)
	//	density := seed.Field(func(s *style.Seed) *style.Density { return &s.Density })
	ThemeSeed *state.Context[state.Binding[style.Seed]] = runtime.ThemeSeed

	// Viewport reports the current terminal dimensions in cells.
	Viewport state.Usable[style.Size] = runtime.Viewport

	// WindowFocused reports whether the terminal window currently has OS focus.
	WindowFocused state.Usable[bool] = runtime.WindowFocused

	// ActiveElement reports the currently focused host element, or nil.
	ActiveElement state.Usable[*element.Host] = runtime.ActiveElement

	// Live marks a component as requiring a running application. During a live
	// session it is a no-op. During static rendering ([RenderString], [Fprint]),
	// reading Live suspends the component so the nearest [element.Suspense]
	// renders its fallback (or errors if none is present).
	Live state.Usable[struct{}] = runtime.Live
)

// Idle returns a reactive source that reports whether no keyboard or mouse
// input has occurred for at least after.
func Idle(after time.Duration) state.Usable[bool] {
	return runtime.Idle(after)
}
