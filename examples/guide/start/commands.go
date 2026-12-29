package start

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Player can be used by its keys, its button and its help.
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
