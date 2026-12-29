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

// App represents the running terminal application, retrieved inside components
// via state.Use(c, app.Current).
//
// During static renders ([RenderString], [Fprint], and [App.PrintAbove]), no
// live session is active: [App.Capabilities] still reports terminal
// capabilities, and all other methods are no-ops.
type App struct{ rt *runtime.Root }

// Quit terminates the application unless a [UseBeforeQuit] hook cancels it.
func (a *App) Quit() {
	a.rt.Quit()
}

// Suspend pauses the process and returns control to the shell, like Ctrl+Z. It
// returns once the process resumes, or [errors.ErrUnsupported] if job control
// is unavailable.
func (a *App) Suspend() error {
	return a.rt.Suspend()
}

// Exec hands the terminal over to cmd (such as an external editor) and restores
// the application once cmd exits.
func (a *App) Exec(cmd *exec.Cmd) error {
	return a.rt.Exec(cmd)
}

// PrintAbove renders nodes permanently into the scrollback buffer above a
// [ScreenInline] application.
func (a *App) PrintAbove(nodes ...element.Node) {
	a.rt.PrintAbove(nodes...)
}

// Bell rings the terminal bell.
func (a *App) Bell() {
	a.rt.Bell()
}

// Notify sends a desktop notification if the terminal supports it. Check
// [WindowFocused] first to avoid notifying a user who already has the terminal
// focused.
func (a *App) Notify(n Notification) {
	a.rt.Notify(session.Notification(n))
}

// Open launches url using the system default handler.
func (a *App) Open(url string) error {
	return a.rt.Open(url)
}

// Clipboard returns the system clipboard.
func (a *App) Clipboard() *Clipboard {
	return &Clipboard{runtime.Clipboard{Root: a.rt}}
}

// Selection returns the primary selection clipboard (typically pasted with the
// middle mouse button), if supported by the platform.
func (a *App) Selection() *Clipboard {
	return &Clipboard{runtime.Clipboard{Root: a.rt, Primary: true}}
}

// Find returns the mounted host element with the given id, or nil if not found.
func (a *App) Find(id string) *element.Host {
	return a.rt.Find(id)
}

// MoveFocus moves focus to the nearest focusable element in the given direction
// and reports whether focus moved.
func (a *App) MoveFocus(toward style.Side) bool {
	return a.rt.MoveFocus(toward)
}

// Read returns the root-level value of source for use in event handlers or
// external code. Use [element.Host.Read] to read values provided deeper in the
// tree.
func (a *App) Read[T any](source state.Usable[T]) T {
	return runtime.Read(a.rt, source)
}

// Capabilities returns the detected capabilities of the active terminal.
func (a *App) Capabilities() Capabilities {
	return session.CapsAs[Capabilities](a.rt.Caps())
}

// Clock returns the [Clock] used by timers and animations.
func (a *App) Clock() Clock {
	return a.rt.Clock()
}

// Console returns an [io.Writer] for out-of-band logs (for example,
// log.SetOutput(app.Console())) so output does not corrupt the UI. In
// [ScreenInline] mode, writes print above the UI; in [ScreenAlt] mode, writes
// are buffered and flushed when the application exits. When no application is
// running, Console writes to standard error.
func Console() io.Writer {
	return runtime.Console()
}

// Notification describes a desktop or toast notification shown to the user.
type Notification struct {
	ID    string     // Replaces any active notification with the same ID.
	Title string     // Short notification heading.
	Body  string     // Notification message body.
	Tone  style.Tone // Semantic severity; [style.Danger] maps to urgent desktop notifications.
}

// Clipboard provides read and write access to a system clipboard.
type Clipboard struct{ c runtime.Clipboard }

// Read returns the current clipboard text. The terminal may prompt the user for
// permission.
func (b *Clipboard) Read(ctx context.Context) (string, error) {
	return b.c.Read(ctx)
}

// Write stores text on the clipboard. If the terminal denies clipboard access,
// Write returns [ErrNoClipboard] and stores the text in-process only.
func (b *Clipboard) Write(text string) error {
	return b.c.Write(text)
}
