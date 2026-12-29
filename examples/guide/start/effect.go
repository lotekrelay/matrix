package start

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Radio stays connected to the channel that is picked. The
// log shows when its effect runs, and when it is undone.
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

// addLine returns the last few lines of log with one more.
func addLine(log []string, line string) []string {
	const most = 5
	log = append(slices.Clip(log), line)
	return log[max(len(log)-most, 0):]
}
