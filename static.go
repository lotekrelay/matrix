package matrix

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"
)

const defaultStaticWidth = 80
const maxAutoStaticHeight = 4096

func envLookupOrOS(o options) func(string) string {
	if o.HasEnv {
		return envLookup(o.Env)
	}
	return os.Getenv
}

// RenderString reconciles, lays out, paints, and encodes node once into a styled ANSI string
// without starting a terminal event loop or touching raw terminal state.
//
// Supported [Option] values are [WithWindowSize] (default width 80; omitted or non-positive height
// auto-sizes to content height up to 4096 rows), [WithTheme], [WithAutoTheme], [WithColorProfile],
// [WithCapabilities], [WithEnv], and [WithRenderMode]. Live pixel protocols (Kitty, iTerm2, Sixel)
// cannot be negotiated in static output and fall back to cell/half-block rendering.
func RenderString(node Node, opts ...Option) string {
	return renderNodeString(node, buildOptions(opts))
}

// Fprint renders node once and writes the encoded output to w. It accepts the same [Option] values
// as [RenderString] ([WithWindowSize], [WithTheme], [WithAutoTheme], [WithColorProfile],
// [WithCapabilities], [WithEnv], and [WithRenderMode]), defaulting to width 80 and auto-sizing
// height up to 4096 rows with cell/half-block fallback for pixel protocols. When neither
// [WithColorProfile] nor [WithCapabilities] is provided, Fprint selects [ProfilePlain] for non-TTY
// writers (unless forced via CLICOLOR_FORCE or FORCE_COLOR) and [DetectCapabilities] for TTYs.
func Fprint(w io.Writer, node Node, opts ...Option) error {
	if w == nil {
		return errors.New("matrix: nil writer")
	}
	o := buildOptions(opts)
	if !o.HasColorProfile && !o.HasCaps {
		if !isWriterTTY(w) && !envColorForced(envLookupOrOS(o)) {
			o.ColorProfile = ProfilePlain
			o.HasColorProfile = true
		}
	}
	_, err := io.WriteString(w, renderNodeString(node, o))
	return err
}

func isWriterTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && isFileTTY(f)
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
	if o.HasColorProfile {
		caps.ColorProfile = o.ColorProfile
		if o.ColorProfile != ProfilePlain && !o.HasCaps {
			caps.OSC8 = true
		}
	}
	sanitizePlainCapabilities(&caps)
	// Static string output cannot negotiate live pixel placements, so fall back to cell/half-block rendering.
	caps.KittyGraphics = false
	caps.ITerm2Graphics = false
	caps.Sixel = false
	caps.NoInput = true
	profile := caps.ColorProfile

	th := o.Theme
	if o.AutoTheme {
		if caps.HasBackground {
			if caps.BackgroundIsDark {
				if o.DarkTheme.initialized {
					th = o.DarkTheme
				} else {
					th = DefaultDarkTheme()
				}
			} else {
				if o.LightTheme.initialized {
					th = o.LightTheme
				} else {
					th = DefaultLightTheme()
				}
			}
		} else if !o.HasTheme && o.DarkTheme.initialized {
			th = o.DarkTheme
		}
	}
	if !th.initialized {
		th = DefaultDarkTheme()
	}
	if o.HasRenderMode {
		th.RenderMode = o.RenderMode
	}

	fixedH := o.WindowHeight > 0
	layoutH := o.WindowHeight
	if !fixedH {
		layoutH = maxAutoStaticHeight
	}

	host := newHostTree()
	svc := &staticRuntimeServices{w: w, h: layoutH, theme: th, caps: caps}
	rec := newReconciler(host, svc)
	defer rec.Unmount()

	rec.Render(ThemeContext.Provider(th, node))
	rec.PerformWork(0)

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
			_, measuredH, _ := measureAtWidth(host.Root, w, maxAutoStaticHeight)
			fitH = max(1, min(measuredH, maxAutoStaticHeight))
			host.Root.style.Height = Cells(fitH)
			rec.computeLayout(host.Root, w, fitH)
		}
		for _, p := range host.Portals {
			rec.computeLayout(p, w, fitH)
		}
	}
	runLayout()
	for pass := 0; pass < maxLayoutPasses && rec.HasPendingUrgentWork(); pass++ {
		committed, _ := rec.PerformWork(0)
		if !committed {
			break
		}
		runLayout()
	}

	if !fixedH && len(host.Root.children) == 0 && len(host.Portals) == 0 {
		return ""
	}

	buf := newBuffer(w, fitH)
	buf.Caps = caps
	baseBG, baseFG := themeBaseColors(th, true)
	paintTree(host.Root, host.Portals, buf, baseBG, baseFG, nil)

	var dr diffRenderer
	return string(dr.encodeStaticRows(buf, profile))
}

