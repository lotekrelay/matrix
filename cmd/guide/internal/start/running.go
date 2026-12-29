package start

import (
	"context"
	"errors"
	"log"
	"os"
	"os/exec"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Notepad prompts for confirmation before quitting when the note is non-empty.
var Notepad = component.View(func(c *state.Ctx) element.Node {
	program := state.Use(c, app.Current)
	text := state.UseBinding(c, state.Default(""))
	asking := state.UseBinding(c, state.Default(false))

	app.UseBeforeQuit(c, func() bool {
		if text.Get() == "" || asking.Get() {
			return true
		}
		asking.Set(true)
		return false
	})
	quit := func(*event.MouseEvent) { program.Quit() }
	return component.Col(component.Props{Gap: 1},
		component.TextArea(component.TextAreaProps{
			Label: "Note", Value: text, AutoFocus: true,
		}),
		component.Button(component.ButtonProps{
			Label: "Quit", OnClick: quit,
			AlignSelf: style.Start,
		}),
		component.Dialog(component.DialogProps{
			Title: "Throw the note away?", Open: asking,
			Actions: component.Button(component.ButtonProps{
				Label: "Quit anyway", OnClick: quit,
			}),
		}),
	)
})

// NotepadMain runs [Notepad] in the terminal (named main in a standalone program).
func NotepadMain() {
	err := app.Run(context.Background(), Notepad(), &app.Options{
		Title: "Notepad",
	})
	if err != nil && !errors.Is(err, app.ErrInterrupted) {
		log.Fatal(err)
	}
}

// Runner renders inline below the shell prompt and prints test results
// into persistent scrollback above the UI.
var Runner = component.View(func(c *state.Ctx) element.Node {
	program := state.Use(c, app.Current)

	test := func(ctx context.Context) error {
		cmd := exec.CommandContext(ctx, "go", "test", "./...")
		result := component.Text("✓ The tests have passed")
		if err := program.Exec(cmd); err != nil {
			result = component.Text("✗ " + err.Error())
		}
		program.PrintAbove(result)
		return nil
	}
	quit := func(*event.MouseEvent) { program.Quit() }
	return component.Row(component.Props{Gap: 2},
		component.Button(component.ButtonProps{
			Label: "Run the tests", Action: test,
		}),
		component.Button(component.ButtonProps{
			Label: "Quit", OnClick: quit,
		}),
	)
})

// RunnerMain runs [Runner] using [app.ScreenInline] (named main in a standalone program).
func RunnerMain() {
	err := app.Run(context.Background(), Runner(), &app.Options{
		Screen: app.ScreenInline,
		Theme:  style.Seed{Density: style.Compact},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Summary builds a build-status card for one-shot terminal output.
func Summary() element.Node {
	return component.Card(component.CardProps{
		Title: "Build", Width: 34,
	},
		component.Text("3 packages, no errors"),
		component.Progress(component.ProgressProps{
			Value: 1, ShowPercent: true,
		}),
	)
}

// SummaryMain renders [Summary] once to stdout (named main in a standalone program).
func SummaryMain() {
	err := app.Fprint(context.Background(), os.Stdout,
		Summary(), nil)
	if err != nil {
		log.Fatal(err)
	}
}
