package utility

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim/vt"
	"github.com/lotekrelay/matrix/style"
)

// VT emulates a virtual terminal screen backed by an embedded [graphics.Buffer].
type VT struct {
	graphics.Buffer
	Cursor        style.Point // Current cursor cell coordinate.
	CursorVisible bool        // Whether the cursor is visible.
	CursorShape   int         // Requested cursor shape code, or -1 if unset.
	WrapPending   bool        // Whether the next printable character wraps onto a new line.
	Pen           style.Ink   // Active text style for subsequent writes.
	MarginTop     int         // First row of the active scroll region.
	MarginBottom  int         // Last row of the active scroll region.
	Title         string      // Window title set via OSC sequences.
	History       []string    // Scrollback lines, oldest first.
	Controls      []rune      // Unexpected control characters encountered.
	OSCs          []string    // Captured OSC payloads without framing delimiters.
	UsedCUP       bool        // Whether absolute cursor positioning (CUP) was seen.
	UsedAlt       bool        // Whether the alternate screen buffer was entered.
	KeepBottom    bool        // Whether shrinking height retains bottom rows instead of top rows.

	m *vt.Machine
}

// NewVT creates an empty [VT] with the given dimensions.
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

// Feed parses raw terminal escape sequences and updates v's screen state.
func (v *VT) Feed(raw string) {
	v.m.Feed(raw)
}

// TypeLine appends s as a pre-existing shell output line.
func (v *VT) TypeLine(s string) {
	v.m.TypeLine(s)
}

// Resize changes v's dimensions to size.
func (v *VT) Resize(size style.Size) {
	v.m.Resize(size)
}

// Diff compares v starting at row top against want and returns a human-readable diff, or "" if equal.
func (v *VT) Diff(want *graphics.Buffer, top int) string {
	return v.m.Diff(want, top)
}

// Damage returns the bounding rectangle of cells modified since the last Damage call.
func (v *VT) Damage() style.Rect {
	return v.m.Damage()
}

// DiffBuffers compares got against want and returns a human-readable diff, or "" if equal.
func DiffBuffers(got, want *graphics.Buffer) string {
	return vt.DiffBuffers(got, want)
}
