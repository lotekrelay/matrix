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

// Scene is what a [Stage] is told between its frames. The fields of utility.Stage are behind the pointers.
type Scene struct {
	VT      func() *vt.Machine // The terminal.
	Node    *element.Node      // What to draw.
	Height  *int               // Rows to draw it in. If there are none it gets the whole terminal.
	CaretAt **style.Point      // Where the caret has to be; nil is nowhere.
	Caret   *style.Caret       // How it has to look. What is not set in it does not matter.
	Mounted func(h *Harness)   // Is given the harness before the first frame returns.
}

// Stage has a [Harness] draw to a terminal emulator, and checks that this shows what was drawn.
type Stage struct {
	Scene
	sim.TB
	opts     Options
	h        *Harness
	controls []rune // Control characters in the output of the last frame.
}

// NewStage returns a stage with nothing on it.
func NewStage(tb sim.TB, opts Options, scene Scene) *Stage {
	return &Stage{TB: tb, Scene: scene, opts: opts}
}

// Frame draws the node, and returns the output that the terminal got for it.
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

// Redraw draws everything again, as after a change of the size, and returns the output for that.
func (s *Stage) Redraw() string {
	s.Helper()
	if s.h == nil {
		return s.Frame()
	}
	s.h.rt.Redraw()
	s.h.check()
	return s.drawn()
}

// drawn is [Stage.Sync] for the output of a frame. The bell can ring between frames, but not because of one.
func (s *Stage) drawn() string {
	before := len(*s.VT().Controls)
	output := s.Sync()
	s.controls = slices.Clone((*s.VT().Controls)[before:])
	return output
}

// Sync hands the terminal output that did not come from a frame, and returns it.
func (s *Stage) Sync() string {
	if s.h == nil {
		return ""
	}
	output := s.h.terminal.TakeOutput()
	s.VT().Feed(output)
	return output
}

// Mismatch returns how the terminal differs from what was drawn, with the stage from row top on, or "" if it does not.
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

// caretMismatch returns what is wrong about the caret. One outside of the stage does not show.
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

// caretShape returns the look that DECSCUSR has for n. A terminal decides by itself about 0, and before it was told.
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

// caretColor returns the color that the caret has after the sequences oscs, or "" if it is that of the terminal.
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

// rows returns how many rows the stage has.
func (s *Stage) rows() int {
	if *s.Height > 0 {
		return *s.Height
	}
	return s.VT().H
}

// tree returns the node on the stage. The stage has the caret itself unless something on it has the focus.
func (s *Stage) tree() element.Node {
	return element.New[boards](nil, boards{
		Tag: "Stage", Focusable: *s.CaretAt != nil, TabIndex: -1, CaretAt: *s.CaretAt,
		Style: &style.Style{
			Width: style.Full, Height: style.Cells(s.rows()), FlexShrink: style.Off, Overflow: style.OverflowHidden,
			Caret: *s.Caret,
		},
	}, *s.Node)
}

// boards are the props of the element that a stage is.
type boards dom.Attrs

// Build implements [fiber.Builder].
func (b boards) Build() fiber.Elem {
	attrs := dom.Attrs(b)
	return fiber.Elem{Kind: fiber.KindHost, Type: attrs.Tag, Name: attrs.Tag, Props: &attrs}
}
