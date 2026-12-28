package app

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Surroundings of a component, for [state.Use].
var (
	// Current is the program.
	Current *state.Context[*App] = state.NewContext[*App](nil)

	// Theme is the theme that the component is drawn with.
	Theme *state.Context[style.Theme] = runtime.Theme

	// ThemeSeed is what that theme has grown from, to change it: that of the nearest theme provider, or of the root.
	//
	//	seed := state.Use(c, app.ThemeSeed)
	//	density := seed.Field(func(s *style.Seed) *style.Density { return &s.Density })
	ThemeSeed *state.Context[state.Binding[style.Seed]] = runtime.ThemeSeed

	// Viewport is the size of the terminal.
	Viewport state.Usable[style.Size] = runtime.Viewport

	// WindowFocused is whether the terminal window has the focus.
	WindowFocused state.Usable[bool] = runtime.WindowFocused

	// ActiveElement is the element that has the focus, or nil.
	ActiveElement state.Usable[*element.Host] = runtime.ActiveElement

	// Live marks what needs a running program. In one it can be used without effect. In what is only printed, a
	// component that uses it is left out: the nearest Suspense shows its fallback, and without one there is an error.
	Live state.Usable[struct{}] = runtime.Live
)

// Idle is whether the user has not touched the keyboard or the mouse for a time.
func Idle(after time.Duration) state.Usable[bool] {
	return runtime.Idle(after)
}
