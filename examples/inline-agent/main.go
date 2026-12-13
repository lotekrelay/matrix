package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/nickheyer/matrix"
)

var inlineAgent = matrix.View(func(c *matrix.Ctx) matrix.Node {
	app := matrix.UseApp(c)
	th := matrix.UseTheme(c)

	prompt, setPrompt := matrix.UseState(c, "")
	streaming, setStreaming := matrix.UseState(c, false)
	stepIdx, setStepIdx := matrix.UseState(c, 0)
	activeTopic, setActiveTopic := matrix.UseState(c, "")
	confirmExit, setConfirmExit := matrix.UseState(c, false)

	matrix.UseBeforeQuit(c, func() bool {
		if streaming && !confirmExit {
			setConfirmExit(true)
			return false
		}
		return true
	})

	streamSteps := []string{
		"Analyzing fiber tree & OKLCH contrast constraints...",
		"Synthesizing damage-tracked layout pass (0 imperative bypasses)...",
		"Verifying Kitty/Sixel SDF perimeter strips & OSC 7501 status...",
		"Done — committed clean pure-VDOM patch.",
	}

	iv := time.Duration(0)
	if streaming {
		iv = 450 * time.Millisecond
	}
	matrix.UseInterval(c, iv, func() {
		if stepIdx < len(streamSteps) {
			app.PrintfAbove("  • [%s] %s", activeTopic, streamSteps[stepIdx])
			setStepIdx(stepIdx + 1)
			return
		}
		setStreaming(false)
		setConfirmExit(false)
	})

	submit := func(raw string) {
		q := strings.TrimSpace(raw)
		if q == "" || streaming {
			return
		}
		app.PrintfAbove("❯ %s", q)
		setPrompt("")
		setActiveTopic(q)
		setStepIdx(0)
		setStreaming(true)
	}

	keys := matrix.UseKeyMap(c,
		matrix.NewBinding("esc").WithHelp("esc", "quit").WithAction(app.Quit),
	)

	status := matrix.NewProgramStatus(matrix.StatusIdle, "Ready for prompt")
	var prog *matrix.ProgressBar
	if streaming {
		pct := min(100, (stepIdx*100)/len(streamSteps))
		status = &matrix.ProgramStatus{
			State:   matrix.StatusWorking,
			Message: "Streaming agent turn",
			Percent: pct,
		}
		prog = matrix.NewProgressBar(matrix.ProgressDefault, pct)
	}

	statusLine := matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2).Align(matrix.AlignCenter)},
		matrix.Badge(matrix.BadgeProps{Label: "IDLE", Role: matrix.RoleSuccess}),
		matrix.Text("Type a task and press Enter to stream output into native terminal scrollback.", matrix.NewStyle().FGColor(th.FGSecondary)),
	)
	if streaming {
		msg := fmt.Sprintf("Streaming %q (%d/%d)...", activeTopic, stepIdx, len(streamSteps))
		if confirmExit {
			msg = "Stream in progress — press Ctrl+C or Esc again to abort."
		}
		statusLine = matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2).Align(matrix.AlignCenter)},
			matrix.Spinner(matrix.SpinnerProps{Label: msg, Role: matrix.RolePrimary}),
		)
	}

	return matrix.Col(matrix.Props{
		Style: matrix.NewStyle().WPct(100).PadXY(1, 0).GapAll(1),
	},
		matrix.Window(matrix.WindowProps{
			Title:    "Matrix Inline Agent",
			HasTitle: true,
			Status:   status,
			Progress: prog,
		}),
		statusLine,
		matrix.Input(matrix.InputProps{
			ID:          "agent-prompt",
			AutoFocus:   true,
			Prefix:      "❯",
			Value:       prompt,
			Placeholder: "Ask Matrix inline agent (streams above via PrintfAbove)...",
			Disabled:    streaming,
			OnChange:    setPrompt,
			OnSubmit:    submit,
		}),
		matrix.HelpBar(keys),
	)
})

func main() {
	root := matrix.ThemeProvider(matrix.ThemeProviderProps{SyncRoot: true}, inlineAgent())
	if err := matrix.Run(root, matrix.WithInline()); err != nil && err != matrix.ErrInterrupted {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
