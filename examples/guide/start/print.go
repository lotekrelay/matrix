package start

import (
	"context"
	"log"
	"os"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Summary is a tree to print.
func Summary() element.Node {
	return component.Card(component.CardProps{
		Title: "Build", Width: 34,
	},
		component.Text("3 packages, no errors"),
		component.Progress(component.ProgressProps{
			Value: 1, ShowPercent: true,
		}),
	)
}

// SummaryMain prints it once. In package main it is main.
func SummaryMain() {
	err := app.Fprint(context.Background(), os.Stdout,
		Summary(), nil)
	if err != nil {
		log.Fatal(err)
	}
}
