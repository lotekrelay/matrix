package widget

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ThemeProviderProps holds the props for component.ThemeProvider.
type ThemeProviderProps struct {
	Props
	Seed state.Prop[style.Seed]
}

// ThemeProvider implements component.ThemeProvider.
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
			grown.Render = style.TextMode // Terminal does not support Pixel Mode.
		}
		th := around.With(grown)
		return &th
	}, state.On(*around, seed.Get(), pixels))

	// Paint the new theme's page background and foreground when they differ from the outer theme.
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
