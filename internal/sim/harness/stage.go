package harness

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/internal/sim/vt"
	"github.com/lotekrelay/matrix/style"
)

// Scene holds pointer bindings to the mutable configuration fields of utility.Stage.
type Scene struct {
	VT      func() *vt.Machine // returns the target terminal emulator
	Node    *element.Node      // root element to render
	Height  *int               // stage height in rows; <= 0 uses full terminal height
	CaretAt **style.Point      // expected caret position, or nil for a hidden caret
	Caret   *style.Caret       // expected caret style; unset fields are not checked
	Mounted func(h *Harness)   // invoked with the [Harness] before the first [Stage.Frame] returns
}

// Stage renders a [Harness] into a virtual terminal and verifies that the emulator matches the rendered buffer.
type Stage struct {
	Scene
	sim.TB
	opts     Options
	h        *Harness
	controls []rune // control characters emitted during the last frame
}

// NewStage returns an unmounted [Stage] configured with opts and scene.
func NewStage(tb sim.TB, opts Options, scene Scene) *Stage {
	return &Stage{TB: tb, Scene: scene, opts: opts}
}

// Frame renders the scene's node, feeds the output to the virtual terminal, and returns the emitted bytes.
func (s *Stage) Frame() string {
	s.Helper()
	if s.h != nil {
		s.h.Render(s.tree())
		return s.drawn()
	}
	size := s.VT().Size
	s.opts.App.Size = size
	s.opts.Terminal = s.opts.terminal()
	if now, _ := s.opts.Terminal.Size(); now != size {
		s.opts.Terminal.SetSize(size)
	}
	s.h = Render(s.TB, s.tree(), s.opts)
	s.Mounted(s.h)
	return s.drawn()
}

// Redraw forces a full repaint, feeds the output to the virtual terminal, and returns the emitted bytes.
func (s *Stage) Redraw() string {
	s.Helper()
	if s.h == nil {
		return s.Frame()
	}
	s.h.rt.Redraw()
	s.h.check()
	return s.drawn()
}

// drawn syncs frame output to the virtual terminal and records any control characters emitted during the frame.
func (s *Stage) drawn() string {
	before := len(*s.VT().Controls)
	output := s.Sync()
	s.controls = slices.Clone((*s.VT().Controls)[before:])
	return output
}

// Sync drains pending terminal output into the virtual terminal and returns it.
func (s *Stage) Sync() string {
	if s.h == nil {
		return ""
	}
	output := s.h.terminal.TakeOutput()
	s.VT().Feed(output)
	return output
}

// Mismatch compares the virtual terminal (starting at row top) against the rendered buffer, returning "" if they match.
func (s *Stage) Mismatch(top int) string {
	if s.h == nil {
		return "nothing was drawn yet"
	}
	screen := s.VT()
	var parts []string
	if diff := screen.Diff(s.h.Screen(), top); diff != "" {
		parts = append(parts, diff)
	}
	if len(s.controls) > 0 {
		parts = append(parts, fmt.Sprintf("the frame has control characters in it: %q", s.controls))
	}
	if s.h.rt.Caps().ColorProfile != session.ProfilePlain {
		parts = append(parts, s.caretMismatch(screen, top)...)
	}
	return strings.Join(parts, "\n")
}

// caretMismatch checks caret visibility, position, shape, blink, and color against screen.
// A caret positioned outside the stage bounds is expected to be hidden.
func (s *Stage) caretMismatch(screen *vt.Machine, top int) (wrong []string) {
	say := func(format string, args ...any) { wrong = append(wrong, fmt.Sprintf(format, args...)) }
	at := *s.CaretAt
	size := s.h.Screen().Size
	size.H = min(size.H, s.rows())
	if at == nil || !(style.Rect{Size: size}).Contains(*at) {
		if *screen.CursorVisible {
			say("the caret shows at (%d,%d), want none", screen.Cursor.X, screen.Cursor.Y)
		}
		return wrong
	}
	want := at.Add(style.Point{Y: top})
	if !*screen.CursorVisible {
		say("the caret does not show, want it at (%d,%d)", want.X, want.Y)
		return wrong
	}
	if *screen.Cursor != want {
		say("the caret is at (%d,%d), want (%d,%d)", screen.Cursor.X, screen.Cursor.Y, want.X, want.Y)
	}
	shape, blink := caretShape(*screen.CursorShape)
	if s.Caret.Shape != style.CaretAuto && shape != s.Caret.Shape {
		say("the caret is %s, want %s", shapeName(shape), shapeName(s.Caret.Shape))
	}
	if s.Caret.Blink != style.SwitchAuto && blink != s.Caret.Blink {
		say("the caret blinks: %v, want %v", blink == style.On, s.Caret.Blink == style.On)
	}
	if s.Caret.Color != style.NoColor && s.h.rt.Caps().ColorProfile != session.ProfileNone {
		if got, want := caretColor(*screen.OSCs), s.Caret.Color.Hex(); got != want {
			say("the color of the caret is %q, want %q", got, want)
		}
	}
	return wrong
}

// caretShape decodes DECSCUSR parameter n into a caret shape and blink setting.
// Zero and out-of-range values map to terminal defaults.
func caretShape(n int) (shape style.CaretShape, blink style.Switch) {
	shapes := [...]style.CaretShape{style.CaretBlock, style.CaretUnderline, style.CaretBar}
	if n < 1 || n > 2*len(shapes) {
		return style.CaretAuto, style.SwitchAuto
	}
	return shapes[(n-1)/2], style.OnOff(n%2 == 1)
}

func shapeName(shape style.CaretShape) string {
	switch shape {
	case style.CaretBlock:
		return "a block"
	case style.CaretBar:
		return "a bar"
	case style.CaretUnderline:
		return "an underline"
	}
	return "that of the terminal"
}

// caretColor returns the effective cursor color set by OSC 12/112 in oscs, or "" for the terminal default.
func caretColor(oscs []string) string {
	for _, body := range slices.Backward(oscs) {
		if color, ok := strings.CutPrefix(body, "12;"); ok && color != "?" {
			return color
		}
		if body == "112" {
			break
		}
	}
	return ""
}

// rows returns the configured stage height, defaulting to the virtual terminal height.
func (s *Stage) rows() int {
	if *s.Height > 0 {
		return *s.Height
	}
	return s.VT().H
}

// tree wraps the scene's node in a sized Stage container that hosts the caret unless a descendant takes focus.
func (s *Stage) tree() element.Node {
	return element.New[boards](nil, boards{
		Tag: "Stage", Focusable: *s.CaretAt != nil, TabIndex: -1, CaretAt: *s.CaretAt,
		Style: &style.Style{
			Width: style.Full, Height: style.Cells(s.rows()), FlexShrink: style.Off, Overflow: style.OverflowHidden,
			Caret: *s.Caret,
		},
	}, *s.Node)
}

// boards implements [fiber.Builder] for the wrapper host element of a [Stage].
type boards dom.Attrs

// Build implements [fiber.Builder].
func (b boards) Build() fiber.Elem {
	attrs := dom.Attrs(b)
	return fiber.Elem{Kind: fiber.KindHost, Type: attrs.Tag, Name: attrs.Tag, Props: &attrs}
}
