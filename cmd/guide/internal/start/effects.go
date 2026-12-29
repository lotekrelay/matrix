package start

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Radio logs effect setup and cleanup as the selected channel changes.
var Radio = component.View(func(c *state.Ctx) element.Node {
	channel, setChannel := state.UseState(c, "News")
	log, note := state.UseReducer(c, addLine, nil)

	state.UseEffect(c, func() state.Cleanup {
		note("Connected to " + channel)
		return func() { note("Left " + channel) }
	}, state.On(channel))

	return component.Col(component.Props{Gap: 1},
		component.RadioGroup(component.RadioGroupProps[string]{
			Label: "Channel", FlexDirection: style.Row, Gap: 2,
			Value: state.Bind(channel, setChannel),
			Options: []component.Choice[string]{
				{Label: "News", Value: "News"},
				{Label: "Sport", Value: "Sport"},
				{Label: "Jazz", Value: "Jazz"},
			},
		}),
		component.Text(strings.Join(log, "\n")),
	)
})

// addLine appends line to log and keeps at most the five newest entries.
func addLine(log []string, line string) []string {
	const most = 5
	log = append(slices.Clip(log), line)
	return log[max(len(log)-most, 0):]
}

// Stopwatch counts elapsed seconds and stops automatically after 10 seconds.
var Stopwatch = component.View(func(c *state.Ctx) element.Node {
	seconds, setSeconds := state.UseState(c, 0)
	running, setRunning := state.UseState(c, false)

	every, limit := time.Duration(0), time.Duration(-1)
	if running {
		every, limit = time.Second, 10*time.Second
	}
	state.UseInterval(c, every, func() {
		setSeconds(seconds + 1)
	})
	state.UseTimeout(c, limit, func() { setRunning(false) })

	label := "Start"
	if running {
		label = "Stop"
	}
	toggle := func(*event.MouseEvent) { setRunning(!running) }
	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: label, OnClick: toggle,
		}),
		component.Text(fmt.Sprintf("%d s", seconds)),
	)
})

// Measured attaches a ref to a box to focus it and inspect its layout bounds.
var Measured = component.View(func(c *state.Ctx) element.Node {
	box := state.UseRef[*element.Host](c, nil)
	size, setSize := state.UseState(c, "not measured")

	focus := func(*event.MouseEvent) { box.Current.Focus() }
	measure := func(*event.MouseEvent) {
		at := box.Current.Layout().Bounds
		setSize(fmt.Sprintf("%d by %d cells", at.W, at.H))
	}
	return component.Col(component.Props{Gap: 1},
		component.Box(component.Props{
			Ref: box, Label: "Size", Focusable: true,
			Padding: style.XY(2, 1), Material: style.Panel,
			When: style.When{
				style.Focused: {Material: style.Tint},
			},
		}, component.Text(size)),
		component.Row(component.Props{Gap: 2},
			component.Button(component.ButtonProps{
				Label: "Focus it", OnClick: focus,
			}),
			component.Button(component.ButtonProps{
				Label: "Measure it", OnClick: measure,
			}),
		),
	)
})
