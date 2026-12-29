package widget

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ThemeProviderProps are the props of a component.ThemeProvider.
type ThemeProviderProps struct {
	Props
	Seed state.Prop[style.Seed]
}

// ThemeProvider is component.ThemeProvider.
func ThemeProvider(p ThemeProviderProps, children ...element.Node) *element.Element {
	return Render("ThemeProvider", p.Key, renderThemeProvider, p, children...)
}

func renderThemeProvider(c *state.Ctx, p ThemeProviderProps) element.Node {
	around := UseTheme(c)
	seed := state.UseBinding(c, p.Seed)
	pixels := false
	if seed.Get().Render == style.PixelMode {
		pixels = state.Use(c, app.Current).Capabilities().SupportsPixels()
	}
	theme := state.UseMemo(c, func() *style.Theme {
		grown := seed.Get()
		if grown.Render == style.PixelMode && !pixels {
			grown.Render = style.TextMode // There is nothing to show images with.
		}
		th := around.With(grown)
		return &th
	}, state.On(*around, seed.Get(), pixels))

	// What is inside has to stand on the page that its colors are made for.
	var page style.Style
	if theme.BG != around.BG || theme.FG != around.FG {
		page.Ink = style.Ink{BG: theme.BG, FG: theme.FG}
	}
	box := HostWith("ThemeProvider", p.Dress(page), func(a *dom.Attrs) { a.Theme = theme }, element.Children(c)...)
	provided := element.Provide(app.Theme, *theme, element.Provide(app.ThemeSeed, seed, box))
	if page.Ink != (style.Ink{}) {
		return element.Provide(groundContext, ground{}, provided)
	}
	return provided
}
