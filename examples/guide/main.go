// Command guide is an interactive guide to Matrix. Each page explains one thing, with examples that run beside
// their own code.
//
//	cd examples
//	go run ./guide          # from the start
//	go run ./guide state    # from the page "state"
//	go run ./guide -list    # prints the IDs of all pages
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/examples/guide/collections"
	"github.com/lotekrelay/matrix/examples/guide/content"
	"github.com/lotekrelay/matrix/examples/guide/controls"
	"github.com/lotekrelay/matrix/examples/guide/display"
	"github.com/lotekrelay/matrix/examples/guide/drawing"
	"github.com/lotekrelay/matrix/examples/guide/guide"
	"github.com/lotekrelay/matrix/examples/guide/layout"
	"github.com/lotekrelay/matrix/examples/guide/overlays"
	"github.com/lotekrelay/matrix/examples/guide/start"
)

func main() {
	list := flag.Bool("list", false, "print the IDs of all pages")
	flag.Usage = func() {
		_, _ = fmt.Fprintln(flag.CommandLine.Output(), "usage: guide [-list] [page]")
		flag.PrintDefaults()
	}
	flag.Parse()
	// Ctrl+C is a way to leave the guide like any other, so there is nothing to say about it.
	if err := run(*list, flag.Args()); err != nil && !errors.Is(err, app.ErrInterrupted) {
		fmt.Fprintln(os.Stderr, "guide:", err)
		os.Exit(1)
	}
}

func run(list bool, args []string) error {
	g, err := guide.New(
		start.Chapter, layout.Chapter, display.Chapter, controls.Chapter,
		collections.Chapter, overlays.Chapter, content.Chapter, drawing.Chapter,
	)
	if err != nil {
		return err
	}
	pages := g.PageIDs()
	if list {
		for _, id := range pages {
			fmt.Println(id)
		}
		return nil
	}
	page := pages[0]
	switch {
	case len(args) > 1:
		return errors.New("one page at a time")
	case len(args) == 1:
		page = args[0]
		if !slices.Contains(pages, page) {
			return fmt.Errorf("there is no page %q; -list prints those there are", page)
		}
	}
	return app.Run(context.Background(), g.App(page), &app.Options{Title: "Matrix", Theme: guide.Theme})
}
