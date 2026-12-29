package input

import (
	"image"
	"slices"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// LineFeed represents a raw \n byte.
// Terminals in raw mode send \n for Ctrl+J, while automated input or pastes may use \n for line endings.
// Callers can dispatch Key as Ctrl+J and use [LineFeed.Enter] if unhandled.
type LineFeed struct {
	Key *event.KeyEvent // Ctrl+J key event, with ModAlt if preceded by ESC.
}

// Enter returns the equivalent Enter key event for callers that do not handle Ctrl+J.
func (l LineFeed) Enter() *event.KeyEvent {
	enter := key(event.KeyEnter, l.Key.Mod&^event.ModCtrl)
	enter.TimeStamp = l.Key.TimeStamp
	return enter
}

// WindowFocus reports that the terminal window gained or lost focus.
type WindowFocus struct {
	Focused bool
}

// Standard DA1 feature codes reported in [DeviceAttributes.Features].
const (
	AttributeSixel     = 4  // Sixel graphics.
	AttributeClipboard = 52 // OSC 52 clipboard access.
)

// DeviceAttributes is the reply to Primary Device Attributes (DA1, CSI c).
// Because all terminals answer DA1, it acts as a sentinel marking the end of earlier probe replies.
type DeviceAttributes struct {
	Level    int   // VT conformance level (for example, 62 for VT220).
	Features []int // Supported feature codes.
}

// Has reports whether d.Features contains feature.
func (d DeviceAttributes) Has(feature int) bool {
	return slices.Contains(d.Features, feature)
}

// ModeReport is the reply to DECRQM (CSI ? mode $ p).
type ModeReport struct {
	Mode   int        // DEC private mode number.
	Status ModeStatus // Reported mode status.
}

// ModeStatus is the state reported in a [ModeReport].
type ModeStatus uint8

// DECRPM mode status values matching the protocol numbers.
const (
	ModeUnknown   ModeStatus = iota // Mode is not recognized.
	ModeSet                         // Mode is enabled.
	ModeReset                       // Mode is disabled.
	ModeAlwaysSet                   // Mode is permanently enabled.
	ModeNeverSet                    // Mode is permanently disabled.
)

// Supported reports whether the mode is enabled or can be enabled.
func (m ModeReport) Supported() bool {
	return m.Status == ModeSet || m.Status == ModeReset || m.Status == ModeAlwaysSet
}

// TerminalName is the reply to XTVERSION (CSI > 0 q).
type TerminalName struct {
	Text    string // Full reply text, such as "XTerm(388)", "tmux 3.5a", or "ghostty 1.2.0".
	Name    string // Parsed terminal name.
	Version string // Parsed version string, or "".
}

// KeyboardFlags is the reply to the Kitty keyboard protocol query (CSI ? u).
type KeyboardFlags struct {
	Flags int // Active keyboard enhancement flags.
}

// GraphicsReply is the terminal's response to a Kitty graphics protocol command.
type GraphicsReply struct {
	Image     uint32 // Target image ID.
	Placement uint32 // Target placement ID, or 0.
	OK        bool   // True if the command succeeded.
	Message   string // "OK" or an error message such as "ENOENT:Put command refers to non-existent image".
}

// ForegroundColor is the reply to OSC 10.
type ForegroundColor struct {
	Color style.Color
}

// BackgroundColor is the reply to OSC 11.
type BackgroundColor struct {
	Color style.Color
}

// CursorColor is the reply to OSC 12.
type CursorColor struct {
	Color style.Color
}

// ColorScheme is the reply to CSI ? 996 n, and an unsolicited notification when DEC mode 2031 is enabled.
type ColorScheme struct {
	Scheme style.Scheme // [style.Dark] or [style.Light].
}

// CellSize is the reply to CSI 16 t.
type CellSize struct {
	Pixels image.Point // Cell dimensions in pixels (positive in both axes).
}

// CursorPosition is the reply to DSR 6 (CSI 6 n).
type CursorPosition struct {
	style.Point // Zero-based cursor coordinates.
}

// Clipboard is the reply to an OSC 52 query.
type Clipboard struct {
	Text    string
	Primary bool // True for the X11 primary selection; false for the clipboard.
}

// isReply reports whether m is a terminal-generated reply or parser directive rather than user input.
func isReply(m any) bool {
	switch m.(type) {
	case DeviceAttributes, ModeReport, TerminalName, KeyboardFlags, GraphicsReply, ForegroundColor, BackgroundColor,
		CursorColor, ColorScheme, CellSize, CursorPosition, Clipboard, pasteStart, overflow:
		return true
	}
	return false
}
