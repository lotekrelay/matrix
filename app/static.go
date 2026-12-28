package app

import (
	"io"

	"github.com/lotekrelay/matrix/element"
)

// RenderString reconciles, lays out, paints, and encodes node once to an ANSI string.
func RenderString(node element.Node, opts ...Option) string {
	panic("not implemented")
}

// Fprint renders node once and writes the output to w, downgrading non-TTYs to [ProfilePlain].
func Fprint(w io.Writer, node element.Node, opts ...Option) error {
	panic("not implemented")
}
