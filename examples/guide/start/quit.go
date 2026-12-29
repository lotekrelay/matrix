package start

import (
	"context"
	"errors"
	"log"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Notepad asks before it quits if there is text in it.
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

// NotepadMain is the program. In package main it is main.
func NotepadMain() {
	err := app.Run(context.Background(), Notepad(), &app.Options{
		Title: "Notepad",
	})
	if err != nil && !errors.Is(err, app.ErrInterrupted) {
		log.Fatal(err)
	}
}
