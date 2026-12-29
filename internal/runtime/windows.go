package runtime

import (
	"cmp"
	"slices"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/overlay"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Window declares terminal window properties active while mounted. Pass it to
// [element.New] as element props. Its fields mirror app.WindowProps.
type Window struct {
	Title  string
	Modes  session.Modes
	FG, BG style.Color
	Status *session.Status
	Resume *session.Resume
}

// Build implements [fiber.Builder].
func (w Window) Build() fiber.Elem {
	return fiber.Elem{
		Kind: fiber.KindComponent, Type: windowType{}, Name: "Window", Props: w,
		Component: fiber.Func[*state.Ctx, Window, element.Node](renderWindow),
	}
}

type windowType struct{}

func renderWindow(c *state.Ctx, w Window) element.Node {
	r := Of(c)
	// Assign stacking order during render (parent before child) because layout
	// effects run bottom-up.
	place := state.UseMemo(c, r.windows.next, state.OnMount)
	state.UseLayoutEffect(c, func() state.Cleanup {
		r.windows.set(place, w)
		return func() { r.windows.remove(place) }
	}, state.On(w))
	return element.Fragment(element.Children(c)...)
}

// windows tracks mounted [Window] elements and the resolved terminal modes.
type windows struct {
	last    int
	mounted []mountedWindow // Ordered by ascending place (outer to inner).
	changed bool            // Pending window or theme change to apply to the terminal.
	modes   session.Modes   // Currently active resolved terminal modes.
}

type mountedWindow struct {
	place int
	Window
}

// next allocates a monotonically increasing stacking order for a mounting window.
func (s *windows) next() int {
	s.last++
	return s.last
}

func (s *windows) set(place int, w Window) {
	s.remove(place)
	at, _ := slices.BinarySearchFunc(s.mounted, place, func(m mountedWindow, place int) int {
		return cmp.Compare(m.place, place)
	})
	s.mounted = slices.Insert(s.mounted, at, mountedWindow{place, w})
}

func (s *windows) remove(place int) {
	s.mounted = slices.DeleteFunc(s.mounted, func(m mountedWindow) bool { return m.place == place })
	s.changed = true
}

// over overlays non-zero fields of w onto around.
func (w Window) over(around Window) Window {
	overlay.Set(&around.Title, w.Title)
	overlay.Set(&around.Modes.Screen, w.Modes.Screen)
	overlay.Set(&around.Modes.Mouse, w.Modes.Mouse)
	overlay.Flags(&around.Modes.Keyboard, w.Modes.Keyboard, session.KeyboardPlain)
	overlay.Flags(&around.Modes.Without, w.Modes.Without, 0)
	overlay.Set(&around.FG, w.FG)
	overlay.Set(&around.BG, w.BG)
	overlay.Set(&around.Status, w.Status)
	overlay.Set(&around.Resume, w.Resume)
	return around
}

// applyWindows resolves stacked [Window] overrides and applies any mode or
// window-property changes to the terminal session.
func (r *Root) applyWindows() {
	if !r.windows.changed || r.away || r.terminal == nil {
		return
	}
	r.windows.changed = false
	w := r.opts.Window
	for _, m := range r.windows.mounted {
		w = m.over(w)
	}

	if modes := w.Modes.Resolve(); modes != r.windows.modes {
		was := r.windows.modes
		r.windows.modes = modes
		if modes.Screen != was.Screen {
			r.switchScreen(modes)
		} else {
			r.terminal.SetModes(modes)
		}
	}
	dark := r.tree.Root().Theme().Scheme != style.Light
	r.terminal.SetWindow(session.Window{
		Title:  w.Title,
		FG:     style.Color(pack.ForScheme(uint64(w.FG), dark)),
		BG:     style.Color(pack.ForScheme(uint64(w.BG), dark)),
		Status: w.Status,
		Resume: w.Resume,
	})
	r.capsChanged()
}

// switchScreen transitions the terminal between alternate-screen and inline modes.
func (r *Root) switchScreen(modes session.Modes) {
	r.output.wait(outputPatience)
	r.inline = modes.Screen == session.ScreenInline
	r.wrote(r.terminal.WriteFrame(r.writer.Release(nil, true)))
	r.terminal.SetModes(modes)
	r.writer.SetInline(r.inline)
	r.relayout, r.repaint = true, true
}
