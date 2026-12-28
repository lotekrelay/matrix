package app

import "github.com/lotekrelay/matrix/style"

// Cell stores the character, display width, colors, and attributes for one terminal cell.
type Cell struct {
	Rune           rune           // Single code point when Grapheme is empty.
	Grapheme       string         // Multi-rune grapheme cluster when non-empty.
	Width          uint8          // Column width: 0 for continuation, 1 for normal, 2 for wide.
	FG             style.Color    // Foreground color.
	BG             style.Color    // Background color.
	UnderlineColor style.Color    // Custom SGR 58 underline color.
	Attrs          style.TextAttr // SGR text attribute flags.
}

// Buffer is a 2D row-major terminal cell grid.
type Buffer struct {
	Width  int          // Buffer width in columns.
	Height int          // Buffer height in rows.
	Cells  []Cell       // Row-major cell slice of length Width*Height.
	Caps   Capabilities // Terminal capabilities used while painting this buffer.
}

// At returns the [Cell] at (x, y), or a zero Cell if out of bounds.
func (b *Buffer) At(x, y int) Cell {
	panic("not implemented")
}

// PlainText returns visible cell characters joined into newline-separated rows.
func (b *Buffer) PlainText() string {
	panic("not implemented")
}
