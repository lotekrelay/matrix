package start

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Player demonstrates local and global commands shared across buttons and a help bar.
var Player = component.View(func(c *state.Ctx) element.Node {
	playing, setPlaying := state.UseState(c, false)
	track, setTrack := state.UseState(c, 1)

	play := component.Command{
		Label: "Play", Keys: []string{"p"},
		Run: func() { setPlaying(!playing) },
	}
	if playing {
		play.Label = "Pause"
	}
	next := component.Command{
		Label: "Next", Keys: []string{"ctrl+n"}, Global: true,
		Disabled: track == 3,
		Run:      func() { setTrack(track + 1) },
	}
	component.UseCommands(c, play, next)

	now := "Stopped at track "
	if playing {
		now = "Playing track "
	}
	return component.Col(component.Props{Gap: 1},
		component.Text(now+strconv.Itoa(track)),
		component.Input(component.InputProps{Label: "Note"}),
		component.Row(component.Props{Gap: 2},
			component.Button(component.ButtonProps{Command: &play}),
			component.Button(component.ButtonProps{Command: &next}),
		),
		component.HelpBar(component.HelpBarProps{
			Commands: []component.Command{play, next},
			Width:    style.Full,
		}),
	)
})

// Kitchen demonstrates registering commands and opening a [component.CommandPalette].
var Kitchen = component.View(func(c *state.Ctx) element.Node {
	open := state.UseBinding(c, state.Default(false))
	done, setDone := state.UseState(c, "Nothing done yet")

	do := func(label, hint, key string) component.Command {
		return component.Command{
			Label: label, Description: hint, Keys: []string{key},
			Run: func() { setDone("Done: " + label) },
		}
	}
	commands := []component.Command{
		do("Boil water", "For tea or pasta", "1"),
		do("Bake bread", "Takes an hour", "2"),
		do("Wash up", "Has to be done", "3"),
	}
	component.UseCommands(c, commands...)

	show := func(*event.MouseEvent) { open.Set(true) }
	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Text(done),
		component.Button(component.ButtonProps{
			Label: "Find a command", OnClick: show,
		}),
		component.CommandPalette(component.CommandPaletteProps{
			Open: open, Commands: commands,
		}),
	)
})
