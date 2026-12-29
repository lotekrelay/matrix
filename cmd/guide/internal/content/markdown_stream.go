package content

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Answer streams Markdown text incrementally using an interval timer.
var Answer = component.View(func(c *state.Ctx) element.Node {
	length, setLength := state.UseState(c, 0)
	running, setRunning := state.UseState(c, false)
	streaming, setStreaming := state.UseState(c, true)

	var every time.Duration // Zero stops the timer.
	if running && length < len(answer) {
		every = 50 * time.Millisecond
	}
	state.UseInterval(c, every, func() {
		setLength(min(length+3, len(answer)))
	})

	label := "Start"
	if every > 0 {
		label = "Pause"
	}
	toggle := func(*event.MouseEvent) { setRunning(every == 0) }
	restart := func(*event.MouseEvent) {
		setLength(0)
		setRunning(true)
	}
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{
			ColumnGap: 2, RowGap: 1, FlexWrap: style.On,
		},
			component.Button(component.ButtonProps{
				Label: label, OnClick: toggle,
				Disabled: length == len(answer),
			}),
			component.Button(component.ButtonProps{
				Label: "Restart", OnClick: restart,
			}),
			component.Checkbox(component.ToggleProps{
				Label: "Streaming",
				Value: state.Bind(streaming, setStreaming),
			}),
		),
		component.Markdown(component.MarkdownProps{
			Content: answer[:length], Streaming: streaming,
		}),
	)
})

const answer = `## Why is the sky blue?

Air scatters **short waves of light** more than long
ones. Blue is *short*, so it reaches you from every side.

- At noon the way through the air is short.
- At sunset it is long, and mostly **red** is left.

~~~go
scatter := 1 / math.Pow(wavelength, 4)
~~~
`
