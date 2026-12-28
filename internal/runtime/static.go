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

// maxPrintedRows is how many rows a tree can have that is printed, if nothing says how many there are.
const maxPrintedRows = 4096

// stillCaps returns caps for text that nothing is drawn over again. Images need a program that takes care of them.
func stillCaps(caps session.Caps) session.Caps {
	caps.KittyGraphics, caps.ITerm2Graphics, caps.Sixel = false, false, false
	caps.NoInput = true
	return caps
}

// RenderString draws node once, with the options of r, and returns it with its escape sequences. If something suspends
// it waits for that until ctx ends. The root r itself is not involved, and need not run.
func (r *Root) RenderString(ctx context.Context, node element.Node) (string, error) {
	return r.still(ctx, node, r.opts.detect())
}

// Fprint is RenderString for text that is written to w.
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

// print renders node in r, which is a root for just that, and paints it. If it shows nothing, there is no frame.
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
	r.layout() // A ref that a portal goes into may be there only now.
	if len(r.tree.Root().Children()) == 0 && len(r.tree.Layers()) == 0 {
		return nil, nil
	}
	frame := paint.Print(r.tree, r.printed, r.paintOptions(true))
	return &frame, nil
}

// layoutStill lays out a tree that is drawn once: in all of a size that is given, or else in as many rows as it needs.
func (r *Root) layoutStill() {
	r.printed = r.viewport.Get()
	if r.opts.Size.H > 0 {
		r.tree.Layout(r.printed)
		return
	}
	// It has the rows that it likes to have and no more, so that what grows finds no room to fill.
	rows := r.tree.ContentHeight(r.printed.W, maxPrintedRows)
	r.printed.H = r.tree.LayoutInline(style.Size{W: r.printed.W, H: rows})
}
