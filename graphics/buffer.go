package graphics

import (
	"github.com/lotekrelay/matrix/internal/cells"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Cell represents a single terminal grid cell.
type Cell struct {
	Text  string // Grapheme cluster in the cell; empty for blank cells and trailing halves of wide graphemes.
	Width int    // Display width in cells: 1, 2, or 0 for the trailing half of a wide grapheme.
	style.Ink
}

// Buffer is a 2D grid of terminal cells.
type Buffer struct {
	style.Size
	Cells []Cell // Row-major cell slice of length W*H.
}

// NewBuffer allocates a blank [Buffer] of the given size.
func NewBuffer(size style.Size) *Buffer {
	size, blank := cells.New[Cell](size)
	return &Buffer{Size: size, Cells: blank}
}

// At returns the cell at p, or a blank [Cell] if p is out of bounds.
func (b *Buffer) At(p style.Point) Cell {
	return cells.At(b.Size, b.Cells, p)
}

// Set writes cell at p. Out-of-bounds writes are ignored.
func (b *Buffer) Set(p style.Point, cell Cell) {
	cells.Set(b.Size, &b.Cells, p, cell)
}

// Fill fills every cell inside r with cell.
func (b *Buffer) Fill(r style.Rect, cell Cell) {
	cells.Fill(b.Size, &b.Cells, r, cell)
}

// Write writes spans horizontally starting at p and returns the ending cursor
// point. Spans without a background color preserve the existing cell
// background.
func (b *Buffer) Write(p style.Point, spans ...text.Span) style.Point {
	return cells.Write(b.Size, &b.Cells, p, spans)
}

// Border draws border along the inner perimeter of r.
func (b *Buffer) Border(r style.Rect, border style.Border) {
	cells.Border(b.Size, &b.Cells, r, border)
}

// Row returns the unstyled text of row y with trailing spaces trimmed.
func (b *Buffer) Row(y int) string {
	return cells.Row(b.Size, b.Cells, y)
}

// String returns the unstyled text of all rows, with each row trimmed like
// [Buffer.Row].
func (b *Buffer) String() string {
	return cells.String(b.Size, b.Cells)
}
