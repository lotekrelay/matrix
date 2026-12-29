package app

import (
	"context"
	"io"

	"github.com/lotekrelay/matrix/element"
)

// RenderString renders node once and returns the output with ANSI escape
// sequences. Effects do not run.
//
// If any component suspends, RenderString waits until it resolves or ctx is
// canceled, then renders any remaining fallbacks without returning an error.
// Passing an already-canceled context renders immediately without waiting.
func RenderString(ctx context.Context, node element.Node, opts *Options) (string, error) {
	r, err := CreateRoot(opts)
	if err != nil {
		return "", err
	}
	return r.rt.RenderString(ctx, node)
}

// Fprint renders node once like [RenderString] and writes the output to w. If w
// is not a terminal, Fprint writes plain text without escape sequences.
func Fprint(ctx context.Context, w io.Writer, node element.Node, opts *Options) error {
	r, err := CreateRoot(opts)
	if err != nil {
		return err
	}
	return r.rt.Fprint(ctx, w, node)
}
