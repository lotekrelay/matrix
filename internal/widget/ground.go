package widget

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ground describes the enclosing surface provided to descendants. The zero value represents the page background.
type ground struct {
	fill  style.Color
	level style.Elevation
}

var groundContext = state.NewContext(ground{})

// bandShare is the mix ratio used to tint a contrasting band over its background surface.
const bandShare = 0.05

// OnSurface provides the resolved surface background and elevation of look to children via context.
func OnSurface(th *style.Theme, look *style.Style, children ...element.Node) *element.Element {
	fill, _, _ := th.Paint(look.Surface, 0)
	fill = cmp.Or(look.BG, fill)
	if fill == style.NoColor || look.BG == style.NoColor && look.Material >= style.Glass {
		return element.Fragment(children...) // Transparent or translucent surfaces inherit the outer ground.
	}
	return element.Provide(groundContext, ground{fill, look.Elevation}, children...)
}

// Ground returns the effective background color behind a component: the nearest
// enclosing surface fill, or th.BG on the page. Sticky elements use it as an
// opaque fill while content scrolls beneath them. Ground is not a hook.
func Ground(c *state.Ctx, th *style.Theme) style.Color {
	if on := state.Use(c, groundContext); on.fill != style.NoColor {
		return on.fill
	}
	return th.BG
}

// Band returns a subtle contrasting fill over the enclosing surface, used for
// table headers and hovered rows. Band is not a hook.
func Band(c *state.Ctx, th *style.Theme) style.Color {
	on := state.Use(c, groundContext)
	if on.fill == style.NoColor {
		// On the bare page, reuse the disabled solid surface fill.
		fill, _, _ := th.Paint(style.Surface{Material: style.Solid}, style.Disabled)
		return fill
	}
	return style.Mix(on.fill, style.Color(chroma.InkOn(uint64(on.fill))), bandShare)
}

// Above returns an elevation one step above the enclosing surface so controls
// such as buttons remain distinct. It returns 0 on the page background and in
// Pixel Mode, where borders and shadows provide separation. Above is not a hook.
func Above(c *state.Ctx, th *style.Theme) style.Elevation {
	on := state.Use(c, groundContext)
	if on.fill == style.NoColor || th.Render == style.PixelMode {
		return 0
	}
	return min(max(on.level, 1)+1, style.MaxElevation)
}
