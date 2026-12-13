package main

import (
	"errors"
	"fmt"
	"os"

	m "github.com/nickheyer/matrix"
)

type palettePreset struct {
	Name   string
	DarkBG m.Color
	Light  m.Color
}

var presets = []palettePreset{
	{Name: "Slate", DarkBG: m.Hex("#1E222A"), Light: m.Hex("#E6EBF2")},
	{Name: "Cobalt", DarkBG: m.OKLCH(0.24, 0.045, 255), Light: m.OKLCH(0.92, 0.025, 255)},
	{Name: "Emerald", DarkBG: m.OKLCH(0.24, 0.045, 155), Light: m.OKLCH(0.92, 0.025, 155)},
	{Name: "Violet", DarkBG: m.OKLCH(0.24, 0.050, 300), Light: m.OKLCH(0.92, 0.028, 300)},
	{Name: "Amber", DarkBG: m.OKLCH(0.25, 0.045, 75), Light: m.OKLCH(0.93, 0.028, 75)},
}

var studioBody = m.View(func(c *m.Ctx) m.Node {
	tc, win := m.UseThemeControls(c), m.UseWindowSize(c)
	th := tc.Theme
	preset, setPreset := m.UseState(c, 0)
	glass, setGlass := m.UseState(c, false)
	convex, setConvex := m.UseState(c, false)
	load, setLoad := m.UseState(c, .65)
	role, setRole := m.UseState(c, m.RolePrimary)
	apply := func(i int, mode m.ThemeMode) {
		setPreset(i)
		color := presets[i].DarkBG
		if mode == m.ModeLight {
			color = presets[i].Light
		}
		tc.SetBackground(color)
	}
	mode := m.Command("mode", "Mode", func() { tc.ToggleMode(); apply(preset, tc.Mode.Toggle()) }, "m")
	light := m.Command("light", "Light", tc.CycleLight, "l")
	render := m.Command("render", "Renderer", tc.CycleRenderMode, "p")
	keys := m.UseCommands(c, mode, light, render,
		m.Command("color", "Palette", func() { apply((preset+1)%len(presets), tc.Mode) }, "c"),
		m.Command("glass", "Glass", func() { setGlass(!glass) }, "g"),
		m.Command("quit", "Quit", m.UseApp(c).Quit, "q", "esc"))
	colors := make([]m.SelectOption[int], len(presets))
	for i, p := range presets {
		colors[i] = m.SelectOption[int]{Label: p.Name, Value: i}
	}
	tiles := make([]m.Node, 5)
	for i, name := range []string{"Deep", "Inset", "Flat", "Raised", "High"} {
		depth := 2*i - 4
		tiles[i] = m.Surface(m.SurfaceProps{Elevation: depth, Glass: glass, Convex: convex && depth > 0, Shadow: depth > 0 && win.H >= 30,
			Style: m.NewStyle().Grow(1).Basis(m.Cells(0)).HPct(100).Col().Justify(m.JustifyCenter).Align(m.AlignCenter)},
			m.Heading(name), m.Text(fmt.Sprintf("%+d", depth), m.NewStyle().FGColor(th.FGSecondary)))
	}
	compact := win.W < 100 || win.H < 28
	panel := m.NewStyle().HPct(100).GapAll(1).PadXY(1, 0)
	controls := m.Card(m.CardProps{Title: "Controls", Glass: glass, Style: panel.Grow(1)},
		m.HStack(m.Switch(m.SwitchProps{Label: "Glass", Checked: glass, AutoFocus: true, Role: role, OnChange: setGlass}),
			m.Checkbox(m.CheckboxProps{Label: "Convex", Checked: convex, Role: role, OnChange: setConvex})).Gap(3),
		m.RadioGroup(m.RadioGroupProps[m.ColorRole]{Horizontal: true, Value: role, Role: role, OnChange: setRole, Options: []m.RadioOption[m.ColorRole]{
			{Label: "Blue", Value: m.RolePrimary}, {Label: "Green", Value: m.RoleSuccess}, {Label: "Gold", Value: m.RoleWarning}, {Label: "Red", Value: m.RoleDanger}}}),
		m.Slider(m.SliderProps{Label: "Load", Value: load, Max: 1, Step: .05, Role: role, OnChange: setLoad}),
		m.Progress(m.ProgressProps{Value: load, ShowPercent: true, Role: role}))
	options := m.Card(m.CardProps{Title: "Palette", Glass: glass, Style: panel.W(max(26, win.W/3)).Fixed()},
		m.Select(m.SelectProps[int]{Width: m.Pct(100), Options: colors, Value: preset, OnChange: func(i int) { apply(i, tc.Mode) }}),
		m.HStack(mode.Button(m.ButtonProps{Compact: compact, Role: role}), light.Button(m.ButtonProps{Compact: compact})).Gap(1),
		render.Button(m.ButtonProps{Compact: compact, Variant: m.ButtonFlat}))
	frame := m.VStack(
		m.HStack(m.Text("◈  NEO STUDIO", m.NewStyle().FGColor(th.Primary).Bold()), m.Text(fmt.Sprintf("%s   /   %s   /   %s   /   %s", presets[preset].Name, tc.Mode, tc.Light, tc.Render), m.NewStyle().Truncate())).Gap(3),
		m.HStack(tiles...).Gap(2).Style(m.NewStyle().H(max(5, win.H/5)).Fixed()),
		m.HStack(controls, options).Gap(2).Style(m.NewStyle().H(max(12, min(16, win.H-12))).Fixed()),
		m.HelpBar(keys),
	).Gap(1).Style(m.NewStyle().WPct(100).MaxW(120).PadXY(2, 0))
	return m.VStack(frame).Style(m.NewStyle().HPct(100).WPct(100).Justify(m.JustifyCenter).Align(m.AlignCenter))
})

func studio() m.Node {
	return m.ThemeProvider(m.ThemeProviderProps{Background: presets[0].DarkBG}, studioBody())
}

func main() {
	if err := m.Run(studio()); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
