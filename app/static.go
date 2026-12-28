package app

import (
	"context"
	"io"

	"github.com/lotekrelay/matrix/element"
)

// RenderString draws node once and returns it with its escape sequences. Effects do not run.
//
// If something suspends, it waits for that until ctx ends, and then draws the fallbacks. That is not an error, so with a
// ctx that has ended already it does not wait at all.
func RenderString(ctx context.Context, node element.Node, opts *Options) (string, error) {
	r, err := CreateRoot(opts)
	if err != nil {
		return "", err
	}
	return r.rt.RenderString(ctx, node)
}

// Fprint draws node once, as [RenderString] does, and writes it to w. If w is not a terminal it writes plain text.
func Fprint(ctx context.Context, w io.Writer, node element.Node, opts *Options) error {
	r, err := CreateRoot(opts)
	if err != nil {
		return err
	}
	return r.rt.Fprint(ctx, w, node)
}
