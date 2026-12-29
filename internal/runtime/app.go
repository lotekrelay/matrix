package runtime

import (
	"context"
	"errors"
	"image"
	"os/exec"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/picture"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// The methods in this file back app.App and are no-ops on static roots.

// Quit stops the program unless a [UseBeforeQuit] guard vetoes it. When called
// from outside the root's goroutine, Quit schedules the check asynchronously
// and returns without waiting.
func (r *Root) Quit() {
	quit := func() {
		if r.mayQuit() {
			r.stop()
		}
	}
	switch {
	case r.static:
	case r.mine():
		quit()
	case r.driven():
		r.Do(quit)
	default:
		r.Post(quit)
	}
}

// mayQuit invokes registered [UseBeforeQuit] guards in reverse registration
// order, returning false as soon as one vetoes quitting.
func (r *Root) mayQuit() bool {
	guards := r.guards.items
	for i := len(guards) - 1; i >= 0; i-- {
		if !guards[i].fn() {
			return false
		}
	}
	return true
}

// interrupt handles a Ctrl+C key event by quitting unless a guard vetoes it.
func (r *Root) interrupt() {
	if r.mayQuit() {
		r.interrupted.Store(true)
		r.stop()
	}
}

// lend temporarily hands the terminal to another process via give, passing the
// active session and a callback that releases the screen.
func (r *Root) lend(give func(s *session.Session, clear func() []byte) error) (err error) {
	if r.static {
		return errors.ErrUnsupported
	}
	err = session.ErrNotRunning
	r.Look(func() {
		s := r.terminal
		switch {
		case s == nil:
			return
		case r.away:
			err = session.ErrLent
			return
		}
		if r.output != nil {
			r.output.wait(outputPatience)
		}
		r.events.WindowFocus(false) // Terminal will not deliver key-release events while suspended.
		r.busySince.Store(0)
		// Suppress drawing until a Resumed resize event signals that the terminal is back.
		err = give(s, func() []byte {
			r.away = true
			return r.writer.Release(nil, true)
		})
	})
	return err
}

// Suspend stops the process and blocks until it is resumed.
func (r *Root) Suspend() error { return r.lend((*session.Session).Suspend) }

// Exec hands the terminal to cmd and waits until cmd exits.
func (r *Root) Exec(cmd *exec.Cmd) error {
	return r.lend(func(s *session.Session, clear func() []byte) error { return s.Exec(cmd, clear) })
}

// Release temporarily returns the terminal until restore is called. The
// program continues running without drawing while released.
func (r *Root) Release() (restore func() error, err error) {
	if err := r.lend((*session.Session).Release); err != nil {
		return nil, err
	}
	return func() (err error) {
		r.Look(func() { err = r.terminal.Restore() })
		return err
	}, nil
}

// PrintAbove renders nodes once and writes them above an inline program.
func (r *Root) PrintAbove(nodes ...element.Node) {
	s := r.device()
	if r.static || s == nil || s.Modes().Screen != session.ScreenInline {
		return
	}
	opts := r.opts
	opts.Size = style.Size{W: r.viewport.Get().W}
	caps := stillCaps(r.shownCaps())
	caps.Scheme = r.Caps().Scheme
	r.mu.Lock()
	opts.Theme = r.seed
	r.mu.Unlock()
	once := newRoot(opts, caps, true)
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	frame, err := once.print(ended, element.Fragment(nodes...))
	if err != nil {
		r.fail(&failure{value: err, err: err, info: once.failure.info, panicked: once.failure.panicked})
		return
	}
	if frame == nil {
		return
	}
	r.mu.Lock()
	r.above = append(r.above, printed{frame: frame})
	r.mu.Unlock()
	if r.driven() {
		r.Flush()
	} else {
		notify(r.wake)
	}
}

// Bell rings the terminal's bell.
func (r *Root) Bell() {
	if s := r.device(); s != nil {
		s.Bell()
	}
}

// Notify displays a desktop notification.
func (r *Root) Notify(n session.Notification) {
	if s := r.device(); s != nil {
		s.Notify(n)
	}
}

// Open opens url with the user's default handler.
func (r *Root) Open(url string) error {
	if r.static {
		return nil
	}
	return session.Open(url)
}

// Clipboard reads from and writes to the terminal clipboard for a [Root].
// When Primary is true, it targets the primary selection instead.
type Clipboard struct {
	Root    *Root
	Primary bool
}

// Read returns the current clipboard text.
func (b Clipboard) Read(ctx context.Context) (string, error) {
	s := b.Root.device()
	if s == nil {
		return "", b.Root.opts.Errors.NoClipboard
	}
	return s.ReadClipboard(ctx, b.Primary)
}

// Write copies text to the clipboard.
func (b Clipboard) Write(text string) error {
	s := b.Root.device()
	if s == nil {
		return b.Root.opts.Errors.NoClipboard
	}
	return s.WriteClipboard(text, b.Primary)
}

// Find returns the mounted host element with the given ID, or nil if none matches.
func (r *Root) Find(id string) (found *element.Host) {
	if r.static {
		return nil
	}
	r.Look(func() { found = hostOf(r.tree.Find(id)) })
	return found
}

// hostOf returns the *element.Host shell for n, or nil if n is nil.
func hostOf(n *dom.Node) *element.Host {
	if n == nil {
		return nil
	}
	return n.Shell().(*element.Host)
}

// Read returns the current value of source evaluated at the root of r.
func Read[T any](r *Root, source state.Usable[T]) (value T) {
	fibers := r.mounted()
	r.Look(func() { value = usable.Read(fibers.Peek(r.host.inside), source) })
	return value
}

// CursorPosition queries the terminal for the cursor's current cell coordinates.
func (r *Root) CursorPosition(ctx context.Context) (style.Point, error) {
	s := r.device()
	if s == nil {
		return style.Point{}, session.ErrNotRunning
	}
	return s.CursorPosition(ctx)
}

// CursorColor queries the terminal for the cursor's current color.
func (r *Root) CursorColor(ctx context.Context) (style.Color, error) {
	s := r.device()
	if s == nil {
		return style.NoColor, session.ErrNotRunning
	}
	return s.CursorColor(ctx)
}

// Image renders the current terminal screen into a pixel framebuffer using the
// given cell dimensions.
func (r *Root) Image(cell image.Point) (fb *graphics.Framebuffer) {
	r.Look(func() {
		caps := r.shownCaps()
		theme := r.tree.Root().Theme()
		shot := picture.Screen{
			Cells: r.writer.Screen(), Cell: cell, FG: caps.Foreground, BG: caps.Background,
			Caret: picture.Caret{
				Visible: r.frame.Caret.Visible, At: r.frame.Caret.At, Shape: r.frame.Caret.Shape, Color: r.frame.Caret.Color,
			},
		}
		if shot.FG == style.NoColor {
			shot.FG = theme.FG
		}
		if shot.BG == style.NoColor {
			shot.BG = theme.BG
		}
		if r.writer.Graphics() != screen.GraphicsNone {
			for _, img := range r.frame.Images {
				shot.Images = append(shot.Images, picture.Image{
					Pixels: img.Pixels, Rect: img.Rect, Source: img.Source, Under: img.Under,
				})
			}
		}
		fb = picture.Render(shot)
	})
	return fb
}
