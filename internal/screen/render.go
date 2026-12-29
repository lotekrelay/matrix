package screen

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/style"
)

// Render appends f's rows to dst separated by newlines for static output (such as
// logs or snapshots). Each row resets text styling and trims unstyled trailing
// blanks. Images are rendered into cells using half blocks.
func Render(dst []byte, f *Frame, term Terminal) []byte {
	from := len(dst)
	if dst = printFrame(dst, f, term, "\n"); len(dst) > from {
		dst = dst[:len(dst)-1]
	}
	return dst
}

// printFrame appends each row of f to dst followed by eol, rendering images into cells.
func printFrame(dst []byte, f *Frame, term Terminal, eol string) []byte {
	if f.Cells == nil || f.Cells.Empty() {
		return dst
	}
	term.Graphics = GraphicsNone
	w := New(term, false, nil)
	w.arrange(f, w.now())
	w.out = dst
	w.printRows(&w.back, eol)
	return w.out
}

func (w *Writer) printRows(b *graphics.Buffer, eol string) {
	for y := range b.H {
		w.printRow(cellsOf(b, y))
		w.out = append(w.out, eol...)
	}
}

func (w *Writer) printRow(row []graphics.Cell) {
	plain := w.term.Profile == ProfilePlain
	end := len(row)
	for ; end > 0 && (end < 2 || !isWide(&row[end-2])); end-- {
		if c := w.look(row, end-1); c.Text != "" || !plain && (!isBlank(&c) || c.BG != style.NoColor) {
			break
		}
	}
	w.pen, w.penKnown = style.Ink{}, true
	for x := 0; x < end; x++ {
		c := w.look(row, x)
		if !plain {
			w.setInk(w.inkFor(&c))
		}
		w.out = append(w.out, w.glyphOf(c.Text, max(c.Width, 1)).text...)
		if c.Width == 2 {
			x++
		}
	}
	w.out = ansi.AppendInk(w.out, w.pen, style.Ink{})
}
