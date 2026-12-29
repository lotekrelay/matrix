// Package screen encodes painted frames into terminal escape sequences and text.
//
// A [Writer] tracks the terminal's current display state and diffs each [Frame]
// against it, emitting only changed cells, image updates, and caret changes.
// Managing terminal modes (such as entering or leaving the alternate screen) is
// the caller's responsibility; inform the writer of mode changes via [Writer.SetInline].
package screen

import (
	"image"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Profile specifies the color capability of a terminal. Colors outside the
// profile are mapped to the nearest supported color.
type Profile uint8

// Color profiles ordered from richest to plain text.
const (
	ProfileTrueColor Profile = iota // 24-bit RGB colors.
	ProfileANSI256                  // 256-color ANSI palette.
	ProfileANSI16                   // 16-color ANSI palette.
	ProfileNone                     // Styling attributes only, no colors.
	ProfilePlain                    // Plain text with no escape sequences.
)

// Graphics specifies the image protocol supported by a terminal.
type Graphics uint8

// Supported terminal graphics protocols.
const (
	GraphicsNone   Graphics = iota // No native graphics protocol.
	GraphicsKitty                  // Kitty graphics protocol.
	GraphicsSixel                  // Sixel graphics.
	GraphicsITerm2                 // iTerm2 inline images protocol.
)

// Terminal describes the capabilities and environment of a target terminal.
type Terminal struct {
	Profile       Profile
	Graphics      Graphics
	Sync          bool        // Supports synchronized output (DEC mode 2026).
	SyncHold      bool        // Requires synchronized output to stay open across frames.
	ScrollRegions bool        // Supports scroll regions (DECSTBM) for vertical row shifts.
	Links         bool        // Supports OSC 8 hyperlinks.
	Clusters      bool        // Renders grapheme clusters as single glyphs (DEC mode 2027).
	Repeat        bool        // Supports CSI REP character repetition.
	KeyedGlyphs   bool        // Rasterizes glyphs per (glyph, FG, BG) pair (e.g. xterm.js).
	Tmux          bool        // Running inside tmux; requires DCS passthrough for graphics.
	Screen        bool        // Running inside GNU Screen; erases ignore active background color.
	BG            style.Color // Known default terminal background color, or [style.NoColor].
	Cell          image.Point // Known cell size in pixels, or zero if unknown.
}

// Frame holds the cells, images, and caret for a single screen or inline render.
// [Writer] only reads Frame and does not retain references to image pixel buffers.
type Frame struct {
	// Cells is the cell grid below Images. Cell colors must be opaque and resolved.
	Cells  *graphics.Buffer
	Images []Image // Ordered back to front.
	Caret  Caret
	// NoScroll disables scroll-region detection for this frame, preventing
	// character-drawn graphics from being mistaken for scrolled text rows.
	NoScroll bool
}

// Caret describes the terminal text cursor state.
type Caret struct {
	Visible bool // Whether the cursor is shown; hidden if At is outside the frame.
	At      style.Point
	Shape   style.CaretShape
	Blink   bool
	Color   style.Color // Cursor color, or [style.NoColor] for the terminal's default.
}

// Writer diffs and encodes frames for a single terminal. Unless documented
// otherwise, Writer methods must be called from a single goroutine.
type Writer struct {
	term   Terminal
	now    func() time.Time
	inline bool

	mu    sync.Mutex      // Guards writes to front and concurrent reads from Screen.
	front graphics.Buffer // Last painted cells believed to be shown on the terminal.
	known bool            // True if the terminal content matches front.

	out      []byte      // Output buffer being assembled during Encode or Release.
	at       style.Point // Tracked cursor position; -1 on an axis means unknown. X == W means past the last column.
	pen      style.Ink   // Current terminal SGR and hyperlink state.
	penKnown bool        // True if SGR state (excluding hyperlink) is synchronized with pen.
	binds    uni.BindMemo
	colors   colorMemo
	pairs    map[pairKey]pairColors
	glyphs   glyphBudget

	back     graphics.Buffer // Target cells for the current frame.
	composed graphics.Buffer // Scratch buffer used when compositing images into cells.
	pixels   graphics.Framebuffer
	dirty    []bool // Per-row flag indicating back differs from front.
	votes    []uint8
	costs    []int32

	places    []place
	layers    [][]int32 // Per-row indices into places for z-stacking.
	spans     [][]span  // Per-row image column spans from the current and previous frames.
	runs      []span    // Written column spans on rows containing images.
	runStart  []int     // Starting index in runs for each row.
	kitty     kittyStore
	stamps    map[stamp]bool // Cell-resident images (Sixel/iTerm2) from the previous frame.
	newStamps map[stamp]bool // Cell-resident images for the current frame.
	restamp   bool
	stamped   []style.Rect

	caret      Caret // Last emitted caret state; shape and color persist while hidden.
	caretKnown bool  // True once cursor shape has been explicitly emitted.
	held       bool  // True while synchronized output remains open across frames.

	rows     int    // Height of the reserved inline region.
	reserved bool   // True once rows have been allocated on the terminal.
	above    []byte // Queued scrollback lines to flush above the inline region.

	// Atomic state read by HandOver from any goroutine.
	shared struct {
		term   atomic.Pointer[Terminal]
		live   atomic.Bool // True once at least one frame has been encoded.
		inline atomic.Bool // True when rendering in inline mode.
		parked atomic.Bool // True when the terminal's saved cursor marks the last inline row.
	}
}

// New returns a [Writer] configured for term. When inline is true, output renders
// inline below the shell prompt rather than on the alternate screen. If now is nil,
// [time.Now] is used.
func New(term Terminal, inline bool, now func() time.Time) *Writer {
	if now == nil {
		now = time.Now
	}
	w := &Writer{now: now, inline: inline}
	w.setTerminal(term)
	return w
}

// SetTerminal updates the target terminal capabilities, invalidating cached state
// as needed.
func (w *Writer) SetTerminal(term Terminal) {
	old := w.term
	if term == old {
		return
	}
	w.setTerminal(term)
	if term.Profile != old.Profile || term.Links != old.Links || term.BG != old.BG {
		w.known = false
	}
	w.restamp = true
}

func (w *Writer) setTerminal(term Terminal) {
	w.term = term
	w.shared.term.Store(&term)
	clear(w.pairs)
	w.colors = colorMemo{}
}

// Graphics returns the active image protocol. It returns [GraphicsNone] for
// [ProfilePlain] and for non-Sixel protocols in inline tmux sessions, where the
// outer terminal's cursor coordinates are unknown.
func (w *Writer) Graphics() Graphics {
	if w.term.Profile == ProfilePlain || w.inline && w.term.Tmux && w.term.Graphics != GraphicsSixel {
		return GraphicsNone
	}
	return w.term.Graphics
}

// ImageRows returns the number of rows from the top of a height-row frame that can
// display native images. Image portions below that row are rendered with cells.
func (w *Writer) ImageRows(height int) int {
	if w.Graphics() == GraphicsSixel {
		return max(height-1, 0) // Sixel leaves the cursor below the image, which would scroll on the last row.
	}
	return height
}

// Repaint forces the next frame to redraw all cells in place without re-uploading
// cached images.
func (w *Writer) Repaint() {
	w.known = false
}

// Invalidate discards all tracked terminal state, such as after yielding the
// terminal to another program. The next frame redraws all cells, re-uploads images,
// and in inline mode starts at the current cursor row.
func (w *Writer) Invalidate() {
	w.known, w.reserved = false, false
	w.rows, w.at = 0, style.Point{X: -1}
	w.caret, w.caretKnown = Caret{}, false
	w.shared.parked.Store(false)
	w.kitty.invalidate()
	w.restamp = true
}

// Resized notifies the writer that the terminal dimensions changed. The next frame
// redraws all cells and re-uploads images, reusing the existing inline region anchor
// in inline mode.
func (w *Writer) Resized() {
	w.known, w.reserved = false, false
	w.shared.parked.Store(false)
	w.kitty.invalidate()
	w.restamp = true
}

// SetInline switches between inline mode (true) and alternate-screen mode (false).
// Call it after [Writer.Release] and before encoding the next frame when switching
// screen modes.
func (w *Writer) SetInline(inline bool) {
	if inline != w.inline {
		w.inline = inline
		w.Invalidate()
	}
}

// Screen returns a snapshot copy of the cells currently displayed on the terminal.
// Screen is safe to call concurrently from any goroutine.
func (w *Writer) Screen() *graphics.Buffer {
	w.mu.Lock()
	defer w.mu.Unlock()
	return &graphics.Buffer{Size: w.front.Size, Cells: slices.Clone(w.front.Cells)}
}
