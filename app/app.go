package app

import (
	"context"
	"io"
	"os/exec"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// App is the program that a component is part of: state.Use(c, app.Current).
//
// In what [RenderString], [Fprint] and [App.PrintAbove] draw, no program is running. The App there still tells its
// Capabilities, but its other methods do nothing.
type App struct{ rt *runtime.Root }

// Quit ends the program, unless a [UseBeforeQuit] prevents it.
func (a *App) Quit() {
	a.rt.Quit()
}

// Suspend stops the process and returns to the shell, as Ctrl+Z does. It returns when the process is continued, or with
// [errors.ErrUnsupported] if there is no shell to return to.
func (a *App) Suspend() error {
	return a.rt.Suspend()
}

// Exec lends the terminal to cmd, such as an editor, and returns when that has ended.
func (a *App) Exec(cmd *exec.Cmd) error {
	return a.rt.Exec(cmd)
}

// PrintAbove prints nodes above a program that is drawn on [ScreenInline]. They stay in the scrollback.
func (a *App) PrintAbove(nodes ...element.Node) {
	a.rt.PrintAbove(nodes...)
}

// Bell rings the terminal's bell.
func (a *App) Bell() {
	a.rt.Bell()
}

// Notify shows a notification on the desktop, if the terminal supports it. Read [WindowFocused] first to leave alone a
// user who is looking at the program anyway.
func (a *App) Notify(n Notification) {
	a.rt.Notify(session.Notification(n))
}

// Open opens url in the browser, or in whatever program the user has for it.
func (a *App) Open(url string) error {
	return a.rt.Open(url)
}

// Clipboard returns the system clipboard.
func (a *App) Clipboard() *Clipboard {
	return &Clipboard{runtime.Clipboard{Root: a.rt}}
}

// Selection returns the clipboard that has the text selected last, which the middle mouse button pastes. Not every
// system has one.
func (a *App) Selection() *Clipboard {
	return &Clipboard{runtime.Clipboard{Root: a.rt, Primary: true}}
}

// Find returns the element with an ID, or nil if none is on the screen.
func (a *App) Find(id string) *element.Host {
	return a.rt.Find(id)
}

// MoveFocus moves the focus to the nearest element toward a side, and reports whether there is one.
func (a *App) MoveFocus(toward style.Side) bool {
	return a.rt.MoveFocus(toward)
}

// Read returns the value that source has at the root, for event handlers and for code outside of the tree. What is
// provided further down can be read with [element.Host.Read].
func (a *App) Read[T any](source state.Usable[T]) T {
	return runtime.Read(a.rt, source)
}

// Capabilities returns what the terminal can do.
func (a *App) Capabilities() Capabilities {
	return session.CapsAs[Capabilities](a.rt.Caps())
}

// Clock returns the clock that timers and animations run on.
func (a *App) Clock() Clock {
	return a.rt.Clock()
}

// Console returns a writer for output that is not part of the interface, which would otherwise end up in the middle of
// it: log.SetOutput(app.Console()). A program on [ScreenInline] prints it above itself. On a screen of its own it is
// kept, and printed once the program has ended. While no program runs it is the standard error.
func Console() io.Writer {
	return runtime.Console()
}

// Notification is a message to the user, on the desktop or in a toast.
type Notification struct {
	ID    string     // Identity of the message. It replaces an earlier one with the same ID.
	Title string     // What it is about, in a few words.
	Body  string     // What it says.
	Tone  style.Tone // What it means. On the desktop, [style.Danger] is urgent.
}

// Clipboard is text that programs share.
type Clipboard struct{ c runtime.Clipboard }

// Read returns the text on the clipboard. The terminal may have to ask the user first.
func (b *Clipboard) Read(ctx context.Context) (string, error) {
	return b.c.Read(ctx)
}

// Write puts text on the clipboard. If the terminal has no access to it, it returns [ErrNoClipboard], and only this
// program can read the text back.
func (b *Clipboard) Write(text string) error {
	return b.c.Write(text)
}