// staticRuntimeServices supplies read-only viewport/theme/capability info during one-shot static rendering.
type staticRuntimeServices struct {
	w, h  int
	theme Theme
	caps  Capabilities
}

func (s *staticRuntimeServices) WindowSize() Rect                          { return Rect{W: s.w, H: s.h} }
func (s *staticRuntimeServices) subscribeWindowSize(func(Rect)) Cleanup    { return func() {} }
func (s *staticRuntimeServices) WindowFocused() bool                       { return true }
func (s *staticRuntimeServices) subscribeWindowFocus(func(bool)) Cleanup   { return func() {} }
func (s *staticRuntimeServices) registerFocus(string, bool) Cleanup        { return func() {} }
func (s *staticRuntimeServices) subscribeFocus(func(string)) Cleanup       { return func() {} }
func (s *staticRuntimeServices) ActiveFocusID() string                     { return "" }
func (s *staticRuntimeServices) FocusVisible() bool                        { return false }
func (s *staticRuntimeServices) SetFocus(string)                           {}
func (s *staticRuntimeServices) Blur()                                     {}
func (s *staticRuntimeServices) MoveFocus(FocusDirection) bool             { return false }
func (s *staticRuntimeServices) hasOtherFocusable(string) bool             { return false }
func (s *staticRuntimeServices) subscribeKey(func(*KeyEvent)) Cleanup      { return func() {} }
func (s *staticRuntimeServices) registerFrame(func(time.Duration)) Cleanup { return func() {} }
func (s *staticRuntimeServices) registerBeforeQuit(func() bool) Cleanup    { return func() {} }
func (s *staticRuntimeServices) subscribeResume(func()) Cleanup            { return func() {} }
func (s *staticRuntimeServices) spawnWorker(context.Context, func(context.Context)) {
}
func (s *staticRuntimeServices) Clock() Clock                      { return nil }
func (s *staticRuntimeServices) Capabilities() Capabilities        { return s.caps }
func (s *staticRuntimeServices) copyClipboard(string, bool)        {}
func (s *staticRuntimeServices) requestClipboardRead(bool)         {}
func (s *staticRuntimeServices) readClipboard(bool) (string, bool) { return "", false }
func (s *staticRuntimeServices) subscribeClipboard(func(string, bool)) Cleanup {
	return func() {}
}
func (s *staticRuntimeServices) SetTheme(Theme)             {}
func (s *staticRuntimeServices) Theme() Theme               { return s.theme }
func (s *staticRuntimeServices) PrintAbove(...Node)         {}
func (s *staticRuntimeServices) Suspend() error             { return nil }
func (s *staticRuntimeServices) Exec(*exec.Cmd) error       { return nil }
func (s *staticRuntimeServices) LastFrameStats() FrameStats { return FrameStats{} }
func (s *staticRuntimeServices) subscribeFrameStats(time.Duration, func(FrameStats)) Cleanup {
	return func() {}
}
func (s *staticRuntimeServices) quit()                {}
func (s *staticRuntimeServices) appHandle() AppHandle { return noopAppHandle }
