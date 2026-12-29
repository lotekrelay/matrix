package start

import (
	"context"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// forecasts loads the weather of a city once.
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

// ForecastProps are the props of a Forecast.
type ForecastProps struct{ City string }

// Forecast waits for the weather.
var Forecast = component.New(renderForecast)

func renderForecast(c *state.Ctx, p ForecastProps) element.Node {
	weather := state.Use(c, forecasts.Get(p.City))
	return component.Text(p.City + ": " + weather)
}

// Weather shows a spinner while the forecast loads, or keeps
// the old one if it changes the city in a transition.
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
