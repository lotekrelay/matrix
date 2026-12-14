package matrix

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

type renderConfig struct {
	width      int
	height     int
	theme      Theme
	hasTheme   bool
	profile    ColorProfile
	hasProfile bool
	caps       Capabilities
	hasCaps    bool
}

// RenderOption configures one-shot static rendering via [RenderString] or [Fprint].
type RenderOption func(*renderConfig)

// WithRenderWidth sets the layout viewport width in terminal cells (default 80).
func WithRenderWidth(w int) RenderOption {
	return func(c *renderConfig) { c.width = w }
}

// WithRenderHeight fixes the rendered height in rows. When unset or <= 0, height auto-fits
// to the rendered node's content height (matching inline rendering semantics).
func WithRenderHeight(h int) RenderOption {
	return func(c *renderConfig) { c.height = h }
}

// WithRenderTheme sets the Neo [Theme] used during static rendering.
func WithRenderTheme(th Theme) RenderOption {
	return func(c *renderConfig) {
		if th.initialized {
			c.theme = th
			c.hasTheme = true
		}
	}
}

// WithRenderProfile overrides the output [ColorProfile] used during static rendering.
func WithRenderProfile(p ColorProfile) RenderOption {
	return func(c *renderConfig) {
		c.profile = p
		c.hasProfile = true
	}
}

// WithRenderCapabilities supplies explicit terminal [Capabilities] for static rendering.
func WithRenderCapabilities(caps Capabilities) RenderOption {
	return func(c *renderConfig) {
		c.caps = caps
		c.hasCaps = true
	}
}

const defaultStaticWidth = 80
const maxAutoStaticHeight = 4096

