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

// Terminal sentinel errors.
var (
	ErrNoClipboard   = errors.New("app: terminal has no clipboard access")    // Terminal does not support clipboard writes.
	ErrInputSignaled = errors.New("app: input ended by a termination signal") // Input stream interrupted by a termination signal.
)

// Terminal is the underlying I/O device used by a [Root]. By default, the root
// drives all other terminal features with escape sequences. Implementations may
// optionally implement [CapabilityNegotiator], [ModeSetter],
// [TerminalReleaser], [EventReader], or [ClipboardAccess] to override those
// mechanisms directly.
type Terminal interface {
	io.ReadWriteCloser
	EnterRaw() error                    // Switches the terminal into raw input mode.
	Restore() error                     // Restores the terminal state saved before EnterRaw.
	Size() (style.Size, error)          // Returns the current terminal dimensions in cells.
	ResizeCh() <-chan event.ResizeEvent // Returns a channel that emits resize events.
}

// NewTerminal wraps in and out as a [Terminal]. If either is a TTY [*os.File],
// NewTerminal uses it for raw mode and size queries. For non-TTY streams (such
// as SSH sessions), the size comes from [Options.Size] until an
// [event.ResizeEvent] is dispatched.
func NewTerminal(in io.Reader, out io.Writer) (Terminal, error) {
	return session.NewTTY[Capabilities, Modes](in, out, ErrInputSignaled)
}

// CapabilityNegotiator is an optional interface implemented by a [Terminal]
// that reports and accepts terminal capabilities directly.
type CapabilityNegotiator interface {
	Capabilities() Capabilities
	ApplyCapabilities(Capabilities) // Receives the final detected capabilities from the root.
}

// ModeSetter is an optional interface implemented by a [Terminal] that manages
// terminal modes directly instead of via escape sequences.
type ModeSetter interface {
	SetModes(Modes) // Called before EnterRaw and on every mode change with fully resolved modes.
}

// TerminalReleaser is an optional interface implemented by a [Terminal] that
// supports temporarily yielding control to another process (see [App.Exec] and
// [App.Suspend]).
type TerminalReleaser interface {
	PauseInput()
	ResumeInput()
	TTYFiles() (in, out *os.File)
}

// EventReader is an optional interface implemented by a [Terminal] that
// supplies pre-parsed events instead of raw byte streams.
type EventReader interface {
	ReadEvents() []event.Event
}

// ClipboardAccess is an optional interface implemented by a [Terminal] that
// provides native clipboard access instead of OSC 52.
type ClipboardAccess interface {
	ReadClipboard() (string, error)
	WriteClipboard(text string) error
}

// ColorProfile specifies the color depth supported by a terminal. Unsupported
// colors are quantized to the nearest representable color.
type ColorProfile uint8

// Supported terminal color profiles.
const (
	ProfileAuto      ColorProfile = iota // Use the detected terminal color profile.
	ProfileTrueColor                     // 24-bit RGB color.
	ProfileANSI256                       // 256-color palette.
	ProfileANSI16                        // Standard 16-color ANSI palette.
	ProfileNone                          // No color; text attributes such as bold still apply.
	ProfilePlain                         // Plain text with no escape sequences.
)

// Capabilities describes the features and environment detected for a terminal.
type Capabilities struct {
	ColorProfile      ColorProfile // Supported color depth.
	SyncOutput        bool         // Synchronized output (DEC mode 2026).
	UnicodeCore       bool         // Grapheme clustering (DEC mode 2027).
	KittyKeyboard     bool         // Kitty keyboard protocol support.
	KittyGraphics     bool         // Kitty graphics protocol support.
	ITerm2Graphics    bool         // iTerm2 inline image protocol support.
	Sixel             bool         // Sixel graphics support.
	RoundedCaps       bool         // Supports rounded cap glyphs.
	MouseSGR          bool         // Extended mouse coordinates past column 223 (SGR 1006).
	MouseShapes       bool         // Pointer cursor shapes (OSC 22).
	OSC52             bool         // Clipboard access (OSC 52).
	OSC8              bool         // Terminal hyperlinks (OSC 8).
	ColorSchemeNotify bool         // Light/dark color scheme change notifications (DEC mode 2031).
	GraphicsPinned    bool         // Graphics protocol explicitly selected by the environment.
	SyncHold          bool         // Requires synchronized output to remain active between frames.
	ColorKeyedGlyphs  bool         // Renders glyphs separately for each foreground/background color pair.
	NoInput           bool         // Terminal has no input stream, so capability queries cannot be sent.

	Foreground style.Color  // Terminal default foreground color, if known.
	Background style.Color  // Terminal default background color, if known.
	Scheme     style.Scheme // Terminal light or dark scheme, if known.
	Cell       image.Point  // Cell dimensions in pixels, if known.

	Name     string // Terminal name reported by the terminal.
	Probed   bool   // True if the terminal responded to capability probes.
	InVSCode bool   // True when running inside the VS Code integrated terminal.
	InTmux   bool   // True when running inside tmux.
	InScreen bool   // True when running inside GNU Screen.
	InSSH    bool   // True when running inside an SSH session.
}

// SupportsPixels reports whether the terminal supports Pixel Mode image
// protocols.
func (c Capabilities) SupportsPixels() bool {
	return session.CapsOf(c).Pixels()
}

// DetectCapabilities infers terminal capabilities from env, or from the current
// process environment if env is nil.
func DetectCapabilities(env []string) Capabilities {
	return session.CapsAs[Capabilities](session.Detect(env))
}

// Clock provides time and scheduling primitives for a [Root].
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) state.Cleanup // Schedules fn once after d.
	Every(d time.Duration, fn func()) state.Cleanup     // Schedules fn repeatedly every d.
}
