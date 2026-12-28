// Package screen turns painted frames into what a terminal has to be sent to show them.
//
// A [Writer] keeps a copy of what the terminal shows, and encodes each [Frame] as the difference to it: the cells that
// have changed, the images, and the caret. It only draws. Entering and leaving the modes of the terminal, such as the
// alternate screen, is up to the caller, who tells the writer with [Writer.SetInline].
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

// Profile is which colors a terminal can show. For any other it gets the nearest one.
type Profile uint8

// Color profiles.
const (
	ProfileTrueColor Profile = iota // All colors.
	ProfileANSI256                  // The palette of 256 colors.
	ProfileANSI16                   // The first 16 colors of it.
	ProfileNone                     // No colors, but bold and the like.
	ProfilePlain                    // Text without any escape sequences.
)

// Graphics is how a terminal takes images.
type Graphics uint8

// Graphics protocols.
const (
	GraphicsNone   Graphics = iota // It takes none.
	GraphicsKitty                  // The Kitty graphics protocol.
	GraphicsSixel                  // Sixel.
	GraphicsITerm2                 // Inline images of iTerm2.
)

// Terminal is what a terminal can do, and what is known about it.
type Terminal struct {
	Profile       Profile
	Graphics      Graphics
	Sync          bool        // Synchronized output, DEC mode 2026.
	SyncHold      bool        // Needs synchronized output kept open between frames.
	ScrollRegions bool        // Rows that have moved may be moved by scrolling a part of the screen.
	Links         bool        // Hyperlinks, OSC 8.
	Clusters      bool        // Draws a grapheme cluster as one character, as in DEC mode 2027.
	Repeat        bool        // Repeats a character, REP.
	KeyedGlyphs   bool        // Draws a glyph anew for every pair of colors.
	Tmux          bool        // Is tmux, which passes graphics on to the terminal outside of it.
	Screen        bool        // Is GNU Screen, which erases without a background color.
	BG            style.Color // Its own background, if that is known.
	Cell          image.Point // Size of a cell in pixels, if that is known.
}

// Frame is everything that the screen, or the part of it below the prompt, is to show. The writer only reads it, and
// keeps the pixels of no image.
type Frame struct {
	// Cells are the cells below the images. Their colors have to be opaque, and not to depend on the scheme.
	Cells  *graphics.Buffer
	Images []Image // From the back to the front.
	Caret  Caret
	// NoScroll says that no text has moved since the last frame, so that the writer does not mistake pictures drawn
	// with characters for rows that have.
	NoScroll bool
}

// Caret is the text caret.
type Caret struct {
	Visible bool // Whether there is one. Outside of the frame there is not.
	At      style.Point
	Shape   style.CaretShape
	Blink   bool
	Color   style.Color // Not set, it is the terminal's own.
}

// Writer encodes frames for one terminal. Only one goroutine may use it, but for the methods that say otherwise.
type Writer struct {
	term   Terminal
	now    func() time.Time
	inline bool

	mu    sync.Mutex      // Held to change front, or to read it from elsewhere.
	front graphics.Buffer // The cells that the terminal shows, as they were painted.
	known bool            // Whether it does show them.

	out      []byte      // The output so far, while there is some being encoded.
	at       style.Point // Where the cursor is, each -1 if not known. Column W is that after the last character.
	pen      style.Ink   // What characters are printed in, as the terminal was told.
	penKnown bool        // Whether that is known, other than the link.
	binds    uni.BindMemo
	colors   colorMemo
	pairs    map[pairKey]pairColors
	glyphs   glyphBudget

	back     graphics.Buffer // The cells to show.
	composed graphics.Buffer // The memory for back if some images have to be drawn with cells.
	pixels   graphics.Framebuffer
	dirty    []bool // By row, whether back differs from front.
	votes    []uint8
	costs    []int32

	places    []place
	layers    [][]int32 // By row, the places in it.
	spans     [][]span  // By row, the columns of the images in this frame and in the last.
	runs      []span    // Columns that were written to in rows with images, row by row.
	runStart  []int     // By row, where its columns begin in runs.
	kitty     kittyStore
	stamps    map[stamp]bool // Images that are in the cells of the terminal.
	newStamps map[stamp]bool // Those that are to be there.
	restamp   bool
	stamped   []style.Rect

	caret      Caret // The caret as the terminal has it. Its shape and color stay when it is hidden.
	caretKnown bool  // Whether the terminal has been told the shape.
	held       bool  // Whether synchronized output is open between frames.

	rows     int    // Rows below the prompt that the program has.
	reserved bool   // Whether they are all sure to be there.
	above    []byte // Encoded lines to print above them.

	// What HandOver needs, which reads it from another goroutine.
	shared struct {
		term   atomic.Pointer[Terminal]
		live   atomic.Bool // Something has been drawn.
		inline atomic.Bool // It has been drawn below the prompt.
		parked atomic.Bool // The terminal has saved the last row of it as the position of the cursor.
	}
}

// New returns a writer for term. It draws on the alternate screen, or below the prompt if inline is true. The time is
// taken from now, or from the system if that is nil.
func New(term Terminal, inline bool, now func() time.Time) *Writer {
	if now == nil {
		now = time.Now
	}
	w := &Writer{now: now, inline: inline}
	w.setTerminal(term)
	return w
}

// SetTerminal changes what the terminal can do.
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

// Graphics returns how images are shown at present. That is GraphicsNone below the prompt in tmux, where nobody knows
// where on the outer terminal they would have to be.
func (w *Writer) Graphics() Graphics {
	if w.term.Profile == ProfilePlain || w.inline && w.term.Tmux && w.term.Graphics != GraphicsSixel {
		return GraphicsNone
	}
	return w.term.Graphics
}

// ImageRows returns how many rows of a frame of height rows can have images, counted from the top. What images show
// below is drawn with cells.
func (w *Writer) ImageRows(height int) int {
	if w.Graphics() == GraphicsSixel {
		return max(height-1, 0) // The cursor ends up below an image, which would scroll the screen.
	}
	return height
}

// Repaint has the next frame drawn in full, at the same place. The images are taken to be still there.
func (w *Writer) Repaint() {
	w.known = false
}

// Invalidate forgets everything about the terminal, such as after another program has had it. The next frame is drawn
// in full with its images sent again, and below the prompt it begins in the row that the cursor is in.
func (w *Writer) Invalidate() {
	w.known, w.reserved = false, false
	w.rows, w.at = 0, style.Point{X: -1}
	w.caret, w.caretKnown = Caret{}, false
	w.shared.parked.Store(false)
	w.kitty.invalidate()
	w.restamp = true
}

// Resized tells the writer that the terminal has another size, after which nobody knows what it shows. The next frame
// is drawn in full with its images sent again. Below the prompt it takes the place of the last one.
func (w *Writer) Resized() {
	w.known, w.reserved = false, false
	w.shared.parked.Store(false)
	w.kitty.invalidate()
	w.restamp = true
}

// SetInline has the writer draw below the prompt, or on the alternate screen. It is called when the terminal has
// switched from one to the other, after [Writer.Release] and before the next frame.
func (w *Writer) SetInline(inline bool) {
	if inline != w.inline {
		w.inline = inline
		w.Invalidate()
	}
}

// Screen returns a copy of the cells that the terminal shows. Any goroutine can call it.
func (w *Writer) Screen() *graphics.Buffer {
	w.mu.Lock()
	defer w.mu.Unlock()
	return &graphics.Buffer{Size: w.front.Size, Cells: slices.Clone(w.front.Cells)}
}
