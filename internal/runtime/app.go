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

// The methods in this file are what an app.App has. In a tree that is only drawn once they do nothing.

// Quit ends the program, unless a UseBeforeQuit prevents it. Called from another goroutine it does not wait for that.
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

// mayQuit asks everyone who can prevent the end of the program, the one that came last first.
func (r *Root) mayQuit() bool {
	guards := r.guards.items
	for i := len(guards) - 1; i >= 0; i-- {
		if !guards[i].fn() {
			return false
		}
	}
	return true
}

// interrupt is Quit for Ctrl+C.
func (r *Root) interrupt() {
	if r.mayQuit() {
		r.interrupted.Store(true)
		r.stop()
	}
}

// lend gives the terminal to another program with give, which gets the terminal and what takes this one off the screen.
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
		r.events.WindowFocus(false) // Keys are let go of without the terminal telling.
		r.busySince.Store(0)
		// Until the terminal is back, which a resize says that is Resumed, nothing is drawn.
		err = give(s, func() []byte {
			r.away = true
			return r.writer.Release(nil, true)
		})
	})
	return err
}

// Suspend stops the process and returns when it is continued.
func (r *Root) Suspend() error { return r.lend((*session.Session).Suspend) }

// Exec lends the terminal to cmd and returns when that has ended.
func (r *Root) Exec(cmd *exec.Cmd) error {
	return r.lend(func(s *session.Session, clear func() []byte) error { return s.Exec(cmd, clear) })
}

// Release gives the terminal back until restore is called. The program goes on, but draws nothing.
func (r *Root) Release() (restore func() error, err error) {
	if err := r.lend((*session.Session).Release); err != nil {
		return nil, err
	}
	return func() (err error) {
		r.Look(func() { err = r.terminal.Restore() })
		return err
	}, nil
}

// PrintAbove draws nodes once, and prints them above a program that is drawn below the prompt.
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

// Notify shows a notification on the desktop.
func (r *Root) Notify(n session.Notification) {
	if s := r.device(); s != nil {
		s.Notify(n)
	}
}

// Open opens url with the program that the user has for it.
func (r *Root) Open(url string) error {
	if r.static {
		return nil
	}
	return session.Open(url)
}

// Clipboard is the clipboard of a root, or with Primary that of the text selected last.
type Clipboard struct {
	Root    *Root
	Primary bool
}

// Read returns the text on it.
func (b Clipboard) Read(ctx context.Context) (string, error) {
	s := b.Root.device()
	if s == nil {
		return "", b.Root.opts.Errors.NoClipboard
	}
	return s.ReadClipboard(ctx, b.Primary)
}

// Write puts text on it.
func (b Clipboard) Write(text string) error {
	s := b.Root.device()
	if s == nil {
		return b.Root.opts.Errors.NoClipboard
	}
	return s.WriteClipboard(text, b.Primary)
}

// Find returns the element with an ID, or nil.
func (r *Root) Find(id string) (found *element.Host) {
	if r.static {
		return nil
	}
	r.Look(func() { found = hostOf(r.tree.Find(id)) })
	return found
}

// hostOf returns the public form of n, which is nil for nil.
func hostOf(n *dom.Node) *element.Host {
	if n == nil {
		return nil
	}
	return n.Shell().(*element.Host)
}

// Read returns the value that source has at the root of r.
func Read[T any](r *Root, source state.Usable[T]) (value T) {
	fibers := r.mounted()
	r.Look(func() { value = usable.Read(fibers.Peek(r.host.inside), source) })
	return value
}

// CursorPosition asks the terminal which cell its cursor is in.
func (r *Root) CursorPosition(ctx context.Context) (style.Point, error) {
	s := r.device()
	if s == nil {
		return style.Point{}, session.ErrNotRunning
	}
	return s.CursorPosition(ctx)
}

// CursorColor asks the terminal which color its cursor has.
func (r *Root) CursorColor(ctx context.Context) (style.Color, error) {
	s := r.device()
	if s == nil {
		return style.NoColor, session.ErrNotRunning
	}
	return s.CursorColor(ctx)
}

// Image returns a picture of what the terminal shows.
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
