package screen

import (
	"strings"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/gfx"
	"github.com/lotekrelay/matrix/style"
)

// reserveRows makes room for the frame below the prompt, or takes away what it no longer needs. What is to be printed
// above it comes first.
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

// park has the terminal save the position of the last row, so that whoever has to give the terminal back finds the end
// of the frame. Without a caret the cursor stays there.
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

// Print adds text to what the next frame below the prompt prints above itself, where it stays in the scrollback. It
// ends with a new line, can have more of them, and can have the escape sequences of colors, attributes and links. On
// the alternate screen it does nothing.
func (w *Writer) Print(text string) {
	if !w.inline {
		return
	}
	var ink style.Ink
	for line := range strings.SplitSeq(text, "\n") {
		w.printLine(line, &ink)
	}
}

// PrintFrame is [Writer.Print] for the rows of f, which have no images from the terminal.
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

// HandOver appends to dst what gives the terminal to the shell when the goroutine that uses w is stuck, and cannot call
// [Writer.Release]. Any goroutine can call it, but w is of no use afterwards.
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

// inkAt returns ink as the terminal gets it for text.
func (w *Writer) inkAt(ink style.Ink) style.Ink {
	letter := [1]graphics.Cell{{Text: "a", Width: 1, Ink: ink}}
	return w.look(letter[:], 0).Ink
}

// printLine encodes a line to be printed above the frame. The ink at its end is that of the next one.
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