func buildRenderConfig(opts []RenderOption) renderConfig {
	var cfg renderConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

// RenderString reconciles, lays out, paints, and encodes node once into a styled ANSI string
// without starting a terminal event loop or touching raw terminal state.
func RenderString(node Node, opts ...RenderOption) string {
	return renderNodeString(node, buildRenderConfig(opts))
}

// Fprint renders node once and writes the encoded output to w. When neither [WithRenderProfile]
// nor [WithRenderCapabilities] is provided, Fprint selects [ProfilePlain] for non-TTY writers
// (unless forced via CLICOLOR_FORCE or FORCE_COLOR) and [DetectCapabilities] for TTYs.
func Fprint(w io.Writer, node Node, opts ...RenderOption) error {
	if w == nil {
		return errors.New("matrix: nil writer")
	}
	cfg := buildRenderConfig(opts)
	if !cfg.hasProfile && !cfg.hasCaps {
		if !isWriterTTY(w) && !envColorForced(os.Getenv) {
			cfg.profile = ProfilePlain
			cfg.hasProfile = true
		}
	}
	_, err := io.WriteString(w, renderNodeString(node, cfg))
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

func renderNodeString(node Node, cfg renderConfig) string {
	if node == nil {
		return ""
	}
	w := cfg.width
	if w <= 0 {
		w = defaultStaticWidth
	}
	th := cfg.theme
	if !cfg.hasTheme || !th.initialized {
		th = DefaultDarkTheme()
	}

	var caps Capabilities
	if cfg.hasCaps {
		caps = cfg.caps
	} else {
		caps = DetectCapabilities()
	}
	if cfg.hasProfile {
		caps.ColorProfile = cfg.profile
		if cfg.profile == ProfilePlain {
			caps.OSC8 = false
		} else if !cfg.hasCaps {
			caps.OSC8 = true
		}
	}
	// Static string output cannot negotiate live pixel placements, so fall back to cell/half-block rendering.
	caps.KittyGraphics = false
	caps.ITerm2Graphics = false
	caps.Sixel = false
	caps.NoInput = true
	profile := caps.ColorProfile

	fixedH := cfg.height > 0
	layoutH := cfg.height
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
		host.Root.style.Width = Cells(w)
		host.Root.style.Height = Cells(layoutH)
		rec.computeLayout(host.Root, w, layoutH)
		if fixedH {
			fitH = layoutH
		} else {
			fitH = inlineBlockHeight(host.Root, layoutH)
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
func (s *staticRuntimeServices) SetTheme(Theme)                    {}
func (s *staticRuntimeServices) Theme() Theme                      { return s.theme }
func (s *staticRuntimeServices) PrintAbove(...string)              {}
func (s *staticRuntimeServices) PrintAboveNode(Node)               {}
func (s *staticRuntimeServices) Suspend() error                    { return nil }
func (s *staticRuntimeServices) Exec(*exec.Cmd, func(error)) error { return nil }
func (s *staticRuntimeServices) ExecCommand(ExecCommand, func(error)) error {
	return nil
}
func (s *staticRuntimeServices) quit()                {}
func (s *staticRuntimeServices) appHandle() AppHandle { return noopAppHandle }

// NewColorWriter wraps w to downsample incoming TrueColor, ANSI256, and ANSI16 SGR escape
// sequences to profile (reusing [Color.Downgrade]). Under [ProfilePlain], all SGR and OSC 8
// sequences are stripped. Under [ProfileTrueColor], w is returned directly.
func NewColorWriter(w io.Writer, profile ColorProfile) io.Writer {
	if w == nil {
		return io.Discard
	}
	if profile == ProfileTrueColor {
		return w
	}
	return &colorWriter{
		dst:     w,
		profile: profile,
		dr:      diffRenderer{Profile: profile},
	}
}

type colorWriter struct {
	mu      sync.Mutex
	dst     io.Writer
	profile ColorProfile
	dr      diffRenderer
	pending []byte
	out     []byte
}

func (cw *colorWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	cw.mu.Lock()
	defer cw.mu.Unlock()

	if len(cw.pending) == 0 && bytes.IndexByte(p, 0x1b) < 0 {
		return cw.dst.Write(p)
	}

	var in []byte
	if len(cw.pending) > 0 {
		cw.pending = append(cw.pending, p...)
		in = cw.pending
	} else {
		in = p
	}

	out := cw.out[:0]
	var leftover []byte
	for i := 0; i < len(in); {
		esc := bytes.IndexByte(in[i:], 0x1b)
		if esc < 0 {
			out = append(out, in[i:]...)
			break
		}
		if esc > 0 {
			out = append(out, in[i:i+esc]...)
			i += esc
		}
		if i+1 >= len(in) {
			leftover = in[i:]
			break
		}
		switch in[i+1] {
		case '[':
			j := i + 2
			for j < len(in) && in[j] >= 0x30 && in[j] <= 0x3f {
				j++
			}
			paramEnd := j
			for j < len(in) && in[j] >= 0x20 && in[j] <= 0x2f {
				j++
			}
			if j >= len(in) {
				if len(in)-i < 256 {
					leftover = in[i:]
					i = len(in)
					break
				}
				out = append(out, in[i:]...)
				i = len(in)
				break
			}
			if in[j] >= 0x40 && in[j] <= 0x7e {
				if in[j] == 'm' && paramEnd == j && isSafeSGRParams(string(in[i+2:paramEnd])) {
					out = cw.appendDownsampledSGR(out, in[i+2:paramEnd])
				} else {
					out = append(out, in[i:j+1]...)
				}
				i = j + 1
			} else {
				out = append(out, in[i:j]...)
				i = j
			}

		case ']':
			if cw.profile != ProfilePlain {
				out = append(out, in[i], in[i+1])
				i += 2
				continue
			}
			if len(in)-i < 4 {
				if bytes.HasPrefix([]byte("8;"), in[i+2:]) {
					leftover = in[i:]
					i = len(in)
					break
				}
				out = append(out, in[i], in[i+1])
				i += 2
				continue
			}
			if in[i+2] != '8' || in[i+3] != ';' {
				out = append(out, in[i], in[i+1])
				i += 2
				continue
			}
			j := i + 4
			termEnd := -1
			malformed := false
			for j < len(in) {
				if in[j] == 0x07 {
					termEnd = j + 1
					break
				}
				if in[j] == 0x1b {
					if j+1 >= len(in) {
						leftover = in[i:]
						i = len(in)
						break
					}
					if in[j+1] == '\\' {
						termEnd = j + 2
						break
					}
					malformed = true
					break
				}
				j++
			}
			if len(leftover) > 0 {
				break
			}
			if termEnd > 0 {
				// Strip OSC 8 hyperlink under ProfilePlain.
				i = termEnd
			} else if !malformed && len(in)-i < maxStringSequence {
				leftover = in[i:]
				i = len(in)
			} else {
				out = append(out, in[i], in[i+1])
				i += 2
			}

		default:
			out = append(out, in[i], in[i+1])
			i += 2
		}
	}

	if len(leftover) > 0 {
		cw.pending = append(cw.pending[:0], leftover...)
	} else {
		cw.pending = cw.pending[:0]
	}
	cw.out = out

	if len(out) > 0 {
		if _, err := cw.dst.Write(out); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (cw *colorWriter) appendDownsampledSGR(out, params []byte) []byte {
	if cw.profile == ProfilePlain {
		return out
	}
	if len(params) == 0 {
		return append(out, "\x1b[m"...)
	}
	start := len(out)
	out = append(out, '\x1b', '[')

	parts := strings.Split(string(params), ";")
	for i := 0; i < len(parts); i++ {
		tok := parts[i]
		if strings.ContainsRune(tok, ':') {
			sub := strings.Split(tok, ":")
			if sub[0] == "38" || sub[0] == "48" || sub[0] == "58" {
				if c, ok := parseSGRColonColor(sub[1:]); ok {
					out = cw.emitColorParam(out, start, sub[0], c)
				}
				continue
			}
			out = appendSGRParam(out, start, tok)
			continue
		}
		if tok == "" {
			out = appendSGRParam(out, start, "0")
			continue
		}
		n, err := strconv.Atoi(tok)
		if err != nil {
			continue
		}
		switch {
		case n == 38 || n == 48 || n == 58:
			if i+1 >= len(parts) {
				continue
			}
			switch parts[i+1] {
			case "5":
				if i+2 >= len(parts) {
					continue
				}
				idx := parseSGRByte(parts[i+2])
				i += 2
				out = cw.emitColorParam(out, start, tok, ANSI256(idx))
			case "2":
				if i+4 >= len(parts) {
					continue
				}
				r := parseSGRByte(parts[i+2])
				g := parseSGRByte(parts[i+3])
				b := parseSGRByte(parts[i+4])
				i += 4
				out = cw.emitColorParam(out, start, tok, RGB(r, g, b))
			}
		case n >= 30 && n <= 37:
			out = cw.emitColorParam(out, start, "38", ANSI16(uint8(n-30)))
		case n >= 90 && n <= 97:
			out = cw.emitColorParam(out, start, "38", ANSI16(uint8(n-90+8)))
		case n >= 40 && n <= 47:
			out = cw.emitColorParam(out, start, "48", ANSI16(uint8(n-40)))
		case n >= 100 && n <= 107:
			out = cw.emitColorParam(out, start, "48", ANSI16(uint8(n-100+8)))
		case n == 39 || n == 49:
			if cw.profile != ProfileNone {
				out = appendSGRParam(out, start, tok)
			}
		case n == 59:
			if cw.profile == ProfileANSI256 {
				out = appendSGRParam(out, start, tok)
			}
		default:
			out = appendSGRParam(out, start, tok)
		}
	}

	if len(out) == start+2 {
		return out[:start]
	}
	return append(out, 'm')
}

func (cw *colorWriter) emitColorParam(out []byte, start int, code string, c Color) []byte {
	dc := c.Downgrade(cw.profile)
	if !dc.IsSet() {
		return out
	}
	if code == "58" {
		if cw.profile == ProfileANSI256 {
			out = appendSGRParam(out, start, "58;5;")
			return strconv.AppendUint(out, uint64(dc.toANSI256()), 10)
		}
		return out
	}
	return cw.dr.appendColor(appendSGRParam(out, start, ""), dc, code == "48")
}

func parseSGRColonColor(args []string) (Color, bool) {
	if len(args) == 0 {
		return NoColor, false
	}
	switch args[0] {
	case "5":
		if len(args) < 2 {
			return NoColor, false
		}
		return ANSI256(parseSGRByte(args[1])), true
	case "2":
		if len(args) >= 5 {
			// 2:<colorspace>:r:g:b
			return RGB(parseSGRByte(args[2]), parseSGRByte(args[3]), parseSGRByte(args[4])), true
		}
		if len(args) >= 4 {
			// 2:r:g:b
			return RGB(parseSGRByte(args[1]), parseSGRByte(args[2]), parseSGRByte(args[3])), true
		}
	}
	return NoColor, false
}

func parseSGRByte(s string) uint8 {
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
