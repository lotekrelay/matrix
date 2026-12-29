package start

import (
	"context"
	"errors"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Saver demonstrates a button wired to an asynchronous save action.
var Saver = component.View(func(c *state.Ctx) element.Node {
	saved, setSaved := state.UseState(c, "never")

	save := func(ctx context.Context) error {
		select {
		case <-time.After(1500 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
		setSaved("just now")
		return nil
	}
	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Save", Action: save,
		}),
		component.Text("Saved "+saved),
	)
})

// forecasts caches simulated weather lookups by city name.
var forecasts = state.NewCache(
	func(ctx context.Context, city string) (string, error) {
		select {
		case <-time.After(1500 * time.Millisecond):
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return map[string]string{
			"Oslo": "Snow, -4°", "Rome": "Sun, 17°",
			"Cork": "Rain, 9°",
		}[city], nil
	})

// ForecastProps configures a [Forecast] component.
type ForecastProps struct{ City string }

// Forecast suspends until the city's cached weather forecast loads.
var Forecast = component.New(renderForecast)

func renderForecast(c *state.Ctx, p ForecastProps) element.Node {
	weather := state.Use(c, forecasts.Get(p.City))
	return component.Text(p.City + ": " + weather)
}

// Weather demonstrates [element.Suspense] and [state.UseTransition]
// when switching between cached city forecasts.
var Weather = component.View(func(c *state.Ctx) element.Node {
	city, setCity := state.UseState(c, "Oslo")
	keep, setKeep := state.UseState(c, false)
	theme := state.Use(c, app.Theme)
	pending, start := state.UseTransition(c)

	button := func(name string) element.Node {
		show := func(*event.MouseEvent) {
			if keep {
				start(func() { setCity(name) })
			} else {
				setCity(name)
			}
		}
		return component.Button(component.ButtonProps{
			Label: name, OnClick: show,
		})
	}
	loading := component.Spinner(component.SpinnerProps{
		Label: "Asking " + city,
	})
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{Gap: 1},
			button("Oslo"), button("Rome"), button("Cork")),
		component.Checkbox(component.ToggleProps{
			Label: "In a transition",
			Value: state.Bind(keep, setKeep),
		}),
		component.Box(component.Props{
			State: style.Busy.If(pending),
			When: style.When{
				style.Busy: {FG: theme.FGDisabled},
			},
		},
			element.Suspense(loading,
				Forecast(ForecastProps{City: city})),
		),
	)
})

// Launch wraps a failing button action in an [element.ErrorBoundary].
func Launch() element.Node {
	return element.ErrorBoundary(element.ErrorBoundaryProps{
		Fallback: aborted,
	},
		component.Row(component.Props{},
			component.Button(component.ButtonProps{
				Label: "Launch", Action: launch,
			}),
		),
	)
}

func launch(ctx context.Context) error {
	select {
	case <-time.After(time.Second):
		return errors.New("there is no fuel in the tank")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// aborted renders the error boundary fallback card with a reset button.
func aborted(err error, _ element.ErrorInfo, reset func()) element.Node {
	again := func(*event.MouseEvent) { reset() }
	return component.Card(component.CardProps{
		Title: "Launch aborted", Tone: style.Danger,
		Actions: component.Button(component.ButtonProps{
			Label: "Back to the pad", OnClick: again,
		}),
	}, component.Text(err.Error()))
}
