package matrix

import (
	"errors"
	"io"
	"os"
	"time"
)

// RenderString reconciles, lays out, paints, and encodes node once into a styled ANSI string
// without starting a terminal event loop or touching raw terminal state.
//
// These are the [Option] values it honors; the others configure a live [Root] and have no effect:
//   - [WithWindowSize] sets the width (default 80) and the height (default the height of the content,
//     up to 4096 rows).
//   - [WithTheme] sets the theme. [WithAutoTheme] picks the dark or the light one when COLORFGBG or
//     [WithCapabilities] tells the terminal background, and otherwise leaves the theme of [WithTheme],
//     or the dark one without it.
//   - [WithRenderMode] sets the render mode of that theme. Pixel protocols (Kitty, iTerm2, Sixel)
//     need a live terminal, so pixels always fall back to cell/half-block rendering.
//   - [WithCapabilities] sets the terminal capabilities. Without it they are detected from the
//     environment, which [WithEnv] replaces. [WithColorProfile] overrides their color profile only.
//   - [WithClock] sets the clock components read the time from. Timers set on it never fire.
//
// Effects run, and node is rendered until neither they nor anything else changes state any more, or for
// 64 renders if that never happens. Background work, such as the loader of [UseAsync], does not start.
func RenderString(node Node, opts ...Option) string {
	return renderNodeString(node, buildOptions(opts))
}

// Fprint renders node once like [RenderString], honoring the same [Option] values, and writes the
// output to w. When neither [WithColorProfile] nor [WithCapabilities] is given and w is not a
// terminal, it uses [ProfilePlain] unless CLICOLOR_FORCE or FORCE_COLOR forces color.
func Fprint(w io.Writer, node Node, opts ...Option) error {
	if w == nil {
		return errors.New("matrix: nil writer")
	}
	o := buildOptions(opts)
	if !o.HasColorProfile && !o.HasCaps {
		if _, forced, _ := parseColorEnv(envLookupOrOS(o)); !forced && !isTTY(w) {
			o.ColorProfile = ProfilePlain
			o.HasColorProfile = true
		}
	}
	_, err := io.WriteString(w, renderNodeString(node, o))
	return err
}

const (
	defaultStaticWidth  = 80
	maxAutoStaticHeight = 4096
	maxStaticPasses     = 64
)

func envLookupOrOS(o options) func(string) string {
	if o.HasEnv {
		return envLookup(o.Env)
	}
	return os.Getenv
}

func inlineBlockHeight(container *HostNode, maxRows int) int {
	rows := 0
	for _, ch := range container.children {
		if bottom := ch.rect.Y + ch.rect.H; bottom > rows {
			rows = bottom
		}
	}
	return max(1, min(rows, maxRows))
}

func renderNodeString(node Node, o options) string {
	if node == nil {
		return ""
	}
	w := o.WindowWidth
	if w <= 0 {
		w = defaultStaticWidth
	}
	var caps Capabilities
	if o.HasCaps {
		caps = o.Caps
	} else {
		caps = detectCapabilitiesFromEnv(envLookupOrOS(o))
	}
	o.overrideColorProfile(&caps)
	// Static string output cannot negotiate live pixel placements, so fall back to cell/half-block rendering.
	caps.KittyGraphics = false
	caps.ITerm2Graphics = false
	caps.Sixel = false
	caps.NoInput = true
	profile := caps.ColorProfile

	th := o.pick(ModeAuto, caps)

	fixedH := o.WindowHeight > 0
	layoutH := o.WindowHeight
	if !fixedH {
		layoutH = maxAutoStaticHeight
	}

	e := newStaticRoot(w, layoutH, th, caps, o.Clock)
	host, rec := e.host, e.reconciler
	defer rec.Unmount()

	e.rootEl = node
	rec.Render(e.buildRootElement())

	fitH := layoutH
	runLayout := func() {
		if fixedH {
			fitH = layoutH
			host.Root.style.Width = Cells(w)
			host.Root.style.Height = Cells(fitH)
			rec.computeLayout(host.Root, w, fitH)
		} else {
			host.Root.style.Width = Cells(w)
			host.Root.style.Height = Auto()
			host.Root.intrinsicValid = false
			_, measuredH, _ := measureAtWidth(host.Root, w, maxAutoStaticHeight, 0)
			fitH = max(1, min(measuredH, maxAutoStaticHeight))
			host.Root.style.Height = Cells(fitH)
			rec.computeLayout(host.Root, w, fitH)
		}
		for _, p := range host.Portals {
			rec.computeLayout(p, w, fitH)
		}
	}
	// As live, effects run after the layout of the commit they belong to, and what they and layout
	// observers change is rendered next.
	for range maxStaticPasses {
		if rec.PerformWork(0) {
			runLayout()
		} else if !rec.HasPendingWork() {
			break
		}
	}

	if !fixedH && len(host.Root.children) == 0 && len(host.Portals) == 0 {
		return ""
	}

	buf := newBuffer(w, fitH)
	buf.Caps = caps
	baseBG, baseFG := themeBaseColors(th, true)
	paintTree(host.Root, host.Portals, buf, baseBG, baseFG)

	return string(e.renderer.encodeStaticRows(buf, profile))
}

// newStaticRoot returns a [Root] for one render of w by h cells. It has no terminal and is already
// stopped, so nothing it is asked to do reaches a terminal or outlives the render.
func newStaticRoot(w, h int, th Theme, caps Capabilities, clk Clock) *Root {
	if clk == nil {
		clk = &engineRealClock{}
	}
	e := &Root{
		width:         w,
		height:        h,
		theme:         th,
		updateTheme:   func(func(*Override)) {},
		caps:          caps,
		clock:         staticClock{clk},
		lastInputAt:   clk.Now(),
		windowFocused: true,
		renderer:      &diffRenderer{},
		focus:         newFocusManager(nil),
		host:          newHostTree(),
	}
	e.shuttingDown.Store(true)
	e.reconciler = newReconciler(e.host, e)
	return e
}

// static reports whether e renders once, with no terminal, as [newStaticRoot] makes it.
func (e *Root) static() bool { return e.term == nil }

// staticClock tells the time of the [Clock] it wraps and schedules nothing: a one-shot render has no
// later frame for a timer to change.
type staticClock struct{ Clock }

func (staticClock) AfterFunc(time.Duration, func()) Cleanup { return func() {} }
func (staticClock) Every(time.Duration, func()) Cleanup     { return func() {} }
