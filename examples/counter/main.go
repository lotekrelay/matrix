// Counter is the 60-second Matrix starter: React 19 state + damped harmonic
// spring physics, OKLCH morphonic card, live OSC 9;4 terminal tab progress,
// shared Commands across buttons and keyboard shortcuts, and live Dark/Light switching.
package main

import (
	"errors"
	"fmt"
	"os"

	m "github.com/nickheyer/matrix"
)

var appView = m.View(func(c *m.Ctx) m.Node {
	tc := m.UseThemeControls(c)
	th := tc.Theme
	count, set := m.UseState(c, 50)
	smooth := m.UseSpring(c, float64(count), m.SpringSnappy)

	role := m.RolePrimary
	if count >= 80 {
		role = m.RoleSuccess
	} else if count <= 20 {
		role = m.RoleWarning
	}

	up := m.Command("inc", "+5", func() { set(min(100, count+5)) }, "up", "k", "+", "=")
	down := m.Command("dec", "−5", func() { set(max(0, count-5)) }, "down", "j", "-")
	reset := m.Command("reset", "Reset", func() { set(50) }, "r")
	mode := m.Command("theme", "Theme", tc.ToggleMode, "m")
	quit := m.Command("quit", "Quit", m.UseApp(c).Quit, "q", "esc")
	m.UseCommands(c, up, down, reset, mode, quit)

	themeLabel := "Light"
	if tc.Mode == m.ModeLight {
		themeLabel = "Dark"
	}

	header := m.HStack(
		m.Text("Counter", m.NewStyle().Bold().Gradient(th.Primary, th.Secondary)),
		m.Spacer(),
		m.Badge(m.BadgeProps{Label: fmt.Sprintf("%d%%", count), Role: role, Filled: true}),
	).Style(m.NewStyle().WPct(100))

	return m.VStack(
		m.Window(m.WindowProps{Title: fmt.Sprintf("Counter · %d%%", count), HasTitle: true}),
		m.Card(m.CardProps{
			Header:    header,
			Elevation: 3,
			Shadow:    true,
			Rounded:   m.RadiusLG,
			Role:      role,
			Style:     m.NewStyle().WPct(100).MaxW(46).PadXY(2, 1).GapAll(1),
		},
			m.Progress(m.ProgressProps{
				Value:      smooth / 100,
				SyncWindow: true,
				Role:       role,
			}),
			m.HStack(
				down.Button(m.ButtonProps{Label: "−5", Compact: true, Variant: m.ButtonFlat}),
				up.Button(m.ButtonProps{Label: "+5", Compact: true, Variant: m.ButtonSolid, Role: role, AutoFocus: true}),
				m.Spacer(),
				reset.Button(m.ButtonProps{Label: "Reset", Compact: true, Variant: m.ButtonFlat}),
				mode.Button(m.ButtonProps{Label: themeLabel, Compact: true, Variant: m.ButtonFlat}),
			).Gap(1),
		),
	).Style(m.NewStyle().WPct(100).HPct(100).Justify(m.JustifyCenter).Align(m.AlignCenter))
})

var counterApp = m.View(func(c *m.Ctx) m.Node {
	mode, setMode := m.UseState(c, m.ModeDark)
	bg := m.Hex("#181C24")
	if mode == m.ModeLight {
		bg = m.Hex("#EEF2F8")
	}
	return m.ThemeProvider(m.ThemeProviderProps{
		Mode:         &mode,
		OnModeChange: setMode,
		Background:   bg,
	}, appView())
})

func main() {
	if err := m.Run(counterApp()); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
