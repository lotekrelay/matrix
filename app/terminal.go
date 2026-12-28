package app

import (
	"errors"
	"io"
	"os"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Terminal sentinel errors.
var (
	ErrNoClipboard   = errors.New("app: terminal has no clipboard access")
	ErrInputSignaled = errors.New("app: input ended by a termination signal")
)

// ColorProfile selects the ANSI color output fidelity tier.
type ColorProfile uint8

// Terminal color profiles.
const (
	ProfileTrueColor ColorProfile = iota // 24-bit RGB SGR color output.
	ProfileANSI256                       // 256-color indexed SGR output.
	ProfileANSI16                        // 16-color standard ANSI output.
	ProfileNone                          // Monochrome output without color escapes.
	ProfilePlain                         // Plain text output without escape sequences.
)

// Capabilities describes detected or probed terminal features and cell geometry.
type Capabilities struct {
	ColorProfile      ColorProfile // Active color fidelity tier.
	SyncOutput        bool         // Supports DEC mode 2026 synchronized output.
	UnicodeCore       bool         // Supports DEC mode 2027 grapheme clustering.
	KittyKeyboard     bool         // Supports Kitty keyboard enhancement protocol.
	KittyGraphics     bool         // Supports Kitty graphics protocol.
	ITerm2Graphics    bool         // Supports iTerm2 inline images.
	Sixel             bool         // Supports DEC Sixel graphics.
	RoundedCaps       bool         // Supports rounded pill end-cap glyphs.
	MouseSGR          bool         // Supports SGR 1006 extended mouse coordinates.
	MouseShapes       bool         // Supports OSC 22 CSS mouse pointer shapes.
	OSC52             bool         // Supports OSC 52 clipboard sequences.
	OSC8              bool         // Supports OSC 8 clickable hyperlinks.
	ColorSchemeNotify bool         // Supports DEC mode 2031 color-scheme notifications.
	GraphicsPinned    bool         // Graphics mode was pinned explicitly via environment.
	SyncHold          bool         // Keep DEC 2026 sync open across frames for host quirk compatibility.
	ColorKeyedGlyphs  bool         // Terminal glyph atlas keys entries by color pair.
	NoInput           bool         // No input stream is attached; suppress queries.

	ForegroundColor  style.Color // Probed OSC 10 terminal foreground color.
	HasForeground    bool        // True when ForegroundColor was detected.
	BackgroundColor  style.Color // Probed OSC 11 terminal background color.
	HasBackground    bool        // True when BackgroundColor or polarity was detected.
	BackgroundIsDark bool        // True when the terminal background is dark.

	CellWidthPx  int    // Terminal cell width in pixels, or 0 if unknown.
	CellHeightPx int    // Terminal cell height in pixels, or 0 if unknown.
	TerminalName string // Terminal identification string from XTVERSION.
	Probed       bool   // True after startup probing received a response.

	InVSCode bool // Running inside VS Code integrated terminal.
	InTmux   bool // Running inside tmux.
	InScreen bool // Running inside GNU Screen.
	InSSH    bool // Running over an SSH session.
}

// SupportsPixels reports whether the terminal supports any native pixel graphics protocol.
func (c Capabilities) SupportsPixels() bool {
	panic("not implemented")
}

// DetectCapabilities infers conservative terminal [Capabilities] from env (or process env when nil).
func DetectCapabilities(env []string) Capabilities {
	panic("not implemented")
}

// Terminal abstracts raw terminal I/O, sizing, resize notifications, title, and clipboard access.
type Terminal interface {
	io.Reader
	io.Writer
	EnterRaw() error
	Restore() error
	Size() (width, height int, err error)
	ResizeCh() <-chan event.ResizeEvent
	ColorProfile() ColorProfile
	SetTitle(title string) error
	CopyClipboard(text string) error
	Close() error
}

// CapabilityNegotiator is an optional [Terminal] extension storing negotiated [Capabilities].
type CapabilityNegotiator interface {
	Capabilities() Capabilities
	ApplyCapabilities(Capabilities)
}

// TerminalModes bundles declarative terminal modes applied by a [ModeSetter].
type TerminalModes struct {
	AltScreen      bool              // Enter alternate screen buffer.
	Mouse          element.MouseMode // Active mouse tracking mode.
	BracketedPaste bool              // Enable DEC mode 2004 bracketed paste.
	FocusReporting bool              // Enable DEC mode 1004 window focus reporting.
	KittyKeyboard  int               // Kitty keyboard enhancement bitmask.
}

// ModeSetter is an optional [Terminal] extension that emits terminal mode sequences directly.
type ModeSetter interface {
	SetModes(TerminalModes)
}

// TerminalReleaser is an optional [Terminal] extension supporting [Root.ReleaseTerminal] and [Root.Exec].
type TerminalReleaser interface {
	PauseInput()
	ResumeInput()
	TTYFiles() (in, out *os.File)
}

// EventReader is an optional [Terminal] extension supplying structured events alongside raw bytes.
type EventReader interface {
	ReadEvents() []event.Event
}

// ClipboardReader is an optional [Terminal] extension providing direct synchronous clipboard reads.
type ClipboardReader interface {
	ReadClipboard() (string, error)
}

// OpenTTY wraps caller-owned TTY files in the platform-native raw [Terminal] backend.
func OpenTTY(in, out *os.File) (Terminal, error) {
	panic("not implemented")
}
