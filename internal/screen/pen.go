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

// Parameterless ANSI/DEC escape sequences.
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
	eraseLine     = "\x1b[K" // Erase from cursor to end of line.
	eraseBelow    = "\x1b[J" // Erase from cursor to end of screen.
	wrapOff       = "\x1b[?7l"
	wrapOn        = "\x1b[?7h"
)

const replacement = "\uFFFD"

// appendCSI appends a single-parameter CSI sequence, omitting n when it equals the default 1.
func appendCSI(buf []byte, n int, final byte) []byte {
	buf = append(buf, "\x1b["...)
	if n != 1 {
		buf = strconv.AppendInt(buf, int64(n), 10)
	}
	return append(buf, final)
}

// appendPosition appends a CUP sequence moving the cursor to 0-based column x, row y.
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

// moveTo emits the shortest cursor movement to (x, y). When settle is true, it
// forces an explicit column move even if already at x so the terminal does not
// combine the next rune with the preceding cell.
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

// appendSteps appends relative vertical and horizontal cursor movement from w.at to (x, y).
func (w *Writer) appendSteps(buf []byte, x, y int, settle bool) []byte {
	const fewSteps = 3 // Max single-byte steps before a CSI parameter sequence is shorter.
	switch down := y - w.at.Y; {
	case down > fewSteps:
		buf = appendCSI(buf, down, 'B')
	case down > 0:
		buf = appendTimes(buf, '\n', down)
	case down < 0:
		buf = appendCSI(buf, -down, 'A')
	}
	from := w.at.X
	known := from >= 0 && from < w.front.W // Terminals disagree on cursor column after writing the last column.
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

// setInk emits the SGR and OSC 8 sequences needed to change the terminal pen to ink.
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

// glyph describes the sanitized output text and cursor-advance properties of a cell.
type glyph struct {
	text  string
	drawn int  // Columns the terminal advances when printing text.
	sure  bool // True if terminals agree on drawn width.
	binds bool // True if text may combine with the preceding character.
}

// glyphOf sanitizes text and computes its terminal rendering width for a cell of
// the given layout width.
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

// isSurelyNarrow reports whether r is reliably 1 column wide across terminals
// (excluding emoji and symbols whose rendered width varies).
func isSurelyNarrow(r rune) bool {
	return (r < 0x2600 || r > 0x27bf) && (r < 0x1f000 || r >= 0x1fb00 && r <= 0x1fbff)
}

// isSurelyWide reports whether r is reliably 2 columns wide across terminals
// (CJK ideographs, Kana, Hangul, and fullwidth forms).
func isSurelyWide(r rune) bool {
	return r >= 0x3041 && r <= 0x30ff || r >= 0x3400 && r <= 0x4dbf || r >= 0x4e00 && r <= 0x9fff ||
		r >= 0xac00 && r <= 0xd7a3 || r >= 0xff01 && r <= 0xff60
}

// drawnWidth estimates how many columns the terminal advances for a multi-rune
// grapheme cluster. Terminals without mode 2027 draw each rune individually.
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
		case r >= 0x1f3fb && r <= 0x1f3ff: // Emoji skin-tone modifiers render as 2-column standalone glyphs.
			n += 2
		default:
			n += max(uni.Width(cluster[i:i+utf8.RuneLen(r)]), 1)
		}
	}
	return n
}
