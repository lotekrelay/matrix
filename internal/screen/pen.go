package screen

import (
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Escape sequences without parameters.
const (
	beginSync     = "\x1b[?2026h"
	endSync       = "\x1b[?2026l"
	hideCursor    = "\x1b[?25l"
	showCursor    = "\x1b[?25h"
	saveCursor    = "\x1b7"
	restoreCursor = "\x1b8"
	home          = "\x1b[H"
	resetInk      = "\x1b[0m"
	resetShape    = "\x1b[0 q"
	resetColor    = "\x1b]112\a"
	resetMargins  = "\x1b[r"
	eraseLine     = "\x1b[K" // From the cursor on.
	eraseBelow    = "\x1b[J" // From the cursor on, with all rows below.
	wrapOff       = "\x1b[?7l"
	wrapOn        = "\x1b[?7h"
)

const replacement = "\uFFFD"

// appendCSI appends a control sequence with one parameter, which is left out if it is 1.
func appendCSI(buf []byte, n int, final byte) []byte {
	buf = append(buf, "\x1b["...)
	if n != 1 {
		buf = strconv.AppendInt(buf, int64(n), 10)
	}
	return append(buf, final)
}

// appendPosition appends what moves the cursor to column x of row y of the screen.
func appendPosition(buf []byte, x, y int) []byte {
	buf = append(buf, "\x1b["...)
	if y > 0 || x > 0 {
		buf = strconv.AppendInt(buf, int64(y)+1, 10)
	}
	if x > 0 {
		buf = append(buf, ';')
		buf = strconv.AppendInt(buf, int64(x)+1, 10)
	}
	return append(buf, 'H')
}

func appendTimes(buf []byte, c byte, n int) []byte {
	for range n {
		buf = append(buf, c)
	}
	return buf
}

// moveTo moves the cursor by the shortest way. With settle it is moved to the column even if it is there already, so
// that the terminal does not join what is printed next with what it has printed last.
func (w *Writer) moveTo(x, y int, settle bool) {
	if !settle && w.at == (style.Point{X: x, Y: y}) {
		return
	}
	var memory [32]byte
	steps := memory[:0]
	if w.at.Y >= 0 {
		steps = w.appendSteps(steps, x, y, settle)
	}
	start := len(w.out)
	if !w.inline {
		w.out = appendPosition(w.out, x, y)
	}
	if w.inline || w.at.Y >= 0 && len(steps) < len(w.out)-start {
		w.out = append(w.out[:start], steps...)
	}
	w.at = style.Point{X: x, Y: y}
}

// appendSteps appends what moves the cursor relative to the row that it is in.
func (w *Writer) appendSteps(buf []byte, x, y int, settle bool) []byte {
	const fewSteps = 3 // As many as a sequence with a parameter would take.
	switch down := y - w.at.Y; {
	case down > fewSteps:
		buf = appendCSI(buf, down, 'B')
	case down > 0:
		buf = appendTimes(buf, '\n', down)
	case down < 0:
		buf = appendCSI(buf, -down, 'A')
	}
	from := w.at.X
	known := from >= 0 && from < w.front.W // After the last column, terminals do not agree on where it is.
	switch {
	case x == 0 && (from != 0 || settle):
		return append(buf, '\r')
	case known && from == x && !settle:
		return buf
	case known && from < x && !settle:
		return appendCSI(buf, x-from, 'C')
	case known && from > x && from-x <= fewSteps && !settle:
		return appendTimes(buf, '\b', from-x)
	}
	return appendCSI(buf, x+1, 'G')
}

// setInk makes ink what the terminal prints in.
func (w *Writer) setInk(ink style.Ink) {
	if w.penKnown {
		if ink != w.pen {
			w.out = ansi.AppendInk(w.out, w.pen, ink)
			w.pen = ink
		}
		return
	}
	if ink.Link != w.pen.Link {
		w.out = ansi.AppendLink(w.out, "", ink.Link)
	}
	w.pen, w.penKnown = ink, true
	ink.Link = ""
	start := len(w.out)
	if w.out = ansi.AppendInk(w.out, style.Ink{}, ink); len(w.out) == start {
		w.out = append(w.out, resetInk...)
		return
	}
	w.out = slices.Insert(w.out, start+len("\x1b["), '0', ';')
}

// glyph is what is known about the text of a cell.
type glyph struct {
	text  string
	drawn int  // Cells that the terminal takes to draw it.
	sure  bool // Whether all terminals agree on that.
	binds bool // Whether it can join with what is printed before it.
}

// glyphOf returns what to print for a cell that is width cells wide.
func (w *Writer) glyphOf(text string, width int) glyph {
	if len(text) <= 1 {
		if text == "" {
			return glyph{text: " ", drawn: 1, sure: true}
		}
		if c := text[0]; c < 0x20 || c >= 0x7f {
			return glyph{text: replacement, drawn: 1}
		}
		return glyph{text: text, drawn: 1, sure: true}
	}
	r, size := utf8.DecodeRuneInString(text)
	if size < len(text) {
		if !ansi.IsClean(text, "") {
			return glyph{text: replacement, drawn: 1}
		}
		return glyph{text: text, drawn: w.drawnWidth(text), binds: w.binds.Binds(r)}
	}
	if r < 0xa0 || r == utf8.RuneError {
		return glyph{text: replacement, drawn: 1}
	}
	g := glyph{text: text, drawn: width, binds: w.binds.Binds(r)}
	g.sure = !g.binds && (width == 1 && isSurelyNarrow(r) || width == 2 && isSurelyWide(r))
	return g
}

// isSurelyNarrow reports whether no terminal takes two cells for r, which should take one. They do not agree on emoji.
func isSurelyNarrow(r rune) bool {
	return (r < 0x2600 || r > 0x27bf) && (r < 0x1f000 || r >= 0x1fb00 && r <= 0x1fbff)
}

// isSurelyWide reports whether every terminal takes two cells for r, as for the characters of Chinese, Japanese and
// Korean.
func isSurelyWide(r rune) bool {
	return r >= 0x3041 && r <= 0x30ff || r >= 0x3400 && r <= 0x4dbf || r >= 0x4e00 && r <= 0x9fff ||
		r >= 0xac00 && r <= 0xd7a3 || r >= 0xff01 && r <= 0xff60
}

// drawnWidth returns how many cells the terminal takes for a cluster of several characters. One that does not join
// them draws each on its own.
func (w *Writer) drawnWidth(cluster string) int {
	if w.term.Clusters {
		return uni.Width(cluster)
	}
	n := 0
	for i, r := range cluster {
		switch {
		case r < utf8.RuneSelf:
			n++
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf), r >= 0x1160 && r < 0x1200:
		case r >= 0x1f3fb && r <= 0x1f3ff: // The skin tones are emoji of their own.
			n += 2
		default:
			n += max(uni.Width(cluster[i:i+utf8.RuneLen(r)]), 1)
		}
	}
	return n
}
