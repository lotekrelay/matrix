package start

import (
	"context"
	"log"
	"os/exec"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Runner stays below the shell prompt. What it prints above
// itself is there when it has quit.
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

// RunnerMain is the program. In package main it is main.
func RunnerMain() {
	err := app.Run(context.Background(), Runner(), &app.Options{
		Screen: app.ScreenInline,
		Theme:  style.Seed{Density: style.Compact},
	})
	if err != nil {
		log.Fatal(err)
	}
}
