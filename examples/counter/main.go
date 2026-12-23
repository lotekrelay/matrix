package main

import (
	"errors"
	"fmt"
	"os"

	m "github.com/lotekrelay/matrix"
)

// The "simple" matrix example. It's intentionally basic.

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

	up := m.Command("inc", "+", func() { set(min(100, count+1)) }, "up", "k", "+", "=")
	down := m.Command("dec", "-", func() { set(max(0, count-1)) }, "down", "j", "-")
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
		m.Window(m.WindowProps{Title: fmt.Sprintf("Counter · %d%%", count)}),
		m.Card(m.CardProps{
			Header:    header,
			Elevation: 3,
			Shadow:    true,
			Rounded:   m.RadiusLG,
			Role:      role,
			Style:     m.NewStyle().WClamp(m.Cells(28), m.Pct(60), m.Cells(46)).PadXY(2, 1).GapAll(1),
		},
			m.Progress(m.ProgressProps{
				Value:      smooth / 100,
				SyncWindow: true,
				Role:       role,
			}),
			m.HStack(
				down.Button(m.ButtonProps{Compact: true, Variant: m.ButtonFlat}),
				up.Button(m.ButtonProps{Compact: true, Variant: m.ButtonSolid, Role: role, AutoFocus: true}),
				m.Spacer(),
				reset.Button(m.ButtonProps{Compact: true, Variant: m.ButtonFlat}),
				mode.Button(m.ButtonProps{Label: themeLabel, Compact: true, Variant: m.ButtonFlat}),
			).Gap(1),
		),
	).Style(m.NewStyle().WPct(100).HPct(100).Justify(m.JustifyCenter).Align(m.AlignCenter))
})

var (
	darkTheme  = m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, Background: m.Hex("#181C24")})
	lightTheme = m.BuildTheme(m.ThemeOpts{Mode: m.ModeLight, Background: m.Hex("#EEF2F8")})
)

func main() {
	if err := m.Run(appView(), m.WithAutoTheme(darkTheme, lightTheme)); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
