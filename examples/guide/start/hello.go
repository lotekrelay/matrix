package start

import (
	"context"
	"log"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Hello is what the program shows.
func Hello() element.Node {
	return component.Text("Hello, terminal")
}

// HelloMain is the program. In package main it is main.
func HelloMain() {
	err := app.Run(context.Background(), Hello(), nil)
	if err != nil {
		log.Fatal(err)
	}
}
