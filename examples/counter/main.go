package main

import (
	"fmt"
	"os"

	"github.com/nickheyer/matrix"
)

var appView = matrix.View(func(c *matrix.Ctx) matrix.Node {
	app := matrix.UseApp(c)
	th := matrix.UseTheme(c)
	count, setCount := matrix.UseState(c, 42)
	smooth := matrix.UseSpring(c, float64(count), matrix.SpringSnappy)

	keys := matrix.UseKeyMap(c,
		matrix.NewBinding("up", "k", "+").WithHelp("↑/+", "increment").WithAction(func() {
			setCount(min(100, count+5))
		}),
		matrix.NewBinding("down", "j", "-").WithHelp("↓/-", "decrement").WithAction(func() {
			setCount(max(0, count-5))
		}),
		matrix.NewBinding("r").WithHelp("r", "reset").WithAction(func() {
			setCount(50)
		}),
		matrix.NewBinding("q", "esc").WithHelp("q", "quit").WithAction(app.Quit),
	)

	return matrix.Col(matrix.Props{
		Style: matrix.NewStyle().WPct(100).HPct(100).Justify(matrix.JustifyCenter).Align(matrix.AlignCenter).GapAll(1),
	},
		matrix.Window(matrix.WindowProps{
			Title:    fmt.Sprintf("Matrix Counter (%d%%)", count),
			HasTitle: true,
			Progress: matrix.NewProgressBar(matrix.ProgressDefault, count),
		}),
		matrix.Card(matrix.CardProps{
			Title:     "Matrix VDOM Counter",
			Subtitle:  "React 19 Fiber • Perceptual OKLCH Neo Surfaces • Damped Spring",
			Elevation: 3,
			Shadow:    true,
			Style:     matrix.NewStyle().W(58),
			Footer:    matrix.HelpBar(keys),
		},
			matrix.Textf("Target: %3d%%   Spring: %5.1f%%", count, smooth),
			matrix.Progress(matrix.ProgressProps{
				Value:       smooth / 100.0,
				ShowPercent: true,
				Role:        matrix.RolePrimary,
				SyncWindow:  true,
			}),
			matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2).Justify(matrix.JustifyCenter)},
				matrix.Button(matrix.ButtonProps{
					ID:      "dec",
					Label:   "−5",
					OnClick: func() { setCount(max(0, count-5)) },
				}),
				matrix.Button(matrix.ButtonProps{
					ID:        "inc",
					Label:     "+5",
					Role:      matrix.RolePrimary,
					AutoFocus: true,
					OnClick:   func() { setCount(min(100, count+5)) },
				}),
				matrix.Button(matrix.ButtonProps{
					ID:      "reset",
					Label:   "Reset",
					Flat:    true,
					OnClick: func() { setCount(50) },
				}),
			),
			matrix.Text("Tab / Click / Shortcut keys work out of the box.", matrix.NewStyle().FGColor(th.FGSecondary)),
		),
	)
})

func main() {
	root := matrix.ThemeProvider(matrix.ThemeProviderProps{SyncRoot: true}, appView())
	if err := matrix.Run(root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
