package start

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Travel logs click propagation through capture, target, and bubble phases.
var Travel = component.View(func(c *state.Ctx) element.Node {
	stop, setStop := state.UseState(c, false)
	way, note := state.UseReducer(c, addStep, nil)

	down := func(*event.MouseEvent) { note(wayDown) }
	arrive := func(ev *event.MouseEvent) {
		note("the button")
		if stop {
			ev.StopPropagation()
		}
	}
	up := func(*event.MouseEvent) { note("the panel, up") }
	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Stop at the button",
			Value: state.Bind(stop, setStop),
		}),
		component.Box(component.Props{
			Label: "Panel", Material: style.Panel,
			Padding: style.XY(2, 0), AlignItems: style.Start,
			Capture: event.Handlers{OnClick: down},
			OnClick: up,
		},
			component.Button(component.ButtonProps{
				Label: "Click me", OnClick: arrive,
			}),
		),
		component.Text(strings.Join(way, "\n")),
	)
})

const wayDown = "the panel, down"

// addStep appends step to the log, resetting it at the start of each click.
func addStep(way []string, step string) []string {
	if step == wayDown {
		way = nil
	}
	return append(slices.Clip(way), step)
}

// Steer moves a star inside a focusable box using arrow keys or clicks.
var Steer = component.View(func(c *state.Ctx) element.Node {
	const w, h = 26, 7
	at, setAt := state.UseState(c, style.Point{X: 12, Y: 3})

	onKey := func(ev *event.KeyEvent) {
		to := at
		switch {
		case ev.Matches("left"):
			to.X = max(at.X-1, 0)
		case ev.Matches("right"):
			to.X = min(at.X+1, w-1)
		case ev.Matches("up"):
			to.Y = max(at.Y-1, 0)
		case ev.Matches("down"):
			to.Y = min(at.Y+1, h-1)
		default:
			return
		}
		setAt(to)
		ev.StopPropagation() // Prevent ancestor scroll containers from handling arrow keys.
	}
	return component.Box(component.Props{
		Label: "Sky", Focusable: true, Material: style.Panel,
		Width: w, Height: h,
		OnKeyDown: onKey,
		OnMouseDown: func(ev *event.MouseEvent) {
			setAt(ev.Local)
		},
		When: style.When{
			style.Focused: {Material: style.Tint},
		},
	}, component.Text("★", style.Style{
		Position: style.PositionAbsolute,
		Left:     style.Cells(at.X), Top: style.Cells(at.Y),
	}))
})

// Seats demonstrates keyboard focus rings, auto-focus, and a focus trap
// on a confirmation prompt.
var Seats = component.View(func(c *state.Ctx) element.Node {
	picked, pick := state.UseState(c, "")

	seat := func(name string) element.Node {
		return component.Box(component.Props{
			Label: name, Role: "button", Focusable: true,
			Padding: style.XY(2, 0), Material: style.Panel,
			OnClick: func(*event.MouseEvent) { pick(name) },
			When: style.When{
				style.FocusVisible: {
					Material: style.Solid, Tone: style.Primary,
				},
			},
		}, component.Text(name))
	}
	var question element.Node
	if picked != "" {
		done := func(*event.MouseEvent) { pick("") }
		question = component.Row(component.Props{
			Label: "Question", FocusTrap: true, Gap: 1,
			AlignItems: style.Center,
		},
			component.Text("Take "+picked+"?"),
			component.Button(component.ButtonProps{
				Label: "Yes", AutoFocus: true, OnClick: done,
			}),
			component.Button(component.ButtonProps{
				Label: "No", OnClick: done,
			}),
		)
	}
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{Gap: 2},
			seat("1A"), seat("1B"), seat("1C")),
		question,
	)
})
