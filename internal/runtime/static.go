package runtime

import (
	"context"
	"errors"
	"io"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/paint"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

// maxPrintedRows caps the height of an unconstrained static render.
const maxPrintedRows = 4096

// stillCaps disables interactive input and graphics protocols for static output,
// since terminal image protocols require an active session to manage them.
func stillCaps(caps session.Caps) session.Caps {
	caps.KittyGraphics, caps.ITerm2Graphics, caps.Sixel = false, false, false
	caps.NoInput = true
	return caps
}

// RenderString renders node once using r's options and returns the resulting
// ANSI-encoded string. If rendering suspends, RenderString waits until it
// resolves or ctx is canceled. It uses an isolated static root and does not
// affect r.
func (r *Root) RenderString(ctx context.Context, node element.Node) (string, error) {
	return r.still(ctx, node, r.opts.detect())
}

// Fprint renders node once like [Root.RenderString] and writes the output to w,
// detecting terminal capabilities from w when [Options.Capabilities] is nil.
func (r *Root) Fprint(ctx context.Context, w io.Writer, node element.Node) error {
	if w == nil {
		return errors.New("matrix: nil writer")
	}
	caps := r.opts.detect()
	if r.opts.Capabilities == nil {
		caps = r.opts.fix(session.DetectOutput(w, r.opts.Env))
	}
	text, err := r.still(ctx, node, caps)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, text)
	return err
}

func (r *Root) still(ctx context.Context, node element.Node, caps session.Caps) (string, error) {
	caps = stillCaps(caps)
	once := newRoot(r.opts, caps, true)
	frame, err := once.print(ctx, node)
	if err != nil || frame == nil {
		return "", err
	}
	return string(screen.Render(nil, frame, terminalOf(caps, r.opts.Window.Modes.Without))), nil
}

// print renders and paints node on a dedicated static root, returning nil if
// the tree produces no visible content.
func (r *Root) print(ctx context.Context, node element.Node) (*screen.Frame, error) {
	fibers := r.mounted()
	defer fibers.Unmount()
	fibers.Render(topOf(node))
	for {
		for more := true; more; {
			_, more = fibers.Work(nil)
		}
		if fibers.Dead() || ctx.Err() != nil || !fibers.Waiting() {
			break
		}
		select {
		case <-r.wake:
		case <-ctx.Done():
		}
	}
	if r.failure != nil {
		return nil, r.failure.err
	}
	r.layout() // Lay out after commit so portal target refs are populated.
	if len(r.tree.Root().Children()) == 0 && len(r.tree.Layers()) == 0 {
		return nil, nil
	}
	frame := paint.Print(r.tree, r.printed, r.paintOptions(true))
	return &frame, nil
}

// layoutStill computes layout for a static render, using the configured height
// if set or shrinking vertically to fit content.
func (r *Root) layoutStill() {
	r.printed = r.viewport.Get()
	if r.opts.Size.H > 0 {
		r.tree.Layout(r.printed)
		return
	}
	// Clamp height to natural content rows so flex-grow children do not expand to maxPrintedRows.
	rows := r.tree.ContentHeight(r.printed.W, maxPrintedRows)
	r.printed.H = r.tree.LayoutInline(style.Size{W: r.printed.W, H: rows})
}
