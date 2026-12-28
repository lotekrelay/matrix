package input

import (
	"image"
	"slices"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// LineFeed is a \n byte. A terminal in raw mode sends it for Ctrl+J, but text that something else has typed into the
// terminal ends its lines with it. So it is Ctrl+J, and Enter if nothing has an answer to that.
type LineFeed struct {
	Key *event.KeyEvent // Ctrl+J, with Alt if an escape byte came ahead of it.
}

// Enter returns the event for Enter to go on with if nothing has handled Key.
func (l LineFeed) Enter() *event.KeyEvent {
	enter := key(event.KeyEnter, l.Key.Mod&^event.ModCtrl)
	enter.TimeStamp = l.Key.TimeStamp
	return enter
}

// WindowFocus is the window of the terminal getting or losing the focus.
type WindowFocus struct {
	Focused bool
}

// Features that a terminal lists among its [DeviceAttributes].
const (
	AttributeSixel     = 4  // Sixel graphics.
	AttributeClipboard = 52 // Writing to the clipboard with OSC 52.
)

// DeviceAttributes is the reply to DA1, CSI c. Every terminal knows that query, so it marks the end of the replies to
// those sent ahead of it.
type DeviceAttributes struct {
	Level    int   // Conformance level, such as 62 for a VT220.
	Features []int // Numbers of the features it lists.
}

// Has reports whether the terminal lists feature.
func (d DeviceAttributes) Has(feature int) bool {
	return slices.Contains(d.Features, feature)
}

// ModeReport is the reply to DECRQM, CSI ? mode $ p.
type ModeReport struct {
	Mode   int        // Number of the DEC private mode.
	Status ModeStatus // What the terminal says of it.
}

// ModeStatus is the state of a mode.
type ModeStatus uint8

// States of a mode, by their numbers in the reply.
const (
	ModeUnknown   ModeStatus = iota // The terminal does not know the mode.
	ModeSet                         // It is on.
	ModeReset                       // It is off.
	ModeAlwaysSet                   // It is on and cannot be turned off.
	ModeNeverSet                    // It is off and cannot be turned on.
)

// Supported reports whether the mode is, or can be turned, on.
func (m ModeReport) Supported() bool {
	return m.Status == ModeSet || m.Status == ModeReset || m.Status == ModeAlwaysSet
}

// TerminalName is the reply to XTVERSION, CSI > 0 q.
type TerminalName struct {
	Text    string // All of the reply, such as "XTerm(388)", "tmux 3.5a" or "ghostty 1.2.0".
	Name    string // The name in it.
	Version string // The version in it, or "".
}

// KeyboardFlags is the reply to the query of the Kitty keyboard protocol, CSI ? u. A terminal without it sends none.
type KeyboardFlags struct {
	Flags int // The flags that are in effect.
}

// GraphicsReply is what a terminal says to a command of the Kitty graphics protocol.
type GraphicsReply struct {
	Image     uint32 // ID of the image that the command was for.
	Placement uint32 // ID of the placement, or 0.
	OK        bool   // Whether the command succeeded.
	Message   string // "OK", or the error, such as "ENOENT:Put command refers to non-existent image".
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

// ColorScheme is the reply to CSI ? 996 n. A terminal in DEC mode 2031 also sends it whenever the scheme changes.
type ColorScheme struct {
	Scheme style.Scheme // [style.Dark] or [style.Light].
}

// CellSize is the reply to CSI 16 t.
type CellSize struct {
	Pixels image.Point // Size of a cell, positive in both directions.
}

// CursorPosition is the reply to DSR 6, CSI 6 n.
type CursorPosition struct {
	style.Point // The cell, counted from 0.
}

// Clipboard is the reply to OSC 52 with a question mark.
type Clipboard struct {
	Text    string
	Primary bool // It is the text selected last rather than the clipboard.
}

// isReply reports whether m is something that only the terminal itself sends, never the keyboard or the mouse.
func isReply(m any) bool {
	switch m.(type) {
	case DeviceAttributes, ModeReport, TerminalName, KeyboardFlags, GraphicsReply, ForegroundColor, BackgroundColor,
		CursorColor, ColorScheme, CellSize, CursorPosition, Clipboard, pasteStart, overflow:
		return true
	}
	return false
}
