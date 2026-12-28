package utility

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim/vt"
	"github.com/lotekrelay/matrix/style"
)

// VT is a terminal that shows what is written to it. The [graphics.Buffer] in it is its screen.
type VT struct {
	graphics.Buffer
	Cursor        style.Point // Cell that the cursor is in.
	CursorVisible bool        // Whether it shows.
	CursorShape   int         // Its shape as it was asked for, or -1.
	WrapPending   bool        // Whether the next character goes to a new line.
	Pen           style.Ink   // Ink that the next character is written in.
	MarginTop     int         // First row that scrolls.
	MarginBottom  int         // Last row that scrolls.
	Title         string      // Title of the window.
	History       []string    // Lines that have scrolled away, the oldest first.
	Controls      []rune      // Control characters that a terminal would not expect.
	OSCs          []string    // Every OSC sequence, without its frame.
	UsedCUP       bool        // Whether the cursor was sent to an absolute position.
	UsedAlt       bool        // Whether the alternate screen was entered.
	KeepBottom    bool        // Whether a smaller size keeps the rows at the bottom.

	m *vt.Machine
}

// NewVT returns a blank terminal.
func NewVT(size style.Size) *VT {
	v := new(VT)
	v.m = vt.New(size, vt.Screen{
		Buffer:        &v.Buffer,
		Cursor:        &v.Cursor,
		CursorVisible: &v.CursorVisible,
		CursorShape:   &v.CursorShape,
		WrapPending:   &v.WrapPending,
		Pen:           &v.Pen,
		MarginTop:     &v.MarginTop,
		MarginBottom:  &v.MarginBottom,
		Title:         &v.Title,
		History:       &v.History,
		Controls:      &v.Controls,
		OSCs:          &v.OSCs,
		UsedCUP:       &v.UsedCUP,
		UsedAlt:       &v.UsedAlt,
		KeepBottom:    &v.KeepBottom,
	})
	return v
}

// Feed has v show raw.
func (v *VT) Feed(raw string) {
	v.m.Feed(raw)
}

// TypeLine has v show a line that a shell has written before.
func (v *VT) TypeLine(s string) {
	v.m.TypeLine(s)
}

// Resize gives v another size.
func (v *VT) Resize(size style.Size) {
	v.m.Resize(size)
}

// Diff returns how v differs from want, laid on it from row top on, or "" if it does not.
func (v *VT) Diff(want *graphics.Buffer, top int) string {
	return v.m.Diff(want, top)
}

// Damage returns the smallest box around everything that has changed since the last call.
func (v *VT) Damage() style.Rect {
	return v.m.Damage()
}

// DiffBuffers returns how got differs from want, or "" if it does not.
func DiffBuffers(got, want *graphics.Buffer) string {
	return vt.DiffBuffers(got, want)
}
