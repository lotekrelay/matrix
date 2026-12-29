package start

import (
	"context"
	"log"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Hello returns a minimal element tree containing a single text node.
func Hello() element.Node {
	return component.Text("Hello, terminal")
}

// HelloMain runs [Hello] in the terminal (named main in a standalone program).
func HelloMain() {
	err := app.Run(context.Background(), Hello(), nil)
	if err != nil {
		log.Fatal(err)
	}
}
