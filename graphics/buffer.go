package graphics

import (
	"github.com/lotekrelay/matrix/internal/cells"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Cell is one cell of the terminal.
type Cell struct {
	Text  string // Grapheme in the cell. It is empty for a blank, and in the second cell of a wide one.
	Width int    // Cells that the grapheme takes up: 1 or 2, or 0 in the second cell of a wide one.
	style.Ink
}

// Buffer is a grid of cells.
type Buffer struct {
	style.Size
	Cells []Cell // The cells row by row, W times H of them.
}

// NewBuffer returns a blank buffer.
func NewBuffer(size style.Size) *Buffer {
	size, blank := cells.New[Cell](size)
	return &Buffer{Size: size, Cells: blank}
}

// At returns the cell at p, or a blank one outside of b.
func (b *Buffer) At(p style.Point) Cell {
	return cells.At(b.Size, b.Cells, p)
}

// Set puts cell at p. Outside of b it does nothing.
func (b *Buffer) Set(p style.Point, cell Cell) {
	cells.Set(b.Size, &b.Cells, p, cell)
}

// Fill puts cell everywhere in r.
func (b *Buffer) Fill(r style.Rect, cell Cell) {
	cells.Fill(b.Size, &b.Cells, r, cell)
}

// Write puts spans into the row of p, from p on, and returns the point after them. Where they have no BG, that of the
// cell stays.
func (b *Buffer) Write(p style.Point, spans ...text.Span) style.Point {
	return cells.Write(b.Size, &b.Cells, p, spans)
}

// Border draws border along the inside of r.
func (b *Buffer) Border(r style.Rect, border style.Border) {
	cells.Border(b.Size, &b.Cells, r, border)
}

// Row returns the text of row y without its colors and without the blanks at its end.
func (b *Buffer) Row(y int) string {
	return cells.Row(b.Size, b.Cells, y)
}

// String returns the text of all rows, as [Buffer.Row] does for one.
func (b *Buffer) String() string {
	return cells.String(b.Size, b.Cells)
}
