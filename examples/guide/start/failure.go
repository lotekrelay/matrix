package start

import (
	"context"
	"errors"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Launch has a boundary around what can go wrong.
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

// aborted shows in place of what has failed.
func aborted(err error, _ element.ErrorInfo, reset func()) element.Node {
	again := func(*event.MouseEvent) { reset() }
	return component.Card(component.CardProps{
		Title: "Launch aborted", Tone: style.Danger,
		Actions: component.Button(component.ButtonProps{
			Label: "Back to the pad", OnClick: again,
		}),
	}, component.Text(err.Error()))
}
