// Command guide runs an interactive walkthrough of Matrix's public API.
// Each page pairs documentation with runnable examples and their source code.
//
//	go run ./cmd/guide          # open at the first page
//	go run ./cmd/guide state    # open at the "state" page
//	go run ./cmd/guide -list    # list all page IDs
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/cmd/guide/internal/collections"
	"github.com/lotekrelay/matrix/cmd/guide/internal/content"
	"github.com/lotekrelay/matrix/cmd/guide/internal/controls"
	"github.com/lotekrelay/matrix/cmd/guide/internal/display"
	"github.com/lotekrelay/matrix/cmd/guide/internal/drawing"
	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
	"github.com/lotekrelay/matrix/cmd/guide/internal/layout"
	"github.com/lotekrelay/matrix/cmd/guide/internal/overlays"
	"github.com/lotekrelay/matrix/cmd/guide/internal/start"
)

func main() {
	list := flag.Bool("list", false, "print the IDs of all pages")
	flag.Usage = func() {
		_, _ = fmt.Fprintln(flag.CommandLine.Output(), "usage: guide [-list] [page]")
		flag.PrintDefaults()
	}
	flag.Parse()
	// Treat Ctrl+C as a normal exit.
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
		return errors.New("expected at most one page argument")
	case len(args) == 1:
		page = args[0]
		if !slices.Contains(pages, page) {
			return fmt.Errorf("unknown page %q; run with -list to see available pages", page)
		}
	}
	return app.Run(context.Background(), g.App(page), &app.Options{Title: "Matrix", Theme: guide.Theme})
}
