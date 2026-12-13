package main

import (
	"errors"
	"fmt"
	"os"

	m "github.com/nickheyer/matrix"
)

var appView = m.View(func(c *m.Ctx) m.Node {
	count, set := m.UseState(c, 50)
	smooth := m.UseSpring(c, float64(count), m.SpringSnappy)
	up := m.Command("inc", "+5", func() { set(min(100, count+5)) }, "up", "k", "+")
	down := m.Command("dec", "−5", func() { set(max(0, count-5)) }, "down", "j", "-")
	reset := m.Command("reset", "Reset", func() { set(50) }, "r")
	keys := m.UseCommands(c, up, down, reset, m.Command("quit", "Quit", m.UseApp(c).Quit, "q", "esc"))
	return m.VStack(
		m.Window(m.WindowProps{Title: fmt.Sprintf("Counter · %d%%", count), HasTitle: true}),
		m.Card(m.CardProps{Title: fmt.Sprintf("Target   %d%%", count), Footer: m.HelpBar(keys), Style: m.NewStyle().WPct(100).MaxW(48).GapAll(1)},
			m.Progress(m.ProgressProps{Value: smooth / 100, ShowPercent: true, SyncWindow: true}),
			m.HStack(down.Button(), up.Button(m.ButtonProps{Variant: m.ButtonSolid, AutoFocus: true}), reset.Button(m.ButtonProps{Variant: m.ButtonText})).Gap(2),
		),
	).Style(m.NewStyle().WPct(100).HPct(100).Justify(m.JustifyCenter).Align(m.AlignCenter))
})

func main() {
	root := m.ThemeProvider(m.ThemeProviderProps{}, appView())
	if err := m.Run(root); err != nil && !errors.Is(err, m.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
