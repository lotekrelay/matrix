package app

import (
	"errors"
	"image"
	"io"
	"os"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Errors of a terminal.
var (
	ErrNoClipboard   = errors.New("app: terminal has no clipboard access")    // The terminal cannot write to the clipboard.
	ErrInputSignaled = errors.New("app: input ended by a termination signal") // A signal has ended the input.
)

// Terminal is what a [Root] runs on. These methods are enough: the root does everything else with escape sequences. A
// terminal that has a better way can implement [CapabilityNegotiator], [ModeSetter], [TerminalReleaser], [EventReader]
// and [ClipboardAccess] as well.
type Terminal interface {
	io.ReadWriteCloser
	EnterRaw() error                    // Lets input through as it is typed.
	Restore() error                     // Undoes EnterRaw.
	Size() (style.Size, error)          // Returns the size in cells.
	ResizeCh() <-chan event.ResizeEvent // Returns a channel for every new size.
}

// NewTerminal returns a terminal that reads from in and writes to out. If one of them is an [os.File] of a terminal, it
// is used in raw mode and for the size. With others, such as those of an SSH session, the size is that in [Options]
// until a [event.ResizeEvent] is dispatched.
func NewTerminal(in io.Reader, out io.Writer) (Terminal, error) {
	return session.NewTTY[Capabilities, Modes](in, out, ErrInputSignaled)
}

// CapabilityNegotiator is a [Terminal] that knows by itself what it can do.
type CapabilityNegotiator interface {
	Capabilities() Capabilities
	ApplyCapabilities(Capabilities) // Is called with what the root has found out.
}

// ModeSetter is a [Terminal] that enters and leaves its modes by itself.
type ModeSetter interface {
	SetModes(Modes) // Is called before EnterRaw and for every change. Everything in Modes is set.
}

// TerminalReleaser is a [Terminal] that another program can use in between.
type TerminalReleaser interface {
	PauseInput()
	ResumeInput()
	TTYFiles() (in, out *os.File)
}

// EventReader is a [Terminal] with input that is not bytes.
type EventReader interface {
	ReadEvents() []event.Event
}

// ClipboardAccess is a [Terminal] with a clipboard of its own.
type ClipboardAccess interface {
	ReadClipboard() (string, error)
	WriteClipboard(text string) error
}

// ColorProfile is which colors a terminal can show. For any other it shows the nearest one.
type ColorProfile uint8

// Color profiles.
const (
	ProfileAuto      ColorProfile = iota // Not set: whatever is found out.
	ProfileTrueColor                     // All colors.
	ProfileANSI256                       // 256 colors.
	ProfileANSI16                        // The 16 colors of its palette.
	ProfileNone                          // No colors, but bold and the like.
	ProfilePlain                         // Text without any escape sequences.
)

// Capabilities is what a terminal can do.
type Capabilities struct {
	ColorProfile      ColorProfile // Colors it can show.
	SyncOutput        bool         // Synchronized output, DEC mode 2026.
	UnicodeCore       bool         // Grapheme clustering, DEC mode 2027.
	KittyKeyboard     bool         // Kitty keyboard protocol.
	KittyGraphics     bool         // Kitty graphics protocol.
	ITerm2Graphics    bool         // iTerm2 inline images.
	Sixel             bool         // Sixel graphics.
	RoundedCaps       bool         // Glyphs for round ends.
	MouseSGR          bool         // Mouse coordinates past column 223, SGR 1006.
	MouseShapes       bool         // Shapes of the mouse pointer, OSC 22.
	OSC52             bool         // Clipboard, OSC 52.
	OSC8              bool         // Hyperlinks, OSC 8.
	ColorSchemeNotify bool         // Reports when it turns dark or light, DEC mode 2031.
	GraphicsPinned    bool         // The environment decided on the graphics protocol.
	SyncHold          bool         // Needs synchronized output kept open between frames.
	ColorKeyedGlyphs  bool         // Draws a glyph anew for every pair of colors.
	NoInput           bool         // There is no input, so it cannot be asked anything.

	Foreground style.Color  // Its own foreground, if that is known.
	Background style.Color  // Its own background, if that is known.
	Scheme     style.Scheme // Whether the background is dark or light, if that is known.
	Cell       image.Point  // Size of a cell in pixels, if that is known.

	Name     string // Name that it gives itself.
	Probed   bool   // It has answered when it was asked what it can do.
	InVSCode bool   // It is the one in VS Code.
	InTmux   bool   // The program runs in tmux.
	InScreen bool   // The program runs in GNU Screen.
	InSSH    bool   // The program runs in an SSH session.
}

// SupportsPixels reports whether the terminal can show images.
func (c Capabilities) SupportsPixels() bool {
	return session.CapsOf(c).Pixels()
}

// DetectCapabilities returns what can be told about a terminal from env, or from the environment of the process if env
// is nil.
func DetectCapabilities(env []string) Capabilities {
	return session.CapsAs[Capabilities](session.Detect(env))
}

// Clock is the time that a [Root] runs on.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) state.Cleanup // Calls fn once.
	Every(d time.Duration, fn func()) state.Cleanup     // Calls fn again and again.
}
