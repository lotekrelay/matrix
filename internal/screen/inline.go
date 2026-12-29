package screen

import (
	"strings"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/gfx"
	"github.com/lotekrelay/matrix/style"
)

// reserveRows adjusts the inline region below the prompt to match the current frame
// height, flushing any queued scrollback lines above the frame first.
func (w *Writer) reserveRows() {
	height := w.front.H
	if len(w.above) > 0 || !w.known || w.rows == 0 && height > 0 {
		if w.rows == 0 {
			w.out = append(w.out, '\r')
			w.at = style.Point{}
		} else {
			w.moveTo(0, 0, false)
		}
		w.setInk(style.Ink{})
		w.out = append(w.out, eraseBelow...)
		if len(w.above) > 0 {
			w.out = append(w.out, w.above...)
			w.above = w.above[:0]
			w.rows, w.kitty.moved, w.restamp = 0, true, true
		}
		if height > w.rows || !w.reserved {
			w.out = appendTimes(w.out, '\n', height-1)
			w.at.Y = max(height-1, 0)
		}
		w.setRows(height)
		w.known = false
		clear(w.front.Cells)
		return
	}
	switch {
	case height > w.rows:
		w.moveTo(0, w.rows-1, false)
		w.setInk(style.Ink{})
		w.out = appendTimes(w.out, '\n', height-w.rows)
		w.at.Y = height - 1
	case height < w.rows:
		w.moveTo(0, height, false)
		w.setInk(style.Ink{})
		w.out = append(w.out, eraseBelow...)
	default:
		return
	}
	w.setRows(height)
}

func (w *Writer) setRows(n int) {
	w.rows, w.reserved = n, true
	w.shared.inline.Store(true)
	w.shared.parked.Store(false)
}

// park moves to the last inline row and saves the cursor position so [Writer.HandOver]
// can locate the end of the frame. When caret is false, the cursor remains parked there.
func (w *Writer) park(caret bool) {
	saved := w.shared.parked.Load()
	if saved && caret || w.rows == 0 {
		return
	}
	w.moveTo(0, w.rows-1, false)
	if !saved {
		w.out = append(w.out, saveCursor...)
		w.shared.parked.Store(true)
	}
}

// Print queues text to be printed above the inline region on the next frame, where
// it persists in terminal scrollback. text may contain newlines and SGR or OSC 8
// hyperlink escape sequences, and a trailing newline is appended. Print is a no-op
// outside inline mode.
func (w *Writer) Print(text string) {
	if !w.inline {
		return
	}
	var ink style.Ink
	for line := range strings.SplitSeq(text, "\n") {
		w.printLine(line, &ink)
	}
}

// PrintFrame queues f's rendered rows to be printed above the inline region on the
// next frame, like [Writer.Print]. Native terminal images are rendered into cells.
// PrintFrame is a no-op outside inline mode.
func (w *Writer) PrintFrame(f *Frame) {
	if !w.inline {
		return
	}
	eol := "\r\n"
	if w.term.Profile == ProfilePlain {
		eol = "\n"
	}
	w.above = printFrame(w.above, f, w.term, eol)
}

// HandOver appends emergency terminal restoration sequences to dst for use when
// the owning goroutine is blocked and cannot call [Writer.Release]. HandOver is
// safe to call concurrently from any goroutine, after which w must not be used.
func (w *Writer) HandOver(dst []byte) []byte {
	term := *w.shared.term.Load()
	if term.Profile == ProfilePlain || !w.shared.live.Load() {
		return dst
	}
	if w.shared.parked.Load() {
		dst = append(dst, restoreCursor...)
	}
	dst = append(dst, resetInk...)
	if w.shared.inline.Load() {
		dst = append(dst, "\r\n"...)
	}
	start := len(dst)
	for i := range w.kitty.sent.Load() {
		dst = gfx.AppendKittyDelete(dst, firstImageID+i)
	}
	if term.Tmux && len(dst) > start {
		dst = gfx.WrapTmux(dst, start)
	}
	dst = append(dst, resetColor+resetShape+showCursor...)
	if term.Sync {
		dst = append(dst, endSync...)
	}
	return dst
}

// inkAt normalizes ink for visible text under the terminal's color profile.
func (w *Writer) inkAt(ink style.Ink) style.Ink {
	letter := [1]graphics.Cell{{Text: "a", Width: 1, Ink: ink}}
	return w.look(letter[:], 0).Ink
}

// printLine encodes a single scrollback line into w.above, updating ink across lines.
func (w *Writer) printLine(line string, ink *style.Ink) {
	plain := w.term.Profile == ProfilePlain
	var pen style.Ink
	for line != "" {
		var tok ansi.Token
		tok, line = ansi.Next(line)
		switch {
		case tok.Kind == ansi.SGR:
			ansi.ApplySGR(ink, tok.Arg)
		case tok.Kind == ansi.Link:
			ink.Link = tok.Arg
		case tok.Kind == ansi.Text, tok.Raw == "\t":
			if next := w.inkAt(*ink); !plain && next != pen {
				w.above = ansi.AppendInk(w.above, pen, next)
				pen = next
			}
			w.above = append(w.above, tok.Raw...)
		}
	}
	if plain {
		w.above = append(w.above, '\n')
		return
	}
	w.above = ansi.AppendInk(w.above, pen, style.Ink{})
	w.above = append(w.above, "\r\n"...)
}
