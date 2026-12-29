package widget

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ground is the surface that a component is on, if that is one of the kit. The zero ground is the page.
type ground struct {
	fill  style.Color
	level style.Elevation
}

var groundContext = state.NewContext(ground{})

// bandShare is how much of black or white a band takes on over what it is on.
const bandShare = 0.05

// OnSurface returns children for an element that has the style look, with which they can stand out from it.
func OnSurface(th *style.Theme, look *style.Style, children ...element.Node) *element.Element {
	fill, _, _ := th.Paint(look.Surface, 0)
	fill = cmp.Or(look.BG, fill)
	if fill == style.NoColor || look.BG == style.NoColor && look.Material >= style.Glass {
		return element.Fragment(children...) // What is around it shows through.
	}
	return element.Provide(groundContext, ground{fill, look.Elevation}, children...)
}

// Ground returns the color of what a component is on: that of the surface around it, or of the page. Something that
// stays in place while what is below it scrolls has it, so that nothing shows through. It is not a hook.
func Ground(c *state.Ctx, th *style.Theme) style.Color {
	if on := state.Use(c, groundContext); on.fill != style.NoColor {
		return on.fill
	}
	return th.BG
}

// Band returns the color of a line that stands out from what a component is on, such as the headings of a table, or a
// row under the mouse. It is not a hook.
func Band(c *state.Ctx, th *style.Theme) style.Color {
	on := state.Use(c, groundContext)
	if on.fill == style.NoColor {
		// On the page, that is what a button has which is out of use.
		fill, _, _ := th.Paint(style.Surface{Material: style.Solid}, style.Disabled)
		return fill
	}
	return style.Mix(on.fill, style.Color(chroma.InkOn(uint64(on.fill))), bandShare)
}

// Above returns the level of something that is to stand out from what it is on, such as a button. On the page it is not
// set, and in Pixel Mode neither, where the shape shows it. It is not a hook.
func Above(c *state.Ctx, th *style.Theme) style.Elevation {
	on := state.Use(c, groundContext)
	if on.fill == style.NoColor || th.Render == style.PixelMode {
		return 0
	}
	return min(max(on.level, 1)+1, style.MaxElevation)
}
