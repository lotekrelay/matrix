package screen

import (
	"slices"
	"time"

	"github.com/lotekrelay/matrix/style"
)

// Encode appends to dst what has the terminal show f in place of the last frame, or nothing if it does already. The
// terminal has to get all of it before anything else that the writer returns; if it does not, call [Writer.Invalidate].
//
// If more is true, some cells look different for now, to spare the terminal. The next frame is to be encoded soon then,
// also if nothing has changed.
func (w *Writer) Encode(dst []byte, f *Frame) (out []byte, more bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	base := len(dst)
	w.out = dst
	defer func() { w.out = nil }()
	w.heal(now)
	w.arrange(f, now)
	w.fit()
	if w.term.Profile == ProfilePlain {
		w.encodePlain()
		return w.out, false
	}
	w.shared.live.Store(true)

	hold := w.term.Sync && w.term.SyncHold
	if w.term.Sync && !hold && !w.held {
		w.out = append(w.out, beginSync...)
	}
	hidden := !w.known || w.caret.Visible
	if hidden {
		w.out = append(w.out, hideCursor...)
	}
	start := len(w.out)

	w.penKnown = false
	w.at.X = -1
	if !w.inline {
		w.at.Y = -1
	}
	w.matchStamps()
	if w.inline {
		w.reserveRows()
	} else if !w.known {
		w.setInk(style.Ink{})
		w.out = append(w.out, home...)
		w.at = style.Point{}
		fill(w.front.Cells, unknown)
	}
	if !w.known {
		w.kitty.moved, w.restamp = true, true
		w.known = true
	}
	more = w.drawCells(f.NoScroll, now)
	if w.pen.Link != "" {
		ink := w.pen
		ink.Link = ""
		w.setInk(ink)
	}
	if len(w.places) > 0 || len(w.kitty.shown) > 0 || w.kitty.active() {
		w.drawKitty(now)
	}
	if len(w.newStamps) > 0 {
		w.drawStamps()
	}
	w.stamps, w.newStamps = w.newStamps, w.stamps
	w.restamp = false

	drawn := len(w.out) > start
	if !drawn {
		w.out, hidden = w.out[:base], false
	}
	w.drawCaret(&f.Caret, drawn, hidden)
	if len(w.out) == base && w.held == hold {
		return w.out, more
	}
	switch {
	case hold:
		w.out = append(w.out, endSync+beginSync...)
	case w.held, w.term.Sync && drawn:
		w.out = append(w.out, endSync...)
	}
	w.held = hold
	return w.out, more
}

// fit gives front the size of back. Below the prompt, a frame with the same width keeps the rows that it has.
func (w *Writer) fit() {
	if w.front.Size == w.back.Size {
		return
	}
	if !w.inline || w.front.W != w.back.W {
		w.known = false
	}
	all := w.back.W * w.back.H
	kept := min(len(w.front.Cells), all)
	w.front.Cells = slices.Grow(w.front.Cells[:kept], all-kept)[:all]
	clear(w.front.Cells[kept:])
	w.front.Size = w.back.Size
}

// drawCells sends the cells that have changed. It reports whether it has held some back.
func (w *Writer) drawCells(noScroll bool, now time.Time) (held bool) {
	w.findImages()
	w.findDirty()
	if w.term.ScrollRegions && !w.inline && !noScroll {
		w.scrollRows()
	}
	if w.keyed() && w.term.Profile == ProfileTrueColor {
		w.glyphs.begin(now)
	}
	for y, dirty := range w.dirty {
		if len(w.runStart) > 0 {
			w.runStart[y] = len(w.runs)
		}
		if dirty && w.drawRow(y) {
			held = true
		}
	}
	if len(w.runStart) > 0 {
		w.runStart[len(w.dirty)] = len(w.runs)
	}
	return held
}

// drawCaret puts the cursor where it belongs. If cells have been drawn it is somewhere else, and it is hidden if hidden
// is true.
func (w *Writer) drawCaret(caret *Caret, drawn, hidden bool) {
	next := *caret
	next.Visible = caret.Visible && style.Rect{Size: w.front.Size}.Contains(caret.At)
	next.Color = style.NoColor
	if next.Visible {
		if next.Shape == style.CaretAuto {
			next.Shape = style.CaretBlock
		}
		if w.term.Profile != ProfileNone && w.color(caret.Color) != style.NoColor {
			next.Color = caret.Color
		}
	}
	if drawn && w.inline {
		w.park(next.Visible)
	}
	if next.Color != w.caret.Color {
		if next.Color == style.NoColor {
			w.out = append(w.out, resetColor...)
		} else {
			w.out = append(w.out, "\x1b]12;"...)
			w.out = append(w.out, next.Color.Hex()...)
			w.out = append(w.out, '\a')
		}
	}
	if !next.Visible {
		if w.caret.Visible && !hidden {
			w.out = append(w.out, hideCursor...)
		}
		w.caret.Visible, w.caret.Color = false, next.Color
		return
	}
	if !w.caretKnown || next.Shape != w.caret.Shape || next.Blink != w.caret.Blink {
		n := byte('2')
		switch next.Shape {
		case style.CaretUnderline:
			n = '4'
		case style.CaretBar:
			n = '6'
		}
		if next.Blink {
			n--
		}
		w.out = append(w.out, '\x1b', '[', n, ' ', 'q')
		w.caretKnown = true
	}
	if drawn || !w.caret.Visible || next.At != w.caret.At {
		w.moveTo(next.At.X, next.At.Y, false)
	}
	if hidden || !w.caret.Visible {
		w.out = append(w.out, showCursor...)
	}
	w.caret = next
}

// encodePlain prints all rows again if any text has changed, for output that is no terminal.
func (w *Writer) encodePlain() {
	changed := !w.known || len(w.above) > 0
	for i := range w.back.Cells {
		if w.back.Cells[i].Text != w.front.Cells[i].Text {
			changed = true
			break
		}
	}
	copy(w.front.Cells, w.back.Cells)
	w.known = true
	w.out = append(w.out, w.above...)
	w.above = w.above[:0]
	if changed && len(w.back.Cells) > 0 {
		w.printRows(&w.back, "\n")
	}
}

// Release appends to dst what gives the terminal back, at the end or before another program has it: the images are
// deleted, and the cursor and its look are as they were. Below the prompt, the last frame stays above the cursor, or is
// erased if erase is true. The next frame is drawn in full.
func (w *Writer) Release(dst []byte, erase bool) []byte {
	if !w.shared.live.Swap(false) {
		return dst
	}
	w.out = dst
	defer func() { w.out = nil }()
	if w.held {
		w.held = false
		w.out = append(w.out, endSync...)
	}
	w.penKnown = false
	w.setInk(style.Ink{})
	w.freeKitty()
	if w.inline && w.rows > 0 {
		if erase {
			w.moveTo(0, 0, false)
			w.out = append(w.out, eraseBelow...)
		} else {
			w.moveTo(0, w.rows-1, false)
			w.out = append(w.out, "\r\n"...)
		}
	}
	if w.caret.Color != style.NoColor {
		w.out = append(w.out, resetColor...)
	}
	if w.caretKnown {
		w.out = append(w.out, resetShape...)
	}
	w.out = append(w.out, showCursor...)
	w.shared.inline.Store(false)
	w.Invalidate()
	clear(w.stamps)
	return w.out
}
