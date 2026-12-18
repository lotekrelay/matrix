package matrix_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestColorProfileEnvDetectionAndDowngrade(t *testing.T) {
	cases := []struct {
		name string
		env  []string
		want m.ColorProfile
	}{
		{"truecolor", []string{"TERM=xterm-256color", "COLORTERM=truecolor"}, m.ProfileTrueColor},
		{"256color", []string{"TERM=xterm-256color"}, m.ProfileANSI256},
		{"dumb_is_plain", []string{"TERM=dumb", "COLORTERM=truecolor"}, m.ProfilePlain},
		{"dumb_forced_clicolor", []string{"TERM=dumb", "CLICOLOR_FORCE=1"}, m.ProfileANSI16},
		{"dumb_forced_color_1", []string{"TERM=dumb", "FORCE_COLOR=1"}, m.ProfileANSI16},
		{"dumb_forced_color_2", []string{"TERM=dumb", "FORCE_COLOR=2"}, m.ProfileANSI256},
		{"dumb_forced_color_3", []string{"TERM=dumb", "FORCE_COLOR=3"}, m.ProfileTrueColor},
		{"dumb_no_color_and_force_color_stays_plain", []string{"TERM=dumb", "NO_COLOR=1", "FORCE_COLOR=1"}, m.ProfilePlain},
		{"dumb_no_color_and_clicolor_force_stays_plain", []string{"TERM=dumb", "NO_COLOR=1", "CLICOLOR_FORCE=1"}, m.ProfilePlain},
		{"no_color_wins_over_clicolor_force", []string{"TERM=xterm-256color", "NO_COLOR=1", "CLICOLOR_FORCE=1"}, m.ProfileNone},
		{"no_color_wins_over_clicolor", []string{"TERM=xterm-256color", "NO_COLOR=1", "CLICOLOR=1"}, m.ProfileNone},
		{"clicolor_zero", []string{"TERM=xterm-256color", "CLICOLOR=0"}, m.ProfileNone},
		{"clicolor_zero_overridden_by_force", []string{"TERM=xterm-256color", "CLICOLOR=0", "CLICOLOR_FORCE=1"}, m.ProfileANSI256},
		{"clicolor_force_zero_ignored", []string{"TERM=xterm-256color", "CLICOLOR=0", "CLICOLOR_FORCE=0"}, m.ProfileNone},
		{"force_color_zero", []string{"TERM=xterm-256color", "FORCE_COLOR=0"}, m.ProfileNone},
		{"force_color_false", []string{"TERM=xterm-256color", "FORCE_COLOR=false"}, m.ProfileNone},
		{"force_color_3_on_linux", []string{"TERM=linux", "FORCE_COLOR=3"}, m.ProfileTrueColor},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			caps := m.DetectCapabilitiesEnv(tc.env)
			if caps.ColorProfile != tc.want {
				t.Fatalf("DetectCapabilitiesEnv(%v).ColorProfile = %v, want %v", tc.env, caps.ColorProfile, tc.want)
			}
		})
	}

	c := m.RGB(200, 100, 50)
	if got := c.Downgrade(m.ProfilePlain); got != m.NoColor {
		t.Fatalf("Downgrade(ProfilePlain) = %v, want NoColor", got)
	}
	if got := c.Downgrade(m.ProfileNone); got != m.NoColor {
		t.Fatalf("Downgrade(ProfileNone) = %v, want NoColor", got)
	}
}

func TestRenderStringProfilesAndWidgets(t *testing.T) {
	type row struct{ Name, Status string }
	node := m.VStack(
		m.Card(m.CardProps{Title: "Deploy", Subtitle: "v2"},
			m.RichText(m.Props{},
				m.S("Build ", m.NewStyle().Bold().FGColor(m.Hex("#ff4422"))),
				m.S("docs", m.NewStyle().Link("https://example.com/docs").Underline()),
			),
		),
		m.Table(m.TableProps[row]{
			Rows: []row{{"api", "healthy"}, {"web", "ready"}},
			Columns: []m.TableColumn[row]{
				{Title: "Service", Cell: func(r row, _ bool) m.Node { return m.Text(r.Name) }},
				{Title: "State", Cell: func(r row, _ bool) m.Node { return m.Text(r.Status) }},
			},
		}),
		m.Tree(m.TreeProps{
			Style: m.NewStyle().H(3),
			Roots: []m.TreeNode{{ID: "root", Label: "cluster", Expanded: true, Children: []m.TreeNode{{ID: "n1", Label: "node-a"}}}},
		}),
		m.Plot(m.PlotProps{Values: []float64{1, 4, 2, 8, 5}, Style: m.NewStyle().H(3)}),
		m.Grid(m.Props{Style: m.NewStyle().Grid(m.Fr(1), m.Fr(1))}, m.Text("G1"), m.Text("G2")),
		m.Responsive(m.NewStyle().WPct(100).H(1), func(r m.Rect) m.Node {
			if r.W >= 40 {
				return m.Text("resp-wide")
			}
			return m.Text("resp-narrow")
		}),
	).Gap(1)

	tc := m.RenderString(node,
		m.WithWindowSize(50, 0),
		m.WithTheme(m.DefaultDarkTheme()),
		m.WithColorProfile(m.ProfileTrueColor),
	)
	for _, want := range []string{"Deploy", "Build", "docs", "api", "healthy", "cluster", "node-a", "G1", "G2", "resp-wide"} {
		if !strings.Contains(tc, want) {
			t.Fatalf("expected TrueColor RenderString to contain %q:\n%s", want, tc)
		}
	}
	if !strings.Contains(tc, "\x1b[") || !strings.Contains(tc, "38;2;") {
		t.Fatalf("expected TrueColor SGR codes in RenderString:\n%q", tc)
	}
	if !strings.Contains(tc, "\x1b]8;;https://example.com/docs\x1b\\") {
		t.Fatalf("expected OSC 8 hyperlink in TrueColor RenderString:\n%q", tc)
	}

	// ProfileANSI256 emits 256-color sequences, not 24-bit RGB.
	s256 := m.RenderString(m.Text("hello", m.NewStyle().FGColor(m.Hex("#ff4422"))), m.WithColorProfile(m.ProfileANSI256))
	if !strings.Contains(s256, "38;5;") || strings.Contains(s256, "38;2;") {
		t.Fatalf("expected ANSI256 SGR in RenderString, got %q", s256)
	}

	// ProfileANSI16 emits 4-bit SGR color codes.
	s16 := m.RenderString(m.Text("hello", m.NewStyle().FGColor(m.Hex("#ff4422"))), m.WithColorProfile(m.ProfileANSI16))
	if strings.Contains(s16, "38;2;") || strings.Contains(s16, "38;5;") || !strings.Contains(s16, "\x1b[") {
		t.Fatalf("expected ANSI16 SGR in RenderString, got %q", s16)
	}

	// ProfileNone keeps bold/underline attributes while omitting color sequences.
	sNone := m.RenderString(m.Text("hello", m.NewStyle().Bold().FGColor(m.Hex("#ff4422"))), m.WithColorProfile(m.ProfileNone))
	if !strings.Contains(sNone, "\x1b[1m") || strings.Contains(sNone, "38;") || strings.Contains(sNone, "48;") {
		t.Fatalf("expected ProfileNone to keep bold and strip colors, got %q", sNone)
	}

	// ProfilePlain strips ALL SGR and OSC 8 sequences.
	sPlain := m.RenderString(node, m.WithWindowSize(50, 0), m.WithColorProfile(m.ProfilePlain))
	if strings.Contains(sPlain, "\x1b") {
		t.Fatalf("expected ProfilePlain RenderString to contain zero escape sequences, got %q", sPlain)
	}
	if !strings.Contains(sPlain, "Deploy") || !strings.Contains(sPlain, "docs") || !strings.Contains(sPlain, "resp-wide") {
		t.Fatalf("expected ProfilePlain RenderString to keep text content:\n%s", sPlain)
	}

	// Explicit WithWindowSize height fixes row count; auto height shrinks tightly.
	fixed := m.RenderString(m.Text("one"), m.WithWindowSize(20, 4), m.WithColorProfile(m.ProfilePlain))
	if got := len(strings.Split(fixed, "\n")); got != 4 {
		t.Fatalf("expected 4 rows with WithWindowSize(20, 4), got %d: %q", got, fixed)
	}
	auto := m.RenderString(m.Text("one"), m.WithWindowSize(20, 0), m.WithColorProfile(m.ProfilePlain))
	if auto != "one" {
		t.Fatalf("expected auto-fit RenderString to trim trailing blanks and rows, got %q", auto)
	}

	// Regression: RenderString with HPct(100) or ThemeProvider in auto-height mode must resolve
	// true intrinsic height (2 rows) and NEVER explode to 4,096 lines!
	pctNode := m.Box(m.Props{Style: m.NewStyle().WPct(100).HPct(100).Col()},
		m.Text("row-1"),
		m.Text("row-2"),
	)
	pctOut := m.RenderString(pctNode, m.WithWindowSize(30, 0), m.WithColorProfile(m.ProfilePlain))
	pctLines := strings.Split(pctOut, "\n")
	if len(pctLines) != 2 || pctLines[0] != "row-1" || pctLines[1] != "row-2" {
		t.Fatalf("RenderString with HPct(100) produced %d lines, want 2: %q", len(pctLines), pctOut)
	}

	tpNode := m.ThemeProvider(m.ThemeProviderProps{DefaultMode: m.ModeDark},
		m.VStack(m.Text("tp-1"), m.Text("tp-2")),
	)
	tpOut := m.RenderString(tpNode, m.WithWindowSize(30, 0), m.WithColorProfile(m.ProfilePlain))
	tpLines := strings.Split(tpOut, "\n")
	if len(tpLines) != 2 || tpLines[0] != "tp-1" || tpLines[1] != "tp-2" {
		t.Fatalf("RenderString with ThemeProvider produced %d lines, want 2: %q", len(tpLines), tpOut)
	}

	// WithCapabilities disables live Kitty/Sixel pixel escapes in static output and falls back to cells.
	caps := m.Capabilities{ColorProfile: m.ProfileTrueColor, KittyGraphics: true, Sixel: true, OSC8: true}
	plotOut := m.RenderString(m.Plot(m.PlotProps{Values: []float64{2, 6, 3, 9}, Style: m.NewStyle().H(3)}),
		m.WithWindowSize(20, 0), m.WithCapabilities(caps))
	if strings.Contains(plotOut, "\x1b_G") || strings.Contains(plotOut, "\x1bP") {
		t.Fatalf("static RenderString must not emit Kitty/Sixel pixel escapes: %q", plotOut)
	}
}

func TestFprintAutoDetectsNonTTYAndForceColor(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")

	styled := m.Text("status ok", m.NewStyle().Bold().FGColor(m.Hex("#22cc88")))

	// Non-TTY buffer without force -> ProfilePlain (zero ANSI escapes).
	var plainBuf bytes.Buffer
	if err := m.Fprint(&plainBuf, styled); err != nil {
		t.Fatalf("Fprint failed: %v", err)
	}
	if strings.Contains(plainBuf.String(), "\x1b") || plainBuf.String() != "status ok" {
		t.Fatalf("expected plain output on non-TTY buffer, got %q", plainBuf.String())
	}

	// Explicit WithColorProfile overrides non-TTY plain default.
	var explicitBuf bytes.Buffer
	if err := m.Fprint(&explicitBuf, styled, m.WithColorProfile(m.ProfileTrueColor)); err != nil {
		t.Fatalf("Fprint explicit failed: %v", err)
	}
	if !strings.Contains(explicitBuf.String(), "38;2;") {
		t.Fatalf("expected TrueColor SGR when explicitly requested, got %q", explicitBuf.String())
	}

	// CLICOLOR_FORCE=1 enables color even on non-TTY writer.
	t.Setenv("CLICOLOR_FORCE", "1")
	var forcedBuf bytes.Buffer
	if err := m.Fprint(&forcedBuf, styled); err != nil {
		t.Fatalf("Fprint forced failed: %v", err)
	}
	if !strings.Contains(forcedBuf.String(), "\x1b[") {
		t.Fatalf("expected ANSI styling under CLICOLOR_FORCE=1 on non-TTY, got %q", forcedBuf.String())
	}

	// NO_COLOR wins over CLICOLOR_FORCE -> still plain on non-TTY.
	t.Setenv("NO_COLOR", "1")
	var noColorBuf bytes.Buffer
	if err := m.Fprint(&noColorBuf, styled); err != nil {
		t.Fatalf("Fprint NO_COLOR failed: %v", err)
	}
	if strings.Contains(noColorBuf.String(), "\x1b") {
		t.Fatalf("expected NO_COLOR to override CLICOLOR_FORCE on non-TTY, got %q", noColorBuf.String())
	}
}

func TestPrintAboveNodes(t *testing.T) {
	var appHandle m.AppHandle
	app := m.View(func(c *m.Ctx) m.Node {
		appHandle = m.UseApp(c)
		return m.Box(m.Props{Style: m.NewStyle().H(1)}, m.Text("LivePrompt"))
	})

	vt := matrixtest.NewVT(60, 10)
	term := matrixtest.NewTerminal(60, 10)
	h := matrixtest.Render(t, app(), matrixtest.WithTerminal(term), matrixtest.WithRootOptions(m.WithInline()))
	vt.Feed(term.TakeOutput())

	// 1. Root.PrintAbove renders styled RichText nodes with SGR & OSC 8 while keeping control chars inert.
	h.Root().PrintAbove(
		m.RichText(m.Props{},
			m.S("OK", m.NewStyle().Bold().FGColor(m.RGB(10, 200, 120))),
			m.S(" "),
			m.S("Docs", m.NewStyle().Link("https://example.com")),
			m.S(" \x1b[2A\x1b[2J\x1b[?1049h\x1b]2;HijackedTitle\x07SAFE"),
		),
	)
	h.Flush()
	raw := term.TakeOutput()
	vt.Feed(raw)

	if !utf8.ValidString(raw) {
		t.Fatalf("PrintAbove emitted invalid UTF-8: %q", raw)
	}
	if !strings.Contains(raw, "38;2;10;200;120") || !strings.Contains(raw, "OK") {
		t.Fatalf("expected styled SGR preserved in PrintAbove: %q", raw)
	}
	if !strings.Contains(raw, "\x1b]8;;https://example.com\x1b\\") || !strings.Contains(raw, "Docs\x1b]8;;\x1b\\") {
		t.Fatalf("expected safe OSC 8 preserved in PrintAbove: %q", raw)
	}
	for _, forbidden := range []string{"\x1b[2A", "\x1b[2J", "\x1b[?1049h", "\x1b]2;"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("PrintAbove leaked dangerous sequence %q: %q", forbidden, raw)
		}
	}
	if vt.Title == "HijackedTitle" || vt.UsedAlt {
		t.Fatalf("PrintAbove drove terminal state (title=%q alt=%v)", vt.Title, vt.UsedAlt)
	}

	// 2. AppHandle.PrintAbove renders full component nodes cleanly into scrollback above live UI!
	appHandle.PrintAbove(m.Card(m.CardProps{Title: "Summary"}, m.Text("All checks green", m.NewStyle().Bold())))
	h.Flush()
	rawNode := term.TakeOutput()
	vt.Feed(rawNode)
	combined := strings.Join(vt.History, "\n") + "\n" + vt.Text()
	if !strings.Contains(combined, "Summary") || !strings.Contains(combined, "All checks green") || !strings.Contains(vt.Text(), "LivePrompt") {
		t.Fatalf("expected PrintAbove card above live inline UI:\n%s", combined)
	}
	if !strings.Contains(rawNode, "\x1b[1") {
		t.Fatalf("expected styled SGR output from PrintAbove: %q", rawNode)
	}
}

func TestRuntimeOptionsProfileSizeFilterAndPlainLiveRoot(t *testing.T) {
	// 1. WithColorProfile(ProfilePlain) survives startup probe AND emits ZERO \x1b escapes in live Root!
	term := matrixtest.NewTerminal(80, 24)
	term.Respond(func(written []byte) []byte {
		s := string(written)
		var r strings.Builder
		if strings.Contains(s, "\x1b[>0q") {
			r.WriteString("\x1bP>|kitty(0.35.0)\x1b\\")
		}
		if strings.Contains(s, "\x1b[c") {
			r.WriteString("\x1b[?62;4c")
		}
		return []byte(r.String())
	})

	live := matrixtest.Run(t,
		m.Box(m.Props{Style: m.NewStyle().BGColor(m.Hex("#112233"))},
			m.RichText(m.Props{},
				m.S("PlainOnly", m.NewStyle().Bold().FGColor(m.Hex("#ff0000")).Link("https://example.com")),
			),
		),
		matrixtest.WithTerminal(term),
		matrixtest.WithProbe(),
		matrixtest.WithRootOptions(
			m.WithColorProfile(m.ProfilePlain),
			m.WithWindowSize(44, 9),
		),
	)
	live.WaitText("PlainOnly")
	if got := live.Root().Capabilities().ColorProfile; got != m.ProfilePlain {
		t.Fatalf("expected WithColorProfile(ProfilePlain) to survive probe, got %v", got)
	}
	if sz := live.Root().WindowSize(); sz.W != 44 || sz.H != 9 {
		t.Fatalf("expected WithWindowSize(44, 9), got %+v", sz)
	}

	// Regression: live Root running with ProfilePlain (no probe) emits ZERO '\x1b' bytes across
	// mount, live state updates, inline PrintAbove, and clean shutdown!
	plainTerm := matrixtest.NewTerminal(50, 8)
	plainApp := m.View(func(c *m.Ctx) m.Node {
		count, setCount := m.UseState(c, 0)
		app := m.UseApp(c)
		m.UseKey(c, func(ev *m.KeyEvent) {
			if ev.Matches("+") {
				app.PrintAbove(m.Text("above-plain", m.NewStyle().Bold().FGColor(m.Hex("#00ff00"))))
				setCount(count + 1)
			}
		})
		return m.Box(m.Props{Style: m.NewStyle().BGColor(m.Hex("#223344"))},
			m.RichText(m.Props{},
				m.S("ZeroESC ", m.NewStyle().Bold().FGColor(m.Hex("#ff3366")).Link("https://go.dev")),
				m.S(strings.Repeat("x", count+1), m.NewStyle().Underline()),
			),
		)
	})
	livePlain := matrixtest.Run(t, plainApp(),
		matrixtest.WithTerminal(plainTerm),
		matrixtest.WithRootOptions(
			m.WithColorProfile(m.ProfilePlain),
			m.WithInline(),
			m.WithoutSignals(),
		),
	)
	livePlain.WaitText("ZeroESC x")
	livePlain.Input("+")
	livePlain.WaitText("ZeroESC xx")
	_ = livePlain.Stop()
	plainRaw := plainTerm.Output()
	if strings.Contains(plainRaw, "\x1b") {
		t.Fatalf("ProfilePlain live Root emitted ESC sequence(s): %q", plainRaw)
	}
	if !strings.Contains(plainRaw, "ZeroESC xx") || !strings.Contains(plainRaw, "above-plain") {
		t.Fatalf("ProfilePlain live Root missing expected plain text: %q", plainRaw)
	}

	// 2. WithEventFilter drops blocked keys and rewrites remapped keys.
	var seen []string
	filterApp := m.View(func(c *m.Ctx) m.Node {
		m.UseKey(c, func(ev *m.KeyEvent) {
			seen = append(seen, ev.String())
		})
		return m.Text("filter-test")
	})
	h := matrixtest.Render(t, filterApp(), matrixtest.WithRootOptions(
		m.WithWindowSize(32, 6),
		m.WithEventFilter(func(ev m.Event) m.Event {
			ke, ok := ev.(m.KeyEvent)
			if !ok {
				return ev
			}
			if ke.Matches("x") {
				return nil // drop 'x'
			}
			if ke.Matches("a") {
				ke.Rune = 'b' // remap 'a' -> 'b'
				return ke
			}
			return ev
		}),
	))
	if sz := h.Root().WindowSize(); sz.W != 32 || sz.H != 6 {
		t.Fatalf("expected WithWindowSize(32, 6), got %+v", sz)
	}
	h.Press("x")
	h.Press("a")
	h.Press("c")
	if got := strings.Join(seen, ","); got != "b,c" {
		t.Fatalf("expected filtered keys 'b,c', got %q", got)
	}
}

type gatedResumeTerminal struct {
	*matrixtest.Terminal
	gated        atomic.Bool
	frozen       atomic.Bool
	resumeCount  atomic.Int32
	suspendCount atomic.Int32
}

func (g *gatedResumeTerminal) GateOutputOnSuspend() { g.gated.Store(true) }
func (g *gatedResumeTerminal) ResumeOutput() {
	g.frozen.Store(false)
	g.resumeCount.Add(1)
}
func (g *gatedResumeTerminal) SuspendProcess() error {
	g.frozen.Store(true)
	g.suspendCount.Add(1)
	return nil
}
func (g *gatedResumeTerminal) Write(p []byte) (int, error) {
	if g.frozen.Load() {
		return len(p), nil
	}
	return g.Terminal.Write(p)
}

func TestEventFilterResumeAckAndSwallowedDoubleCtrlC(t *testing.T) {
	// 1. Regression: WithEventFilter dropping ResizeEvent{Resumed: true} MUST still acknowledge
	// resume (ResumeOutput + UseResume) so terminal output is NOT left frozen!
	term := &gatedResumeTerminal{Terminal: matrixtest.NewTerminal(50, 8)}
	var hookResumed atomic.Int32
	app := m.View(func(c *m.Ctx) m.Node {
		m.UseResume(c, func() { hookResumed.Add(1) })
		return m.Text("resume-ready")
	})

	live := matrixtest.Run(t, app(),
		matrixtest.WithTerminal(term.Terminal),
		matrixtest.WithRootOptions(
			m.WithTerminal(term),
			m.WithoutSignals(),
			m.WithEventFilter(func(ev m.Event) m.Event {
				if _, ok := ev.(m.ResizeEvent); ok {
					return nil // Drop ResizeEvent including Resumed: true!
				}
				return ev
			}),
		),
	)
	live.WaitText("resume-ready")
	if !term.gated.Load() {
		t.Fatal("expected GateOutputOnSuspend to be enabled on live Root")
	}

	if err := live.Root().Suspend(); err != nil {
		t.Fatalf("Suspend failed: %v", err)
	}
	if !term.frozen.Load() {
		t.Fatal("expected output gate frozen after Suspend")
	}

	// Deliver SIGCONT resume event through the EventFilter that returns nil.
	live.Root().Dispatch(m.ResizeEvent{Width: 50, Height: 8, Resumed: true})
	live.WaitFor(func() bool {
		return !term.frozen.Load() && term.resumeCount.Load() > 0 && hookResumed.Load() > 0
	}, 2*time.Second)

	// 2. Regression: WithEventFilter swallowing ctrl+c MUST block double ctrl+c emergency exit!
	var swallowedCtrlC atomic.Int32
	guardApp := m.View(func(c *m.Ctx) m.Node {
		n, setN := m.UseState(c, 0)
		m.UseKey(c, func(ev *m.KeyEvent) {
			if ev.Matches("k") {
				setN(n + 1)
			}
		})
		return m.Textf("alive:%d", n)
	})
	liveNoQuit := matrixtest.Run(t, guardApp(),
		matrixtest.WithRootOptions(
			m.WithoutSignals(),
			m.WithEventFilter(func(ev m.Event) m.Event {
				if ke, ok := ev.(m.KeyEvent); ok && ke.Matches("ctrl+c") {
					swallowedCtrlC.Add(1)
					return nil
				}
				return ev
			}),
		),
	)
	liveNoQuit.WaitText("alive:0")
	// Send two rapid Ctrl+C bytes well within the 400ms emergency window.
	liveNoQuit.Input("\x03\x03")
	liveNoQuit.Input("k")
	liveNoQuit.WaitText("alive:1")
	if got := swallowedCtrlC.Load(); got != 2 {
		t.Fatalf("expected EventFilter to intercept both Ctrl+C presses, got %d", got)
	}
}

type countingRestoreTerminal struct {
	*matrixtest.Terminal
	restoreCalls atomic.Int32
}

func (c *countingRestoreTerminal) Restore() error {
	c.restoreCalls.Add(1)
	return c.Terminal.Restore()
}

func TestPanicRecoveryRestoresTerminalAtMostOnce(t *testing.T) {
	panicApp := m.View(func(c *m.Ctx) m.Node {
		boom, setBoom := m.UseState(c, false)
		m.UseKey(c, func(ev *m.KeyEvent) {
			if ev.Matches("p") {
				setBoom(true)
			}
		})
		if boom {
			panic("render-kaboom")
		}
		return m.Text("healthy")
	})

	// 1. Default mode: catches panic, restores terminal AT MOST ONCE, returns wrapped ErrPanic.
	term1 := &countingRestoreTerminal{Terminal: matrixtest.NewTerminal(40, 8)}
	root1, err := m.CreateRoot(m.WithTerminal(term1), m.WithoutProbe(), m.WithoutSignals())
	if err != nil {
		t.Fatal(err)
	}
	root1.Render(panicApp())
	done1 := make(chan error, 1)
	go func() { done1 <- root1.Run(context.Background()) }()
	deadline := time.Now().Add(2 * time.Second)
	for !term1.RawMode() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	term1.PushInput([]byte("p"))
	select {
	case runErr := <-done1:
		if !errors.Is(runErr, m.ErrPanic) || !strings.Contains(runErr.Error(), "render-kaboom") {
			t.Fatalf("expected wrapped ErrPanic with cause, got %v", runErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for panic recovery")
	}
	if term1.RawMode() {
		t.Fatal("terminal left in raw mode after caught panic")
	}
	if calls := term1.restoreCalls.Load(); calls != 1 {
		t.Fatalf("expected term.Restore() called exactly once on caught panic, got %d", calls)
	}

	// 2. WithoutCatchPanics: restores terminal AT MOST ONCE, then re-panics cleanly.
	term2 := &countingRestoreTerminal{Terminal: matrixtest.NewTerminal(40, 8)}
	root2, err := m.CreateRoot(m.WithTerminal(term2), m.WithoutProbe(), m.WithoutSignals(), m.WithoutCatchPanics())
	if err != nil {
		t.Fatal(err)
	}
	root2.Render(panicApp())
	panicked := make(chan any, 1)
	go func() {
		defer func() { panicked <- recover() }()
		_ = root2.Run(context.Background())
	}()
	deadline = time.Now().Add(2 * time.Second)
	for !term2.RawMode() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	term2.PushInput([]byte("p"))
	select {
	case rec := <-panicked:
		if rec == nil || !strings.Contains(toString(rec), "render-kaboom") {
			t.Fatalf("expected original panic under WithoutCatchPanics, got %v", rec)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for re-panic")
	}
	if term2.RawMode() {
		t.Fatal("terminal left in raw mode after WithoutCatchPanics re-panic")
	}
	if calls := term2.restoreCalls.Load(); calls != 1 {
		t.Fatalf("expected term.Restore() called exactly once on WithoutCatchPanics, got %d", calls)
	}
}

func toString(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case error:
		return s.Error()
	default:
		return ""
	}
}

func extractOSC7577Payloads(raw string) []string {
	var out []string
	const prefix = "\x1b]7577;"
	for {
		idx := strings.Index(raw, prefix)
		if idx < 0 {
			return out
		}
		raw = raw[idx+len(prefix):]
		end := strings.Index(raw, "\x1b\\")
		if end < 0 {
			return out
		}
		out = append(out, raw[:end])
		raw = raw[end+2:]
	}
}

func verifyOSC7577MAC(t *testing.T, payload, token string) string {
	t.Helper()
	body, mac, ok := strings.Cut(payload, ":mac=")
	if !ok {
		t.Fatalf("missing :mac= in OSC 7577 payload %q", payload)
	}
	sum := sha256.Sum256([]byte(body + ":" + token))
	want := hex.EncodeToString(sum[:])
	if mac != want {
		t.Fatalf("OSC 7577 MAC mismatch: got %s, want %s (body=%q)", mac, want, body)
	}
	return body
}

func TestOSC7577ProgramResumeAndTokenStripping(t *testing.T) {
	const token = "super-secret-7577-token"

	// 1. Without OSC7577_TOKEN, no OSC 7577 sequence is emitted.
	noTokTerm := matrixtest.NewTerminal(60, 10)
	hNoTok := matrixtest.Render(t,
		m.Window(m.WindowProps{
			Resume: &m.ProgramResume{Command: "myapp", Args: []string{"--resume", "s1"}},
		}),
		matrixtest.WithTerminal(noTokTerm),
		matrixtest.WithRootOptions(m.WithEnv([]string{"TERM=xterm-256color"})),
	)
	_ = hNoTok
	if payloads := extractOSC7577Payloads(noTokTerm.TakeOutput()); len(payloads) != 0 {
		t.Fatalf("expected zero OSC 7577 sequences without token, got %v", payloads)
	}

	// 2. With OSC7577_TOKEN via WithEnv: emits signed report, clears on unmount, clears/re-emits across Exec,
	// and strips OSC7577_TOKEN from child subprocesses!
	setEnabled := func(bool) {}
	app := m.View(func(c *m.Ctx) m.Node {
		on, setOn := m.UseState(c, true)
		setEnabled = setOn
		var win m.Node
		if on {
			win = m.Window(m.WindowProps{
				Resume: &m.ProgramResume{
					Command: "matrix-demo",
					Args:    []string{"--session", "abc 123"},
					Dir:     "/tmp/proj",
					Label:   "Demo Session",
				},
			})
		}
		return m.Box(m.Props{}, win, m.Text("resume-test"))
	})

	term := matrixtest.NewTerminal(60, 10)
	h := matrixtest.Render(t, app(),
		matrixtest.WithTerminal(term),
		matrixtest.WithRootOptions(m.WithEnv([]string{"TERM=xterm-256color", "OSC7577_TOKEN=" + token})),
	)
	payloads := extractOSC7577Payloads(term.TakeOutput())
	if len(payloads) != 1 {
		t.Fatalf("expected 1 OSC 7577 report on mount, got %v", payloads)
	}
	body := verifyOSC7577MAC(t, payloads[0], token)
	wantArgv := "argv=" + base64.StdEncoding.EncodeToString([]byte("matrix-demo")) + "," +
		base64.StdEncoding.EncodeToString([]byte("--session")) + "," +
		base64.StdEncoding.EncodeToString([]byte("abc 123"))
	wantCwd := "cwd=" + base64.StdEncoding.EncodeToString([]byte("/tmp/proj"))
	wantLabel := "label=" + base64.StdEncoding.EncodeToString([]byte("Demo Session"))
	for _, part := range []string{wantArgv, wantCwd, wantLabel} {
		if !strings.Contains(body, part) {
			t.Fatalf("expected %q in OSC 7577 body %q", part, body)
		}
	}

	// Exec clears resume on ReleaseTerminal, strips OSC7577_TOKEN from child env, and re-emits on RestoreTerminal!
	t.Setenv("OSC7577_TOKEN", token)
	var childOut bytes.Buffer
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "set")
	} else {
		cmd = exec.Command("sh", "-c", `printf "TOK=%s" "$OSC7577_TOKEN"`)
	}
	cmd.Stdout = &childOut
	cmd.Stderr = &childOut
	if err := h.Root().Exec(cmd); err != nil {
		t.Fatalf("Exec failed: %v", err)
	}
	if strings.Contains(childOut.String(), token) {
		t.Fatalf("OSC7577_TOKEN leaked into child process: %q", childOut.String())
	}
	execPayloads := extractOSC7577Payloads(term.TakeOutput())
	if len(execPayloads) < 2 {
		t.Fatalf("expected clear + re-emit OSC 7577 across Exec, got %v", execPayloads)
	}
	clearBody := verifyOSC7577MAC(t, execPayloads[0], token)
	if !strings.Contains(clearBody, ":clear=1") {
		t.Fatalf("expected :clear=1 on Exec release, got %q", clearBody)
	}
	resumeBody := verifyOSC7577MAC(t, execPayloads[len(execPayloads)-1], token)
	if !strings.Contains(resumeBody, wantArgv) {
		t.Fatalf("expected re-emitted OSC 7577 after Exec restore, got %q", resumeBody)
	}

	// Explicit cmd.Env containing OSC7577_TOKEN is also stripped.
	var childOut2 bytes.Buffer
	var cmd2 *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd2 = exec.Command("cmd", "/c", "set")
	} else {
		cmd2 = exec.Command("sh", "-c", `printf "TOK=%s;KEEP=%s" "$OSC7577_TOKEN" "$KEEP"`)
	}
	cmd2.Env = []string{"KEEP=yes", "OSC7577_TOKEN=" + token}
	cmd2.Stdout = &childOut2
	if err := h.Root().Exec(cmd2); err != nil {
		t.Fatalf("Exec with explicit env failed: %v", err)
	}
	if strings.Contains(childOut2.String(), token) || !strings.Contains(childOut2.String(), "KEEP=yes") {
		t.Fatalf("explicit env scrubbing mismatch: %q", childOut2.String())
	}
	term.TakeOutput()

	// Unmounting Window clears OSC 7577.
	h.Root().FlushSync(func() { setEnabled(false) })
	unmountPayloads := extractOSC7577Payloads(term.TakeOutput())
	if len(unmountPayloads) != 1 || !strings.Contains(verifyOSC7577MAC(t, unmountPayloads[0], token), ":clear=1") {
		t.Fatalf("expected signed :clear=1 on Window unmount, got %v", unmountPayloads)
	}
}

type suspendableTerminal struct {
	*matrixtest.Terminal
	suspended atomic.Bool
}

func (s *suspendableTerminal) SuspendProcess() error {
	s.suspended.Store(true)
	return nil
}

func TestOSC7577SuspendAndResumeReEmits(t *testing.T) {
	const token = "suspend-7577-token"
	term := &suspendableTerminal{Terminal: matrixtest.NewTerminal(60, 10)}
	root, err := m.CreateRoot(
		m.WithTerminal(term),
		m.WithoutProbe(),
		m.WithoutSignals(),
		m.WithEnv([]string{"TERM=xterm-256color", "OSC7577_TOKEN=" + token}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Unmount()
	root.FlushSync(func() {
		root.Render(m.Box(m.Props{},
			m.Window(m.WindowProps{
				Resume: &m.ProgramResume{Command: "editor", Args: []string{"main.go"}},
			}),
			m.Text("suspendable"),
		))
	})
	if got := extractOSC7577Payloads(term.TakeOutput()); len(got) != 1 {
		t.Fatalf("expected initial OSC 7577 emit, got %v", got)
	}

	if err := root.Suspend(); err != nil {
		t.Fatalf("Suspend failed: %v", err)
	}
	if !term.suspended.Load() {
		t.Fatal("expected SuspendProcess to be called")
	}
	suspendPayloads := extractOSC7577Payloads(term.TakeOutput())
	if len(suspendPayloads) != 1 || !strings.Contains(verifyOSC7577MAC(t, suspendPayloads[0], token), ":clear=1") {
		t.Fatalf("expected signed :clear=1 on Suspend, got %v", suspendPayloads)
	}

	// Simulate SIGCONT delivery via ResizeEvent{Resumed: true}.
	root.Dispatch(m.ResizeEvent{Width: 60, Height: 10, Resumed: true})
	resumePayloads := extractOSC7577Payloads(term.TakeOutput())
	if len(resumePayloads) != 1 {
		t.Fatalf("expected OSC 7577 re-emitted on resume after Suspend, got %v", resumePayloads)
	}
	body := verifyOSC7577MAC(t, resumePayloads[0], token)
	if !strings.Contains(body, "argv="+base64.StdEncoding.EncodeToString([]byte("editor"))) {
		t.Fatalf("unexpected resumed OSC 7577 body: %q", body)
	}
}

func TestDiffWireOptimizationsMatchVT(t *testing.T) {
	vt := matrixtest.NewVT(80, 16)
	st := matrixtest.NewStage(t, vt)
	bg := m.RGB(24, 30, 42)
	st.Element = m.Box(m.Props{Style: m.NewStyle().W(80).H(16).BGColor(bg).Col()},
		m.Text("Short header", m.NewStyle().Bold().FGColor(m.RGB(230, 235, 245))),
		m.Text("Line two", m.NewStyle().FGColor(m.RGB(180, 200, 220))),
		m.Text("Line three", m.NewStyle().FGColor(m.RGB(160, 180, 200))),
	)
	raw := st.Frame()
	if diff := st.Mismatch(0); diff != "" {
		t.Fatalf("initial frame VT mismatch: %s", diff)
	}
	if !strings.Contains(raw, "\x1b[K") {
		t.Fatalf("expected trailing blank runs to use EL (CSI K) for compact wire output")
	}

	// Partial update modifying scattered cells across rows.
	st.Element = m.Box(m.Props{Style: m.NewStyle().W(80).H(16).BGColor(bg).Col()},
		m.Text("Short header!", m.NewStyle().Bold().FGColor(m.RGB(230, 235, 245))),
		m.Text("Line two", m.NewStyle().FGColor(m.RGB(180, 200, 220))),
		m.Text("Line 3", m.NewStyle().FGColor(m.RGB(160, 180, 200))),
	)
	st.Frame()
	if diff := st.Mismatch(0); diff != "" {
		t.Fatalf("updated frame VT mismatch: %s", diff)
	}

	// Verify short leftward cursor motion on the same row uses compact BS (\b) and matches VT.
	st.Element = m.Box(m.Props{Style: m.NewStyle().W(80).H(16).BGColor(bg).Col()},
		m.Text("Short header?", m.NewStyle().Bold().FGColor(m.RGB(230, 235, 245))),
		m.Text("Line two", m.NewStyle().FGColor(m.RGB(180, 200, 220))),
		m.Text("Line 3", m.NewStyle().FGColor(m.RGB(160, 180, 200))),
	)
	st.Frame()
	if diff := st.Mismatch(0); diff != "" {
		t.Fatalf("short leftward move VT mismatch: %s", diff)
	}

	// Regression: diff.go with InScreen: true and non-default BG must NOT emit CSI K (GNU screen bce quirk).
	vtScreen := matrixtest.NewVT(80, 16)
	screenCaps := m.Capabilities{ColorProfile: m.ProfileTrueColor, InScreen: true}
	stScreen := matrixtest.NewStage(t, vtScreen, matrixtest.WithCapabilities(screenCaps))
	stScreen.Element = m.Box(m.Props{Style: m.NewStyle().W(80).H(16).BGColor(bg).Col()},
		m.Text("GNU screen safe", m.NewStyle().Bold().FGColor(m.RGB(230, 235, 245))),
	)
	rawScreen := stScreen.Frame()
	if diff := stScreen.Mismatch(0); diff != "" {
		t.Fatalf("InScreen frame VT mismatch: %s", diff)
	}
	if strings.Contains(rawScreen, "\x1b[K") {
		t.Fatalf("InScreen with non-default BG emitted CSI K: %q", rawScreen)
	}
}

func TestQueryCursorPositionAndCursorColor(t *testing.T) {
	term := matrixtest.NewTerminal(80, 24)
	var cprReply atomic.Value
	cprReply.Store("\x1b[7;15R")
	var suppressCPR atomic.Bool
	term.Respond(func(written []byte) []byte {
		s := string(written)
		var out strings.Builder
		if strings.Contains(s, "\x1b[6n") {
			if !suppressCPR.Load() {
				out.WriteString(cprReply.Load().(string))
			}
		}
		if strings.Contains(s, "\x1b]12;?\x07") {
			out.WriteString("\x1b]12;rgb:ff00/8000/4000\x07")
		}
		return []byte(out.String())
	})

	var keyCount atomic.Int32
	var lastKey atomic.Value
	lastKey.Store("")
	app := m.View(func(c *m.Ctx) m.Node {
		m.UseKey(c, func(ev *m.KeyEvent) {
			keyCount.Add(1)
			lastKey.Store(ev.String())
		})
		return m.Text("query-ready")
	})

	live := matrixtest.Run(t, app(), matrixtest.WithTerminal(term))
	live.WaitText("query-ready")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// 1. Multi-row CPR (row=7, col=15 -> 0-based X=14, Y=6).
	x, y, err := live.Root().QueryCursorPosition(ctx)
	if err != nil {
		t.Fatalf("QueryCursorPosition failed: %v", err)
	}
	if x != 14 || y != 6 {
		t.Fatalf("QueryCursorPosition = (%d, %d), want (14, 6)", x, y)
	}

	// 2. Top-row CPR (row=1, col=5 -> X=4, Y=0) disambiguated from Ctrl+F3 while querying!
	cprReply.Store("\x1b[1;5R")
	x2, y2, err := live.Root().QueryCursorPosition(ctx)
	if err != nil {
		t.Fatalf("top-row QueryCursorPosition failed: %v", err)
	}
	if x2 != 4 || y2 != 0 {
		t.Fatalf("top-row QueryCursorPosition = (%d, %d), want (4, 0)", x2, y2)
	}

	// 3. OSC 12 cursor color query.
	col, err := live.Root().QueryCursorColor(ctx)
	if err != nil {
		t.Fatalf("QueryCursorColor failed: %v", err)
	}
	if col != m.RGB(0xff, 0x80, 0x40) {
		t.Fatalf("QueryCursorColor = %v, want #ff8040", col)
	}

	// 4. Regression: canceled QueryCursorPosition followed by late CSI 1;5 R MUST be swallowed
	// by the canceled query tombstone and NOT emit a fake modified KeyF3!
	suppressCPR.Store(true)
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer shortCancel()
	if _, _, err := live.Root().QueryCursorPosition(shortCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on unanswered CPR query, got %v", err)
	}
	// Terminal delivers the late top-row CPR reply CSI 1;5 R AFTER cancellation, followed by a marker key 'z'.
	live.Input("\x1b[1;5Rz")
	live.WaitFor(func() bool { return keyCount.Load() >= 1 }, 2*time.Second)
	if gotCount, gotKey := keyCount.Load(), lastKey.Load().(string); gotCount != 1 || gotKey != "z" {
		t.Fatalf("late CSI 1;5 R after canceled CPR leaked as fake keystroke: count=%d lastKey=%q", gotCount, gotKey)
	}
	suppressCPR.Store(false)

	// 5. Once no CPR query is in flight, \x1b[1;2R still decodes as Shift+F3!
	live.Input("\x1b[1;2R")
	live.WaitFor(func() bool { return keyCount.Load() >= 2 }, 2*time.Second)
	if got := lastKey.Load().(string); got != "shift+f3" {
		t.Fatalf("expected Shift+F3 when not querying CPR, got %q", got)
	}
}

func TestRootThemeControlsAndNestedAutoTheme(t *testing.T) {
	// 1. Root-owned UseThemeControls works WITHOUT any ThemeProvider (including Density / SetDensity).
	var gotTC m.ThemeControls
	var gotTh m.Theme
	noProviderApp := m.View(func(c *m.Ctx) m.Node {
		gotTC = m.UseThemeControls(c)
		gotTh = m.UseTheme(c)
		return m.Textf("mode=%s light=%s render=%s density=%d", gotTh.Mode, gotTh.Light, gotTh.RenderMode, gotTh.Density)
	})
	h := matrixtest.Render(t, noProviderApp(), matrixtest.WithSize(60, 3))
	h.ExpectText("mode=dark light=top-left render=auto density=0")

	gotTC.ToggleMode()
	h.Flush()
	if gotTh.Mode != m.ModeLight || h.Root().Theme().Mode != m.ModeLight {
		t.Fatalf("Root UseThemeControls.ToggleMode failed: hook=%v root=%v", gotTh.Mode, h.Root().Theme().Mode)
	}

	gotTC.SetDensity(m.DensityCompact)
	h.Flush()
	if gotTC.Density != m.DensityCompact || gotTh.Density != m.DensityCompact || h.Root().Theme().Density != m.DensityCompact {
		t.Fatalf("Root UseThemeControls.SetDensity failed: tc=%v hook=%v root=%v", gotTC.Density, gotTh.Density, h.Root().Theme().Density)
	}

	gotTC.SetLight(m.LightBottomRight)
	gotTC.SetRenderMode(m.RenderText)
	h.Flush()
	if gotTh.Light != m.LightBottomRight || gotTh.RenderMode != m.RenderText {
		t.Fatalf("Root UseThemeControls light/render update failed: light=%v render=%v", gotTh.Light, gotTh.RenderMode)
	}

	// 2. Nested ThemeProvider inside WithAutoTheme inherits mode and NEVER breaks live dark/light switching!
	term := matrixtest.NewTerminal(60, 6)
	term.Respond(func(written []byte) []byte {
		s := string(written)
		var reply strings.Builder
		if strings.Contains(s, "\x1b[?2031$p") {
			reply.WriteString("\x1b[?2031;1$y")
		}
		if strings.Contains(s, "\x1b]11;?\x07") {
			reply.WriteString("\x1b]11;rgb:1010/1010/1414\x07") // Initial dark
		}
		if strings.Contains(s, "\x1b[c") {
			reply.WriteString("\x1b[?62;4c")
		}
		return []byte(reply.String())
	})
	innerView := m.View(func(c *m.Ctx) m.Node {
		th := m.UseTheme(c)
		return m.Textf("nested-mode=%s", th.Mode)
	})
	nestedApp := m.ThemeProvider(m.ThemeProviderProps{}, innerView())
	liveAuto := matrixtest.Run(t, nestedApp,
		matrixtest.WithTerminal(term),
		matrixtest.WithProbe(),
		matrixtest.WithRootOptions(m.WithAutoTheme(), m.WithoutSignals()),
	)
	liveAuto.WaitText("nested-mode=dark")
	// Live DEC 2031 light-mode notification -> must propagate into nested ThemeProvider!
	liveAuto.Input("\x1b[?997;2n")
	liveAuto.WaitText("nested-mode=light")
	// Live DEC 2031 dark-mode notification -> must switch nested ThemeProvider back to dark!
	liveAuto.Input("\x1b[?997;1n")
	liveAuto.WaitText("nested-mode=dark")
}

func TestWindowsCrossCompilation(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
	cmd := exec.Command("go", "vet", ".", "./matrixtest")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("GOOS=windows go vet failed: %v\n%s", err, out)
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestProfilePlainEscapeFreeHygiene(t *testing.T) {
	cases := []struct {
		name   string
		env    []string
		inline bool
		extra  []m.Option
	}{
		{
			name:   "term_dumb_inline",
			env:    []string{"TERM=dumb", "OSC7577_TOKEN=plain-tok"},
			inline: true,
		},
		{
			name:   "term_dumb_alt_pixels",
			env:    []string{"TERM=dumb", "OSC7577_TOKEN=plain-tok"},
			inline: false,
		},
		{
			name:   "xterm_explicit_plain_inline",
			env:    []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=iTerm.app", "OSC7577_TOKEN=plain-tok"},
			inline: true,
			extra:  []m.Option{m.WithColorProfile(m.ProfilePlain)},
		},
		{
			name:   "xterm_explicit_plain_alt_pixels",
			env:    []string{"TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=iTerm.app", "OSC7577_TOKEN=plain-tok"},
			inline: false,
			extra:  []m.Option{m.WithColorProfile(m.ProfilePlain)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pr, pw := io.Pipe()
			defer pw.Close()
			defer pr.Close()

			var out syncBuffer
			var didActions atomic.Bool

			app := m.View(func(c *m.Ctx) m.Node {
				count, setCount := m.UseState(c, 0)
				appH := m.UseApp(c)
				clip := m.UseClipboard(c)
				m.UseKey(c, func(ev *m.KeyEvent) {
					if ev.Matches("x") {
						clip.Copy("clipboard-payload")
						clip.CopyPrimary("primary-payload")
						appH.PrintAbove(
							m.RichText(m.Props{},
								m.S("plain-above", m.NewStyle().Bold().FGColor(m.Hex("#ff3300")).Link("https://example.com")),
							),
						)
						setCount(count + 1)
						didActions.Store(true)
					}
				})
				return m.Box(m.Props{Style: m.NewStyle().WPct(100).Col()},
					m.Window(m.WindowProps{
						Title:      "PlainTitle",
						Progress:   m.NewProgressBar(m.ProgressDefault, 50),
						Status:     m.NewProgramStatus(m.StatusWorking, "building"),
						TerminalFG: m.Hex("#eeeeee"),
						TerminalBG: m.Hex("#111111"),
						Resume:     &m.ProgramResume{Command: "plainapp", Args: []string{"--ok"}},
					}),
					m.Card(m.CardProps{Title: "PlainCard"},
						m.RichText(m.Props{},
							m.S("Hygiene", m.NewStyle().Bold().FGColor(m.Hex("#00ff88")).Link("https://go.dev")),
							m.S(" "),
							m.S(strings.Repeat("+", count+1), m.NewStyle().Underline()),
						),
					),
				)
			})

			opts := []m.Option{
				m.WithIO(pr, &out),
				m.WithEnv(tc.env),
				m.WithWindowSize(48, 10),
				m.WithTitle("StartupTitle"),
				m.WithRenderMode(m.RenderPixels),
				m.WithoutSignals(),
			}
			if tc.inline {
				opts = append(opts, m.WithInline())
			}
			opts = append(opts, tc.extra...)

			root, err := m.CreateRoot(opts...)
			if err != nil {
				t.Fatalf("CreateRoot failed: %v", err)
			}
			if got := root.Capabilities().ColorProfile; got != m.ProfilePlain {
				t.Fatalf("Capabilities().ColorProfile = %v, want ProfilePlain", got)
			}
			root.Render(app())

			runDone := make(chan error, 1)
			go func() { runDone <- root.Run(context.Background()) }()

			deadline := time.Now().Add(2 * time.Second)
			for !strings.Contains(out.String(), "Hygiene +") && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			if !strings.Contains(out.String(), "Hygiene +") {
				root.Quit()
				<-runDone
				t.Fatalf("timed out waiting for initial ProfilePlain render; output=%q", out.String())
			}

			// Trigger clipboard copy, PrintAbove, and live state update.
			if _, err := pw.Write([]byte("x")); err != nil {
				t.Fatalf("write input failed: %v", err)
			}
			deadline = time.Now().Add(2 * time.Second)
			for (!didActions.Load() || !strings.Contains(out.String(), "Hygiene ++")) && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			if !strings.Contains(out.String(), "Hygiene ++") {
				root.Quit()
				<-runDone
				t.Fatalf("timed out waiting for updated ProfilePlain render; output=%q", out.String())
			}
			// Direct Root.PrintAbove must also stay escape-free.
			root.PrintAbove(m.Text("direct-above", m.NewStyle().FGColor(m.Hex("#ff00ff"))))
			if tc.inline {
				deadline = time.Now().Add(2 * time.Second)
				for !strings.Contains(out.String(), "direct-above") && time.Now().Before(deadline) {
					time.Sleep(5 * time.Millisecond)
				}
			}

			root.Quit()
			_ = pw.Close()
			select {
			case err := <-runDone:
				if err != nil {
					t.Fatalf("Root.Run returned error: %v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("timed out waiting for Root.Run shutdown")
			}

			raw := out.String()
			if strings.Contains(raw, "\x1b") {
				t.Fatalf("ProfilePlain (%s) emitted ESC byte(s): %q", tc.name, raw)
			}
			if tc.inline && !strings.Contains(raw, "plain-above") {
				t.Fatalf("ProfilePlain inline (%s) missing PrintAbove text: %q", tc.name, raw)
			}
			if tc.inline && !strings.Contains(raw, "direct-above") {
				t.Fatalf("ProfilePlain inline (%s) missing direct PrintAbove text: %q", tc.name, raw)
			}
		})
	}
}

func TestCapabilitiesOSC8FalseSuppressesHyperlinks(t *testing.T) {
	linkNode := m.RichText(m.Props{},
		m.S("Docs", m.NewStyle().FGColor(m.RGB(12, 180, 240)).Link("https://example.com/docs")),
	)
	noOSC8 := m.Capabilities{
		ColorProfile: m.ProfileTrueColor,
		OSC8:         false,
		SyncOutput:   false,
	}

	// 1. Static RenderString with TrueColor + OSC8=false keeps RGB color, suppresses OSC 8.
	staticOut := m.RenderString(linkNode, m.WithWindowSize(30, 0), m.WithCapabilities(noOSC8))
	if !strings.Contains(staticOut, "Docs") || !strings.Contains(staticOut, "38;2;12;180;240") {
		t.Fatalf("expected TrueColor SGR and text in RenderString, got %q", staticOut)
	}
	if strings.Contains(staticOut, "\x1b]8;") {
		t.Fatalf("RenderString emitted OSC 8 hyperlink when Capabilities.OSC8 == false: %q", staticOut)
	}

	// 2. Live Root (normal frame AND PrintAbove) with TrueColor + OSC8=false suppresses OSC 8.
	term := matrixtest.NewTerminal(40, 6)
	live := matrixtest.Run(t, linkNode,
		matrixtest.WithTerminal(term),
		matrixtest.WithRootOptions(
			m.WithCapabilities(noOSC8),
			m.WithInline(),
			m.WithoutSignals(),
		),
	)
	live.WaitText("Docs")
	live.Root().PrintAbove(
		m.RichText(m.Props{},
			m.S("AboveLink", m.NewStyle().FGColor(m.RGB(200, 100, 50)).Link("https://example.com/above")),
		),
	)
	live.WaitFor(func() bool {
		return strings.Contains(term.Output(), "AboveLink")
	}, 2*time.Second)
	_ = live.Stop()

	raw := term.Output()
	if !strings.Contains(raw, "38;2;12;180;240") || !strings.Contains(raw, "38;2;200;100;50") {
		t.Fatalf("expected TrueColor SGR in live Root output, got %q", raw)
	}
	if strings.Contains(raw, "\x1b]8;") {
		t.Fatalf("live Root emitted OSC 8 hyperlink when Capabilities.OSC8 == false: %q", raw)
	}
}

func TestRenderStringGridTrackPctAutoThemeAndRenderMode(t *testing.T) {
	// 1. Grid with GridRows(TrackPct(50), TrackPct(50)) under auto-height resolves intrinsic height (2 rows, not 4096!).
	gridNode := m.Grid(m.Props{
		Style: m.NewStyle().Grid(m.Fr(1)).GridRows(m.TrackPct(50), m.TrackPct(50)),
	},
		m.Text("grid-row-1"),
		m.Text("grid-row-2"),
	)
	gridOut := m.RenderString(gridNode, m.WithWindowSize(30, 0), m.WithColorProfile(m.ProfilePlain))
	gridLines := strings.Split(gridOut, "\n")
	if len(gridLines) != 2 || gridLines[0] != "grid-row-1" || gridLines[1] != "grid-row-2" {
		t.Fatalf("RenderString Grid TrackPct(50) produced %d lines, want 2: %q", len(gridLines), gridOut)
	}

	// Regression: GridRows(MinMax(TrackPct(50), TrackCells(20))) under auto-height must NOT
	// poison maxLimit to 50% of maxAutoStaticHeight (2048); it must render <= 20 rows.
	minMaxGrid := m.Grid(m.Props{
		Style: m.NewStyle().Grid(m.Fr(1)).GridRows(m.MinMax(m.TrackPct(50), m.TrackCells(20))),
	},
		m.Text("minmax-row"),
	)
	minMaxOut := m.RenderString(minMaxGrid, m.WithWindowSize(30, 0), m.WithColorProfile(m.ProfilePlain))
	minMaxLines := strings.Split(minMaxOut, "\n")
	if len(minMaxLines) > 20 || !strings.Contains(minMaxOut, "minmax-row") {
		t.Fatalf("RenderString Grid MinMax(TrackPct(50), TrackCells(20)) produced %d lines (want <= 20): %q", len(minMaxLines), minMaxOut)
	}

	// 2. RenderString respects WithAutoTheme(dark, light) and WithRenderMode.
	customDark := m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, Primary: m.RGB(10, 20, 30)})
	customLight := m.BuildTheme(m.ThemeOpts{Mode: m.ModeLight, Primary: m.RGB(210, 120, 30)})

	inspectTheme := m.View(func(c *m.Ctx) m.Node {
		th := m.UseTheme(c)
		return m.Textf("mode=%s render=%s primary=%s", th.Mode, th.RenderMode, th.Primary.HexString())
	})

	lightOut := m.RenderString(inspectTheme(),
		m.WithWindowSize(60, 0),
		m.WithAutoTheme(customDark, customLight),
		m.WithRenderMode(m.RenderText),
		m.WithCapabilities(m.Capabilities{
			ColorProfile:     m.ProfilePlain,
			HasBackground:    true,
			BackgroundIsDark: false,
		}),
	)
	if want := "mode=light render=text primary=" + customLight.Primary.HexString(); lightOut != want {
		t.Fatalf("RenderString WithAutoTheme(light) + WithRenderMode(RenderText) = %q, want %q", lightOut, want)
	}

	darkOut := m.RenderString(inspectTheme(),
		m.WithWindowSize(60, 0),
		m.WithAutoTheme(customDark, customLight),
		m.WithRenderMode(m.RenderPixels),
		m.WithCapabilities(m.Capabilities{
			ColorProfile:     m.ProfilePlain,
			HasBackground:    true,
			BackgroundIsDark: true,
		}),
	)
	if want := "mode=dark render=pixels primary=" + customDark.Primary.HexString(); darkOut != want {
		t.Fatalf("RenderString WithAutoTheme(dark) + WithRenderMode(RenderPixels) = %q, want %q", darkOut, want)
	}

	// Via COLORFGBG env light detection without explicit Capabilities.
	envLightOut := m.RenderString(inspectTheme(),
		m.WithWindowSize(60, 0),
		m.WithAutoTheme(customDark, customLight),
		m.WithEnv([]string{"TERM=dumb", "COLORFGBG=0;15"}),
	)
	if !strings.Contains(envLightOut, "mode=light") || !strings.Contains(envLightOut, customLight.Primary.HexString()) {
		t.Fatalf("RenderString WithAutoTheme via COLORFGBG=0;15 = %q", envLightOut)
	}
}

func TestWithCapabilitiesSurvivesActiveProbe(t *testing.T) {
	term := matrixtest.NewTerminal(60, 10)
	var probed atomic.Bool
	term.Respond(func(written []byte) []byte {
		s := string(written)
		var reply strings.Builder
		if strings.Contains(s, "\x1b[>0q") {
			probed.Store(true)
			reply.WriteString("\x1bP>|kitty(0.35.0)\x1b\\")
		}
		if strings.Contains(s, "\x1b[c") {
			probed.Store(true)
			reply.WriteString("\x1b[?62;4c")
		}
		if strings.Contains(s, "\x1b]11;?\x07") {
			probed.Store(true)
			reply.WriteString("\x1b]11;rgb:ffff/ffff/ffff\x07")
		}
		return []byte(reply.String())
	})

	customCaps := m.Capabilities{
		ColorProfile:     m.ProfileANSI256,
		SyncOutput:       false,
		OSC8:             false,
		OSC52:            false,
		KittyGraphics:    false,
		Sixel:            false,
		HasBackground:    true,
		BackgroundIsDark: true,
		TerminalName:     "pinned-custom",
	}

	live := matrixtest.Run(t, m.Text("caps-pinned"),
		matrixtest.WithTerminal(term),
		matrixtest.WithProbe(),
		matrixtest.WithRootOptions(
			m.WithCapabilities(customCaps),
			m.WithoutSignals(),
		),
	)
	live.WaitText("caps-pinned")

	got := live.Root().Capabilities()
	if got != customCaps {
		t.Fatalf("WithCapabilities overwritten by startup probe:\n got=%+v\nwant=%+v", got, customCaps)
	}
	if probed.Load() {
		t.Fatal("startup active probe ran despite explicit WithCapabilities")
	}
}

func TestZeroSizeResumeEventFiresUseResumeOnce(t *testing.T) {
	for _, withFilter := range []bool{false, true} {
		name := "no_filter"
		if withFilter {
			name = "passthrough_filter"
		}
		t.Run(name, func(t *testing.T) {
			var resumeCalls atomic.Int32
			app := m.View(func(c *m.Ctx) m.Node {
				m.UseResume(c, func() { resumeCalls.Add(1) })
				return m.Text("resume-once")
			})

			var rootOpts []m.Option
			if withFilter {
				rootOpts = append(rootOpts, m.WithEventFilter(func(ev m.Event) m.Event { return ev }))
			}
			h := matrixtest.Render(t, app(), matrixtest.WithSize(40, 6), matrixtest.WithRootOptions(rootOpts...))
			h.Dispatch(m.ResizeEvent{Width: 0, Height: 0, Resumed: true})
			h.Flush()

			if got := resumeCalls.Load(); got != 1 {
				t.Fatalf("ResizeEvent{0, 0, Resumed: true} fired UseResume %d times, want 1", got)
			}
		})
	}
}

func TestQueryCursorColorCancelNoDesyncAndCPRGraceExpiry(t *testing.T) {
	term := matrixtest.NewTerminal(80, 24)
	var suppressColor atomic.Bool
	var colorReply atomic.Value
	colorReply.Store("\x1b]12;rgb:1212/3434/5656\x07")
	var suppressCPR atomic.Bool

	term.Respond(func(written []byte) []byte {
		s := string(written)
		var out strings.Builder
		if strings.Contains(s, "\x1b]12;?\x07") && !suppressColor.Load() {
			out.WriteString(colorReply.Load().(string))
		}
		if strings.Contains(s, "\x1b[6n") && !suppressCPR.Load() {
			out.WriteString("\x1b[3;4R")
		}
		return []byte(out.String())
	})

	var keyCount atomic.Int32
	var lastKey atomic.Value
	lastKey.Store("")
	app := m.View(func(c *m.Ctx) m.Node {
		m.UseKey(c, func(ev *m.KeyEvent) {
			keyCount.Add(1)
			lastKey.Store(ev.String())
		})
		return m.Text("query-desync-ready")
	})

	live := matrixtest.Run(t, app(), matrixtest.WithTerminal(term), matrixtest.WithRootOptions(m.WithoutSignals()))
	live.WaitText("query-desync-ready")

	// 1. Canceled QueryCursorColor (terminal never replies) followed by a valid QueryCursorColor
	// must deliver the second query's reply cleanly with no off-by-one cascade desync.
	suppressColor.Store(true)
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	_, err := live.Root().QueryCursorColor(shortCtx)
	shortCancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on unanswered QueryCursorColor, got %v", err)
	}

	suppressColor.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got1, err := live.Root().QueryCursorColor(ctx)
	if err != nil {
		t.Fatalf("second QueryCursorColor after canceled query failed: %v", err)
	}
	if got1 != m.RGB(0x12, 0x34, 0x56) {
		t.Fatalf("second QueryCursorColor = %v, want #123456", got1)
	}

	// Verify a third query also stays perfectly synchronized.
	colorReply.Store("\x1b]12;rgb:aaaa/bbbb/cccc\x07")
	got2, err := live.Root().QueryCursorColor(ctx)
	if err != nil {
		t.Fatalf("third QueryCursorColor failed: %v", err)
	}
	if got2 != m.RGB(0xaa, 0xbb, 0xcc) {
		t.Fatalf("third QueryCursorColor = %v, want #aabbcc", got2)
	}

	// 2. Canceled QueryCursorPosition whose terminal NEVER replies: once the late-CPR grace
	// expires (>200ms), modified F3 (CSI 1;2 R) must decode normally instead of being swallowed.
	suppressCPR.Store(true)
	cprCtx, cprCancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	_, _, err = live.Root().QueryCursorPosition(cprCtx)
	cprCancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on unanswered QueryCursorPosition, got %v", err)
	}

	time.Sleep(260 * time.Millisecond)
	live.Input("\x1b[1;2R")
	live.WaitFor(func() bool { return keyCount.Load() >= 1 }, 2*time.Second)
	if got := lastKey.Load().(string); got != "shift+f3" {
		t.Fatalf("after CPR grace expiry, CSI 1;2 R decoded as %q, want shift+f3", got)
	}
}

type countingRawTerminal struct {
	*matrixtest.Terminal
	enterRawCalls atomic.Int32
	restoreCalls  atomic.Int32
}

func (c *countingRawTerminal) EnterRaw() error {
	c.enterRawCalls.Add(1)
	return c.Terminal.EnterRaw()
}

func (c *countingRawTerminal) Restore() error {
	c.restoreCalls.Add(1)
	return c.Terminal.Restore()
}

func TestHeadlessExecDoesNotEnterRawMode(t *testing.T) {
	term := &countingRawTerminal{Terminal: matrixtest.NewTerminal(60, 10)}
	h := matrixtest.Render(t, m.Text("headless"), matrixtest.WithTerminal(term.Terminal), matrixtest.WithRootOptions(m.WithTerminal(term)))

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "rem")
	} else {
		cmd = exec.Command("sh", "-c", "true")
	}
	if err := h.Root().Exec(cmd); err != nil {
		t.Fatalf("headless Exec failed: %v", err)
	}
	if calls := term.enterRawCalls.Load(); calls != 0 {
		t.Fatalf("headless Exec entered raw mode %d time(s), want 0", calls)
	}
	if calls := term.restoreCalls.Load(); calls != 0 {
		t.Fatalf("headless Exec called Restore %d time(s) without raw mode, want 0", calls)
	}
	if term.RawMode() {
		t.Fatal("headless Exec left terminal in raw mode")
	}
}

func TestWithCapabilitiesAndColorProfileOverridePreservesCaps(t *testing.T) {
	var out syncBuffer
	root, err := m.CreateRoot(
		m.WithIO(strings.NewReader(""), &out),
		m.WithWindowSize(40, 6),
		m.WithCapabilities(m.Capabilities{
			ColorProfile: m.ProfilePlain,
			MouseSGR:     true,
			OSC8:         true,
		}),
		m.WithColorProfile(m.ProfileTrueColor),
		m.WithoutSignals(),
	)
	if err != nil {
		t.Fatalf("CreateRoot failed: %v", err)
	}
	got := root.Capabilities()
	if got.ColorProfile != m.ProfileTrueColor || !got.OSC8 || !got.MouseSGR {
		t.Fatalf("WithCapabilities(ProfilePlain, OSC8/MouseSGR) + WithColorProfile(TrueColor) sanitized caps: %+v", got)
	}
}

func TestConcurrentQueryCursorPositionCancelSwallowsLateReplies(t *testing.T) {
	term := matrixtest.NewTerminal(80, 24)
	querySent := make(chan struct{}, 8)
	term.Respond(func(written []byte) []byte {
		if strings.Contains(string(written), "\x1b[6n") {
			select {
			case querySent <- struct{}{}:
			default:
			}
		}
		return nil
	})

	var keyCount atomic.Int32
	var lastKey atomic.Value
	lastKey.Store("")
	app := m.View(func(c *m.Ctx) m.Node {
		m.UseKey(c, func(ev *m.KeyEvent) {
			keyCount.Add(1)
			lastKey.Store(ev.String())
		})
		return m.Text("concurrent-cpr-ready")
	})

	live := matrixtest.Run(t, app(), matrixtest.WithTerminal(term), matrixtest.WithRootOptions(m.WithoutSignals()))
	live.WaitText("concurrent-cpr-ready")

	waitQuerySent := func(label string) {
		t.Helper()
		select {
		case <-querySent:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %s CPR query write", label)
		}
	}

	type cprRes struct {
		x, y int
		err  error
	}

	// 1. Two concurrent QueryCursorPosition calls: Q1 cancels while Q2 is still waiting.
	// Q2 succeeds on the first reply, then the second top-row reply (CSI 1;6 R) MUST be
	// swallowed as Q1's late reply and NOT emit a fake modified F3 keystroke.
	ctx1, cancel1 := context.WithCancel(context.Background())
	res1Ch := make(chan cprRes, 1)
	go func() {
		x, y, err := live.Root().QueryCursorPosition(ctx1)
		res1Ch <- cprRes{x, y, err}
	}()
	waitQuerySent("Q1")

	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	res2Ch := make(chan cprRes, 1)
	go func() {
		x, y, err := live.Root().QueryCursorPosition(ctx2)
		res2Ch <- cprRes{x, y, err}
	}()
	waitQuerySent("Q2")

	cancel1()
	res1 := <-res1Ch
	if !errors.Is(res1.err, context.Canceled) {
		t.Fatalf("Q1 expected context.Canceled, got %+v", res1)
	}

	live.Input("\x1b[1;5R")
	res2 := <-res2Ch
	if res2.err != nil || res2.x != 4 || res2.y != 0 {
		t.Fatalf("Q2 expected (4, 0, nil), got %+v", res2)
	}

	// Second top-row reply arrives for canceled Q1, followed by marker key 'a'.
	live.Input("\x1b[1;6Ra")
	live.WaitFor(func() bool { return keyCount.Load() >= 1 }, 2*time.Second)
	if gotCount, gotKey := keyCount.Load(), lastKey.Load().(string); gotCount != 1 || gotKey != "a" {
		t.Fatalf("second top-row CPR reply after concurrent cancel leaked fake F3: count=%d lastKey=%q", gotCount, gotKey)
	}

	// Once both in-flight replies have arrived, CSI 1;2 R still decodes as Shift+F3.
	live.Input("\x1b[1;2R")
	live.WaitFor(func() bool { return keyCount.Load() >= 2 }, 2*time.Second)
	if got := lastKey.Load().(string); got != "shift+f3" {
		t.Fatalf("expected shift+f3 after replies drained, got %q", got)
	}

	// 2. Two concurrent cancels both increment cursorPosLateCount so BOTH late top-row replies are swallowed.
	ctx3, cancel3 := context.WithCancel(context.Background())
	res3Ch := make(chan cprRes, 1)
	go func() {
		x, y, err := live.Root().QueryCursorPosition(ctx3)
		res3Ch <- cprRes{x, y, err}
	}()
	waitQuerySent("Q3")

	ctx4, cancel4 := context.WithCancel(context.Background())
	res4Ch := make(chan cprRes, 1)
	go func() {
		x, y, err := live.Root().QueryCursorPosition(ctx4)
		res4Ch <- cprRes{x, y, err}
	}()
	waitQuerySent("Q4")

	cancel3()
	if r3 := <-res3Ch; !errors.Is(r3.err, context.Canceled) {
		t.Fatalf("Q3 expected context.Canceled, got %+v", r3)
	}
	cancel4()
	if r4 := <-res4Ch; !errors.Is(r4.err, context.Canceled) {
		t.Fatalf("Q4 expected context.Canceled, got %+v", r4)
	}

	live.Input("\x1b[1;5R\x1b[1;6Rb")
	live.WaitFor(func() bool { return keyCount.Load() >= 3 }, 2*time.Second)
	if gotCount, gotKey := keyCount.Load(), lastKey.Load().(string); gotCount != 3 || gotKey != "b" {
		t.Fatalf("double concurrent cancel leaked fake F3: count=%d lastKey=%q", gotCount, gotKey)
	}
}

func TestConcurrentReleaseRestoreDuringLiveRender(t *testing.T) {
	term := matrixtest.NewTerminal(60, 14)
	caps := m.Capabilities{
		ColorProfile:  m.ProfileTrueColor,
		KittyGraphics: true,
		SyncOutput:    true,
		OSC8:          true,
		OSC52:         true,
		MouseSGR:      true,
		CellWidthPx:   8,
		CellHeightPx:  16,
	}

	var renderedFrames atomic.Int64
	app := m.View(func(c *m.Ctx) m.Node {
		tick, setTick := m.UseState(c, 0)
		m.UseFrame(c, true, func(_ time.Duration) {
			n := renderedFrames.Add(1)
			setTick(int(n))
		})
		vals := []float64{
			float64((tick % 7) + 1),
			float64(((tick + 2) % 7) + 1),
			float64(((tick + 4) % 7) + 1),
			float64(((tick + 6) % 7) + 1),
		}
		var optWin m.Node
		if tick%2 == 0 {
			optWin = m.Window(m.WindowProps{
				Title:      "Live-" + strings.Repeat("x", tick%5+1),
				Progress:   m.NewProgressBar(m.ProgressDefault, tick%100),
				Status:     m.NewProgramStatus(m.StatusWorking, "frame"),
				TerminalFG: m.Hex("#e0e6f0"),
				TerminalBG: m.Hex("#10141c"),
			})
		}
		return m.Box(m.Props{Style: m.NewStyle().WPct(100).Col()},
			m.Window(m.WindowProps{Title: "Base"}),
			optWin,
			m.Plot(m.PlotProps{Values: vals, Style: m.NewStyle().W(30).H(4)}),
			m.Textf("live-tick=%d", tick),
		)
	})

	live := matrixtest.Run(t, app(),
		matrixtest.WithTerminal(term),
		matrixtest.WithRootOptions(
			m.WithCapabilities(caps),
			m.WithFPS(120),
			m.WithoutSignals(),
		),
	)
	live.WaitFor(func() bool { return renderedFrames.Load() >= 3 }, 2*time.Second)

	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 40 {
				if err := live.Root().ReleaseTerminal(); err != nil {
					errCh <- err
					return
				}
				runtime.Gosched()
				if err := live.Root().RestoreTerminal(); err != nil {
					errCh <- err
					return
				}
				runtime.Gosched()
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent ReleaseTerminal/RestoreTerminal failed: %v", err)
	}

	if err := live.Root().RestoreTerminal(); err != nil {
		t.Fatalf("final RestoreTerminal failed: %v", err)
	}
	before := renderedFrames.Load()
	live.WaitFor(func() bool { return renderedFrames.Load() > before }, 2*time.Second)
	if err := live.Stop(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("live.Stop failed: %v", err)
	}
	if !strings.Contains(term.Output(), "\x1b_G") {
		t.Fatalf("expected active Kitty graphics output during live render stress test")
	}
}

func TestHeadlessRestoreTerminalUseResumeNoDeadlock(t *testing.T) {
	t.Run("callback_calls_release", func(t *testing.T) {
		var rootRef *m.Root
		var resumeRan atomic.Bool
		var callbackErr atomic.Value

		app := m.View(func(c *m.Ctx) m.Node {
			m.UseResume(c, func() {
				resumeRan.Store(true)
				if err := rootRef.ReleaseTerminal(); err != nil {
					callbackErr.Store(err)
				}
			})
			return m.Text("headless-resume-release")
		})

		h := matrixtest.Render(t, app())
		rootRef = h.Root()

		if err := h.Root().ReleaseTerminal(); err != nil {
			t.Fatalf("ReleaseTerminal failed: %v", err)
		}
		done := make(chan error, 1)
		go func() { done <- h.Root().RestoreTerminal() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("RestoreTerminal failed: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("headless RestoreTerminal deadlocked when UseResume called ReleaseTerminal")
		}
		if !resumeRan.Load() {
			t.Fatal("expected UseResume callback to run")
		}
		if v := callbackErr.Load(); v != nil {
			t.Fatalf("ReleaseTerminal inside UseResume failed: %v", v)
		}
	})

	t.Run("callback_calls_exec", func(t *testing.T) {
		var rootRef *m.Root
		var execOnce atomic.Bool
		var execDone atomic.Bool
		var callbackErr atomic.Value

		app := m.View(func(c *m.Ctx) m.Node {
			m.UseResume(c, func() {
				if !execOnce.CompareAndSwap(false, true) {
					return
				}
				var cmd *exec.Cmd
				if runtime.GOOS == "windows" {
					cmd = exec.Command("cmd", "/c", "rem")
				} else {
					cmd = exec.Command("sh", "-c", "true")
				}
				if err := rootRef.Exec(cmd); err != nil {
					callbackErr.Store(err)
					return
				}
				execDone.Store(true)
			})
			return m.Text("headless-resume-exec")
		})

		h := matrixtest.Render(t, app())
		rootRef = h.Root()

		if err := h.Root().ReleaseTerminal(); err != nil {
			t.Fatalf("ReleaseTerminal failed: %v", err)
		}
		done := make(chan error, 1)
		go func() { done <- h.Root().RestoreTerminal() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("RestoreTerminal failed: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("headless RestoreTerminal deadlocked when UseResume called Exec")
		}
		if !execDone.Load() {
			t.Fatalf("expected Exec inside UseResume to complete (err=%v)", callbackErr.Load())
		}
	})
}

type teardownGateTerminal struct {
	*matrixtest.Terminal
	inTeardown   atomic.Bool
	atRestore    chan struct{}
	teardownGate chan struct{}
	restoreOnce  sync.Once
	wroteAfter   atomic.Bool
}

func (g *teardownGateTerminal) Restore() error {
	g.inTeardown.Store(true)
	g.restoreOnce.Do(func() {
		close(g.atRestore)
		<-g.teardownGate
	})
	return g.Terminal.Restore()
}

func (g *teardownGateTerminal) Write(p []byte) (int, error) {
	if g.inTeardown.Load() {
		g.wroteAfter.Store(true)
	}
	return g.Terminal.Write(p)
}

func TestQueriesDuringAndAfterTeardownDoNotWrite(t *testing.T) {
	term := &teardownGateTerminal{
		Terminal:     matrixtest.NewTerminal(60, 12),
		atRestore:    make(chan struct{}),
		teardownGate: make(chan struct{}),
	}
	var releaseGateOnce sync.Once
	releaseGate := func() { releaseGateOnce.Do(func() { close(term.teardownGate) }) }
	defer releaseGate()

	var clipMu sync.Mutex
	var clipHandle m.ClipboardHandle
	app := m.View(func(c *m.Ctx) m.Node {
		clip := m.UseClipboard(c)
		clipMu.Lock()
		clipHandle = clip
		clipMu.Unlock()
		return m.Text("teardown-query-ready")
	})

	root, err := m.CreateRoot(
		m.WithTerminal(term),
		m.WithoutProbe(),
		m.WithoutSignals(),
	)
	if err != nil {
		t.Fatalf("CreateRoot failed: %v", err)
	}
	root.Render(app())

	runDone := make(chan error, 1)
	go func() { runDone <- root.Run(context.Background()) }()

	deadline := time.Now().Add(2 * time.Second)
	for (!term.RawMode() || !strings.Contains(term.Output(), "teardown-query-ready")) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(term.Output(), "teardown-query-ready") {
		root.Quit()
		releaseGate()
		<-runDone
		t.Fatal("timed out waiting for initial render")
	}

	root.Quit()
	select {
	case <-term.atRestore:
	case <-time.After(2 * time.Second):
		releaseGate()
		<-runDone
		t.Fatal("timed out waiting for teardown to reach Restore")
	}

	assertNoWriteQueries := func(phase string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		start := time.Now()
		if _, _, err := root.QueryCursorPosition(ctx); err == nil {
			t.Fatalf("%s: expected QueryCursorPosition to fail, got nil", phase)
		}
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("%s: QueryCursorPosition did not return immediately (%v)", phase, elapsed)
		}

		start = time.Now()
		if _, err := root.QueryCursorColor(ctx); err == nil {
			t.Fatalf("%s: expected QueryCursorColor to fail, got nil", phase)
		}
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("%s: QueryCursorColor did not return immediately (%v)", phase, elapsed)
		}

		clipMu.Lock()
		ch := clipHandle
		clipMu.Unlock()
		ch.RequestRead()
		ch.RequestRead(true)

		if term.wroteAfter.Load() {
			t.Fatalf("%s: query wrote to terminal during/after teardown", phase)
		}
	}

	// 1. During teardown (loopActive is still true, Restore is paused mid-teardown).
	assertNoWriteQueries("during_teardown")

	releaseGate()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Root.Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Root.Run to finish teardown")
	}

	// 2. After teardown completes.
	assertNoWriteQueries("after_teardown")
}

func TestExecHelperProcess(t *testing.T) {
	if os.Getenv("MATRIX_EXEC_HELPER") != "1" {
		return
	}
	_, _ = os.Stderr.WriteString("READY\n")
	_, _ = io.Copy(io.Discard, os.Stdin)
	_, _ = os.Stdout.WriteString("DONE-STDOUT\n")
	if os.Getenv("MATRIX_EXEC_EXIT") == "42" {
		os.Exit(42)
	}
	os.Exit(0)
}

type readyNotifyWriter struct {
	once    sync.Once
	started chan struct{}
	buf     bytes.Buffer
}

func (w *readyNotifyWriter) Write(p []byte) (int, error) {
	n, err := w.buf.Write(p)
	if strings.Contains(w.buf.String(), "READY") {
		w.once.Do(func() { close(w.started) })
	}
	return n, err
}

func TestOffLoopExecQuitMidCommandAndAfterQuit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable failed: %v", err)
	}

	cases := []struct {
		name      string
		exitCode  int
		useCancel bool
	}{
		{name: "clean_exit_on_ctx_cancel", exitCode: 0, useCancel: true},
		{name: "nonzero_exit_on_quit", exitCode: 42, useCancel: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			term := &countingRawTerminal{Terminal: matrixtest.NewTerminal(60, 10)}
			root, err := m.CreateRoot(
				m.WithTerminal(term),
				m.WithoutProbe(),
				m.WithoutSignals(),
			)
			if err != nil {
				t.Fatalf("CreateRoot failed: %v", err)
			}
			root.Render(m.Text("exec-mid-quit"))

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			runDone := make(chan error, 1)
			go func() { runDone <- root.Run(ctx) }()

			deadline := time.Now().Add(2 * time.Second)
			for (!term.RawMode() || !strings.Contains(term.Output(), "exec-mid-quit")) && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			if !strings.Contains(term.Output(), "exec-mid-quit") {
				cancel()
				<-runDone
				t.Fatal("timed out waiting for initial render")
			}

			inR, inW := io.Pipe()
			defer inR.Close()
			var closeInOnce sync.Once
			closeIn := func() { closeInOnce.Do(func() { _ = inW.Close() }) }
			defer closeIn()

			var stdout bytes.Buffer
			readyW := &readyNotifyWriter{started: make(chan struct{})}
			cmd := exec.Command(exe, "-test.run=^TestExecHelperProcess$")
			cmd.Stdin = inR
			cmd.Stdout = &stdout
			cmd.Stderr = readyW
			env := append(os.Environ(), "MATRIX_EXEC_HELPER=1")
			if tc.exitCode != 0 {
				env = append(env, "MATRIX_EXEC_EXIT=42")
			}
			cmd.Env = env

			execDone := make(chan error, 1)
			go func() { execDone <- root.Exec(cmd) }()

			select {
			case <-readyW.started:
			case err := <-execDone:
				t.Fatalf("Exec returned before child reported READY: %v", err)
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for child process to start")
			}

			if tc.useCancel {
				cancel()
			} else {
				root.Quit()
			}

			// Exec must NOT return prematurely while cmd.Run() is still running.
			select {
			case err := <-execDone:
				t.Fatalf("Exec returned prematurely after quit/cancel while child still running: %v", err)
			case <-time.After(50 * time.Millisecond):
			}

			// Allow child to write stdout and exit.
			closeIn()

			select {
			case execErr := <-execDone:
				// Reading stdout immediately verifies no data race with child writing to cmd.Stdout.
				if got := stdout.String(); !strings.Contains(got, "DONE-STDOUT") {
					t.Fatalf("expected DONE-STDOUT in cmd.Stdout, got %q", got)
				}
				if tc.exitCode == 0 {
					if execErr != nil {
						t.Fatalf("expected nil from clean-exiting child, got %v", execErr)
					}
				} else {
					var exitErr *exec.ExitError
					if !errors.As(execErr, &exitErr) || exitErr.ExitCode() != tc.exitCode {
						t.Fatalf("expected ExitError with code %d, got %v", tc.exitCode, execErr)
					}
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for Exec to finish")
			}

			select {
			case runErr := <-runDone:
				if tc.useCancel {
					if runErr != nil && !errors.Is(runErr, context.Canceled) {
						t.Fatalf("unexpected Run error after ctx cancel: %v", runErr)
					}
				} else if runErr != nil {
					t.Fatalf("unexpected Run error after Quit: %v", runErr)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for Run to exit")
			}

			// RestoreTerminal must not pointlessly re-enter raw mode when quit occurred mid-Exec.
			if calls := term.enterRawCalls.Load(); calls != 1 {
				t.Fatalf("expected EnterRaw called once (no re-enter after quit), got %d", calls)
			}

			// Exec called after quit must return context.Canceled and not launch the child.
			afterCmd := exec.Command(exe, "-test.run=^TestExecHelperProcess$")
			afterCmd.Env = append(os.Environ(), "MATRIX_EXEC_HELPER=1")
			if err := root.Exec(afterCmd); !errors.Is(err, context.Canceled) {
				t.Fatalf("Exec after quit returned %v, want context.Canceled", err)
			}
		})
	}
}

func TestOffLoopSuspendDuringLiveKittyRender(t *testing.T) {
	term := &gatedResumeTerminal{Terminal: matrixtest.NewTerminal(60, 14)}
	caps := m.Capabilities{
		ColorProfile:  m.ProfileTrueColor,
		KittyGraphics: true,
		SyncOutput:    true,
		OSC8:          true,
		OSC52:         true,
		MouseSGR:      true,
		CellWidthPx:   8,
		CellHeightPx:  16,
	}

	var renderedFrames atomic.Int64
	var resumeHooks atomic.Int32
	app := m.View(func(c *m.Ctx) m.Node {
		tick, setTick := m.UseState(c, 0)
		m.UseResume(c, func() { resumeHooks.Add(1) })
		m.UseFrame(c, true, func(_ time.Duration) {
			n := renderedFrames.Add(1)
			setTick(int(n))
		})
		vals := []float64{
			float64((tick % 7) + 1),
			float64(((tick + 2) % 7) + 1),
			float64(((tick + 4) % 7) + 1),
			float64(((tick + 6) % 7) + 1),
		}
		return m.Box(m.Props{Style: m.NewStyle().WPct(100).Col()},
			m.Window(m.WindowProps{
				Title:      "SuspendLive",
				Progress:   m.NewProgressBar(m.ProgressDefault, tick%100),
				Status:     m.NewProgramStatus(m.StatusWorking, "anim"),
				TerminalFG: m.Hex("#e0e6f0"),
				TerminalBG: m.Hex("#10141c"),
			}),
			m.Plot(m.PlotProps{Values: vals, Style: m.NewStyle().W(30).H(4)}),
			m.Textf("suspend-tick=%d", tick),
		)
	})

	live := matrixtest.Run(t, app(),
		matrixtest.WithTerminal(term.Terminal),
		matrixtest.WithRootOptions(
			m.WithTerminal(term),
			m.WithCapabilities(caps),
			m.WithFPS(120),
			m.WithoutSignals(),
		),
	)
	live.WaitFor(func() bool { return renderedFrames.Load() >= 3 }, 2*time.Second)

	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 30 {
				if err := live.Root().Suspend(); err != nil {
					errCh <- err
					return
				}
				runtime.Gosched()
				live.Root().Dispatch(m.ResizeEvent{Width: 60, Height: 14, Resumed: true})
				runtime.Gosched()
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent off-loop Suspend failed: %v", err)
	}

	// Ensure final resume unfreezes output and rendering continues cleanly.
	live.Root().Dispatch(m.ResizeEvent{Width: 60, Height: 14, Resumed: true})
	live.WaitFor(func() bool { return !term.frozen.Load() }, 2*time.Second)
	before := renderedFrames.Load()
	live.WaitFor(func() bool { return renderedFrames.Load() > before }, 2*time.Second)

	if err := live.Stop(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("live.Stop failed: %v", err)
	}
	if term.suspendCount.Load() == 0 || term.resumeCount.Load() == 0 || resumeHooks.Load() == 0 {
		t.Fatalf("expected suspend/resume activity, got suspend=%d resume=%d hooks=%d",
			term.suspendCount.Load(), term.resumeCount.Load(), resumeHooks.Load())
	}
	if !strings.Contains(term.Output(), "\x1b_G") {
		t.Fatal("expected Kitty graphics output during 120 FPS Suspend stress test")
	}
}

type clipboardGuardTerminal struct {
	*matrixtest.Terminal
	blockWrites  atomic.Bool
	atRestore    chan struct{}
	teardownGate chan struct{}
	restoreOnce  sync.Once
	wroteBlocked atomic.Bool
	copyCalls    atomic.Int32
}

func (g *clipboardGuardTerminal) Restore() error {
	if g.atRestore != nil {
		g.blockWrites.Store(true)
		g.restoreOnce.Do(func() {
			close(g.atRestore)
			<-g.teardownGate
		})
	}
	return g.Terminal.Restore()
}

func (g *clipboardGuardTerminal) Write(p []byte) (int, error) {
	if g.blockWrites.Load() && len(p) > 0 {
		g.wroteBlocked.Store(true)
	}
	return g.Terminal.Write(p)
}

func (g *clipboardGuardTerminal) CopyClipboard(text string) error {
	g.copyCalls.Add(1)
	if g.blockWrites.Load() {
		g.wroteBlocked.Store(true)
	}
	_, _ = g.Write([]byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"))
	return g.Terminal.CopyClipboard(text)
}

func TestClipboardCopyDuringReleaseTeardownAndPlainWritesZeroBytes(t *testing.T) {
	t.Run("during_release_terminal", func(t *testing.T) {
		term := &clipboardGuardTerminal{Terminal: matrixtest.NewTerminal(60, 10)}
		var clipMu sync.Mutex
		var clipHandle m.ClipboardHandle
		app := m.View(func(c *m.Ctx) m.Node {
			clip := m.UseClipboard(c)
			clipMu.Lock()
			clipHandle = clip
			clipMu.Unlock()
			return m.Textf("clip-rel:%s|%s", clip.Text, clip.Primary)
		})

		live := matrixtest.Run(t, app(),
			matrixtest.WithTerminal(term.Terminal),
			matrixtest.WithRootOptions(m.WithTerminal(term), m.WithoutSignals()),
		)
		live.WaitText("clip-rel:|")

		if err := live.Root().ReleaseTerminal(); err != nil {
			t.Fatalf("ReleaseTerminal failed: %v", err)
		}
		term.TakeOutput()
		term.copyCalls.Store(0)
		term.blockWrites.Store(true)

		clipMu.Lock()
		ch := clipHandle
		clipMu.Unlock()
		ch.Copy("released-sys")
		ch.CopyPrimary("released-pri")

		if term.wroteBlocked.Load() || term.copyCalls.Load() != 0 || term.TakeOutput() != "" {
			t.Fatalf("clip.Copy wrote to terminal while released: blocked=%v copyCalls=%d",
				term.wroteBlocked.Load(), term.copyCalls.Load())
		}

		term.blockWrites.Store(false)
		if err := live.Root().RestoreTerminal(); err != nil {
			t.Fatalf("RestoreTerminal failed: %v", err)
		}
		live.WaitText("clip-rel:released-sys|released-pri")
	})

	t.Run("during_and_after_teardown", func(t *testing.T) {
		term := &clipboardGuardTerminal{
			Terminal:     matrixtest.NewTerminal(60, 10),
			atRestore:    make(chan struct{}),
			teardownGate: make(chan struct{}),
		}
		var releaseGateOnce sync.Once
		releaseGate := func() { releaseGateOnce.Do(func() { close(term.teardownGate) }) }
		defer releaseGate()

		var clipMu sync.Mutex
		var clipHandle m.ClipboardHandle
		app := m.View(func(c *m.Ctx) m.Node {
			clip := m.UseClipboard(c)
			clipMu.Lock()
			clipHandle = clip
			clipMu.Unlock()
			return m.Text("clip-teardown-ready")
		})

		root, err := m.CreateRoot(
			m.WithTerminal(term),
			m.WithoutProbe(),
			m.WithoutSignals(),
		)
		if err != nil {
			t.Fatalf("CreateRoot failed: %v", err)
		}
		root.Render(app())

		runDone := make(chan error, 1)
		go func() { runDone <- root.Run(context.Background()) }()

		deadline := time.Now().Add(2 * time.Second)
		for (!term.RawMode() || !strings.Contains(term.Output(), "clip-teardown-ready")) && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if !strings.Contains(term.Output(), "clip-teardown-ready") {
			root.Quit()
			releaseGate()
			<-runDone
			t.Fatal("timed out waiting for initial render")
		}

		root.Quit()
		select {
		case <-term.atRestore:
		case <-time.After(2 * time.Second):
			releaseGate()
			<-runDone
			t.Fatal("timed out waiting for teardown Restore")
		}

		term.copyCalls.Store(0)
		clipMu.Lock()
		ch := clipHandle
		clipMu.Unlock()

		// 1. During teardown.
		ch.Copy("teardown-sys")
		ch.CopyPrimary("teardown-pri")
		if term.wroteBlocked.Load() || term.copyCalls.Load() != 0 {
			t.Fatalf("clip.Copy wrote to terminal during teardown: blocked=%v copyCalls=%d",
				term.wroteBlocked.Load(), term.copyCalls.Load())
		}

		releaseGate()
		select {
		case err := <-runDone:
			if err != nil {
				t.Fatalf("Root.Run returned error: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for Root.Run exit")
		}

		// 2. After teardown.
		ch.Copy("after-teardown-sys")
		ch.CopyPrimary("after-teardown-pri")
		if term.wroteBlocked.Load() || term.copyCalls.Load() != 0 {
			t.Fatalf("clip.Copy wrote to terminal after teardown: blocked=%v copyCalls=%d",
				term.wroteBlocked.Load(), term.copyCalls.Load())
		}
	})

	t.Run("profile_plain_skips_terminal_write", func(t *testing.T) {
		term := &clipboardGuardTerminal{Terminal: matrixtest.NewTerminal(60, 10)}
		var clipMu sync.Mutex
		var clipHandle m.ClipboardHandle
		app := m.View(func(c *m.Ctx) m.Node {
			clip := m.UseClipboard(c)
			clipMu.Lock()
			clipHandle = clip
			clipMu.Unlock()
			return m.Textf("clip-plain:%s|%s", clip.Text, clip.Primary)
		})

		h := matrixtest.Render(t, app(),
			matrixtest.WithTerminal(term.Terminal),
			matrixtest.WithRootOptions(
				m.WithTerminal(term),
				m.WithColorProfile(m.ProfilePlain),
			),
		)
		term.TakeOutput()
		term.copyCalls.Store(0)
		term.blockWrites.Store(true)

		clipMu.Lock()
		ch := clipHandle
		clipMu.Unlock()
		ch.Copy("plain-sys")
		ch.CopyPrimary("plain-pri")

		if term.wroteBlocked.Load() || term.copyCalls.Load() != 0 || term.TakeOutput() != "" {
			t.Fatalf("ProfilePlain clip.Copy wrote to terminal: blocked=%v copyCalls=%d",
				term.wroteBlocked.Load(), term.copyCalls.Load())
		}

		term.blockWrites.Store(false)
		h.Flush()
		h.ExpectText("clip-plain:plain-sys|plain-pri")
	})
}

func TestResizeCoalescingPreservesPositiveDimensionsOnZeroResume(t *testing.T) {
	var gateMu sync.Mutex
	inKey := make(chan struct{})
	releaseKey := make(chan struct{})
	var resumeCalls atomic.Int32

	app := m.View(func(c *m.Ctx) m.Node {
		sz := m.UseWindowSize(c)
		m.UseResume(c, func() { resumeCalls.Add(1) })
		m.UseKey(c, func(ev *m.KeyEvent) {
			if ev.Matches("b") {
				gateMu.Lock()
				in := inKey
				rel := releaseKey
				gateMu.Unlock()
				close(in)
				<-rel
			}
		})
		return m.Textf("size=%dx%d", sz.W, sz.H)
	})

	live := matrixtest.Run(t, app(),
		matrixtest.WithSize(80, 24),
		matrixtest.WithRootOptions(m.WithoutSignals()),
	)
	live.WaitText("size=80x24")

	runCoalesced := func(first, second m.ResizeEvent, wantW, wantH int, wantResumes int32) {
		t.Helper()
		gateMu.Lock()
		inKey = make(chan struct{})
		releaseKey = make(chan struct{})
		in := inKey
		rel := releaseKey
		gateMu.Unlock()

		live.Input("b")
		select {
		case <-in:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for loop to enter pause gate")
		}

		// Both events enter the queue while the loop is paused in UseKey, guaranteeing coalescing.
		live.Root().Dispatch(first)
		live.Root().Dispatch(second)
		close(rel)

		live.WaitFor(func() bool {
			sz := live.Root().WindowSize()
			return sz.W == wantW && sz.H == wantH && resumeCalls.Load() == wantResumes
		}, 2*time.Second)
	}

	// 1. 0x0 Resumed:true coalescing over a valid resize preserves positive Width/Height and Resumed:true.
	runCoalesced(
		m.ResizeEvent{Width: 111, Height: 33},
		m.ResizeEvent{Width: 0, Height: 0, Resumed: true},
		111, 33, 1,
	)

	// 2. Partial non-positive dimension with Resumed:true also preserves previous positive dimensions.
	runCoalesced(
		m.ResizeEvent{Width: 95, Height: 29},
		m.ResizeEvent{Width: 0, Height: 12, Resumed: true},
		95, 29, 2,
	)

	// 3. Valid resize coalescing over a previous Resumed:true takes the newer dimensions and keeps Resumed:true.
	runCoalesced(
		m.ResizeEvent{Width: 95, Height: 29, Resumed: true},
		m.ResizeEvent{Width: 104, Height: 37},
		104, 37, 3,
	)
}

type slowSuspendTerminal struct {
	*matrixtest.Terminal
	delay        time.Duration
	suspendCalls atomic.Int32
}

func (s *slowSuspendTerminal) SuspendProcess() error {
	s.suspendCalls.Add(1)
	time.Sleep(s.delay)
	return nil
}

func TestUseFrameNoStaleTickAfterExecAndSuspend(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable failed: %v", err)
	}

	const pauseDur = 250 * time.Millisecond
	const maxAllowedDT = 180 * time.Millisecond

	term := &slowSuspendTerminal{
		Terminal: matrixtest.NewTerminal(60, 10),
		delay:    pauseDur,
	}

	var (
		dtMu       sync.Mutex
		dts        []time.Duration
		frameCount atomic.Int64
		onLoopDone = make(chan struct{}, 4)
	)
	var rootRef atomic.Pointer[m.Root]

	app := m.View(func(c *m.Ctx) m.Node {
		n, setN := m.UseState(c, 0)
		m.UseFrame(c, true, func(dt time.Duration) {
			dtMu.Lock()
			dts = append(dts, dt)
			dtMu.Unlock()
			frameCount.Add(1)
		})
		m.UseKey(c, func(ev *m.KeyEvent) {
			switch {
			case ev.Matches("s"):
				// On-loop Suspend without mutating state exercises the non-flushing events.ready path.
				if r := rootRef.Load(); r != nil {
					_ = r.Suspend()
				}
				select {
				case onLoopDone <- struct{}{}:
				default:
				}
			case ev.Matches("w"):
				setN(n + 1)
			}
		})
		return m.Textf("anim:%d", n)
	})

	live := matrixtest.Run(t, app(),
		matrixtest.WithTerminal(term.Terminal),
		matrixtest.WithRootOptions(
			m.WithTerminal(term),
			m.WithFPS(60),
			m.WithoutSignals(),
		),
	)
	rootRef.Store(live.Root())
	live.WaitFor(func() bool { return frameCount.Load() >= 3 }, 2*time.Second)

	// 1. On-loop Suspend via events.ready (non-flushing key handler).
	live.Input("s")
	select {
	case <-onLoopDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for on-loop Suspend")
	}
	afterOnLoop := frameCount.Load()
	live.WaitFor(func() bool { return frameCount.Load() >= afterOnLoop+3 }, 2*time.Second)

	// 2. Off-loop Suspend calls (exercises execCh and wakeCh/drainExecRequests).
	for range 3 {
		live.Input("w")
		if err := live.Root().Suspend(); err != nil {
			t.Fatalf("off-loop Suspend failed: %v", err)
		}
		after := frameCount.Load()
		live.WaitFor(func() bool { return frameCount.Load() >= after+3 }, 2*time.Second)
	}

	// 3. Off-loop Exec running for pauseDur while UseFrame is active.
	inR, inW := io.Pipe()
	defer inR.Close()
	var closeInOnce sync.Once
	closeIn := func() { closeInOnce.Do(func() { _ = inW.Close() }) }
	defer closeIn()

	var stdout bytes.Buffer
	readyW := &readyNotifyWriter{started: make(chan struct{})}
	cmd := exec.Command(exe, "-test.run=^TestExecHelperProcess$")
	cmd.Stdin = inR
	cmd.Stdout = &stdout
	cmd.Stderr = readyW
	cmd.Env = append(os.Environ(), "MATRIX_EXEC_HELPER=1")

	execDone := make(chan error, 1)
	go func() { execDone <- live.Root().Exec(cmd) }()
	select {
	case <-readyW.started:
	case err := <-execDone:
		t.Fatalf("Exec exited before helper reported READY: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for Exec helper to start")
	}
	time.Sleep(pauseDur)
	closeIn()
	select {
	case err := <-execDone:
		if err != nil {
			t.Fatalf("off-loop Exec failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for off-loop Exec to complete")
	}
	afterExec := frameCount.Load()
	live.WaitFor(func() bool { return frameCount.Load() >= afterExec+3 }, 2*time.Second)

	if err := live.Stop(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("live.Stop failed: %v", err)
	}

	dtMu.Lock()
	samples := append([]time.Duration(nil), dts...)
	dtMu.Unlock()
	if len(samples) == 0 {
		t.Fatal("expected UseFrame samples")
	}
	for i, dt := range samples {
		if dt < 0 {
			t.Fatalf("sample[%d]: UseFrame received negative dt=%v", i, dt)
		}
		if dt >= maxAllowedDT {
			t.Fatalf("sample[%d]: UseFrame received stale tick spike dt=%v (want < %v after %v pause)", i, dt, maxAllowedDT, pauseDur)
		}
	}
}

func TestOSC22MouseShapeReleaseAndQuitReset(t *testing.T) {
	caps := m.Capabilities{
		ColorProfile: m.ProfileTrueColor,
		MouseSGR:     true,
		MouseShapes:  true,
		SyncOutput:   true,
	}

	t.Run("queued_mouse_event_while_released_writes_zero_osc22", func(t *testing.T) {
		var moveCount atomic.Int32
		app := m.View(func(_ *m.Ctx) m.Node {
			return m.Box(m.Props{
				Style: m.NewStyle().WPct(100).HPct(100).CursorShape(m.MouseShapePointer),
				OnMouseMove: func(_ *m.MouseEvent) {
					moveCount.Add(1)
				},
			}, m.Text("pointer-zone"))
		})

		term := matrixtest.NewTerminal(40, 8)
		live := matrixtest.Run(t, app(),
			matrixtest.WithTerminal(term),
			matrixtest.WithRootOptions(
				m.WithCapabilities(caps),
				m.WithoutSignals(),
			),
		)
		live.WaitText("pointer-zone")
		term.TakeOutput()

		// Moving over the pointer zone while active emits OSC 22 pointer.
		live.Root().Dispatch(m.MouseEvent{Action: m.MouseMove, X: 4, Y: 2})
		live.WaitFor(func() bool { return moveCount.Load() >= 1 && strings.Contains(term.Output(), "\x1b]22;pointer\x1b\\") }, 2*time.Second)
		term.TakeOutput()

		// ReleaseTerminal must reset OSC 22 back to Auto before restoring.
		if err := live.Root().ReleaseTerminal(); err != nil {
			t.Fatalf("ReleaseTerminal failed: %v", err)
		}
		relOut := term.TakeOutput()
		if !strings.Contains(relOut, "\x1b]22;\x1b\\") {
			t.Fatalf("expected OSC 22 reset on ReleaseTerminal, got %q", relOut)
		}

		// A queued MouseEvent processed while released must write ZERO OSC 22 bytes.
		beforeMoves := moveCount.Load()
		live.Root().Dispatch(m.MouseEvent{Action: m.MouseMove, X: 5, Y: 2})
		live.WaitFor(func() bool { return moveCount.Load() > beforeMoves }, 2*time.Second)
		if got := term.TakeOutput(); strings.Contains(got, "\x1b]22;") {
			t.Fatalf("queued MouseEvent while released emitted OSC 22 sequence: %q", got)
		}

		// Restoring the terminal re-enables OSC 22 sync on the next pointer hover.
		if err := live.Root().RestoreTerminal(); err != nil {
			t.Fatalf("RestoreTerminal failed: %v", err)
		}
		live.WaitText("pointer-zone")
		term.TakeOutput()
		beforeRestoreMoves := moveCount.Load()
		live.Root().Dispatch(m.MouseEvent{Action: m.MouseMove, X: 6, Y: 2})
		live.WaitFor(func() bool {
			return moveCount.Load() > beforeRestoreMoves && strings.Contains(term.Output(), "\x1b]22;pointer\x1b\\")
		}, 2*time.Second)
	})

	t.Run("quit_before_on_loop_release_terminal_resets_osc22", func(t *testing.T) {
		var moveCount atomic.Int32
		var rootRef atomic.Pointer[m.Root]

		app := m.View(func(c *m.Ctx) m.Node {
			m.UseKey(c, func(ev *m.KeyEvent) {
				if ev.Matches("q") {
					if r := rootRef.Load(); r != nil {
						r.Quit()
						_ = r.ReleaseTerminal()
					}
				}
			})
			return m.Box(m.Props{
				Style: m.NewStyle().WPct(100).HPct(100).CursorShape(m.MouseShapePointer),
				OnMouseMove: func(_ *m.MouseEvent) {
					moveCount.Add(1)
				},
			}, m.Text("quit-release-pointer"))
		})

		term := matrixtest.NewTerminal(40, 8)
		root, err := m.CreateRoot(
			m.WithTerminal(term),
			m.WithCapabilities(caps),
			m.WithoutProbe(),
			m.WithoutSignals(),
		)
		if err != nil {
			t.Fatalf("CreateRoot failed: %v", err)
		}
		rootRef.Store(root)
		root.Render(app())

		runDone := make(chan error, 1)
		go func() { runDone <- root.Run(context.Background()) }()

		deadline := time.Now().Add(2 * time.Second)
		for (!term.RawMode() || !strings.Contains(term.Output(), "quit-release-pointer")) && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if !strings.Contains(term.Output(), "quit-release-pointer") {
			root.Quit()
			<-runDone
			t.Fatal("timed out waiting for initial render")
		}

		// Move mouse over pointer zone so OSC 22 is set to pointer.
		root.Dispatch(m.MouseEvent{Action: m.MouseMove, X: 4, Y: 2})
		deadline = time.Now().Add(2 * time.Second)
		for (moveCount.Load() == 0 || !strings.Contains(term.Output(), "\x1b]22;pointer\x1b\\")) && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if !strings.Contains(term.Output(), "\x1b]22;pointer\x1b\\") {
			root.Quit()
			<-runDone
			t.Fatal("expected OSC 22 pointer to be emitted before Quit+ReleaseTerminal")
		}
		term.TakeOutput()

		// Trigger on-loop Quit() immediately followed by ReleaseTerminal().
		term.PushInput([]byte("q"))
		select {
		case err := <-runDone:
			if err != nil {
				t.Fatalf("Root.Run returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for Root.Run to exit")
		}

		out := term.TakeOutput()
		if !strings.Contains(out, "\x1b]22;\x1b\\") {
			t.Fatalf("expected OSC 22 reset (\\x1b]22;\\x1b\\\\) on Quit+ReleaseTerminal, got %q", out)
		}
	})
}

type stallClipboardTerminal struct {
	*matrixtest.Terminal
	entered            chan struct{}
	release            chan struct{}
	enterOnce          sync.Once
	afterAbandon       atomic.Bool
	writesAfterAbandon atomic.Int32
}

func (s *stallClipboardTerminal) CopyClipboard(text string) error {
	s.enterOnce.Do(func() { close(s.entered) })
	<-s.release
	return s.Terminal.CopyClipboard(text)
}

func (s *stallClipboardTerminal) Write(p []byte) (int, error) {
	if s.afterAbandon.Load() && len(p) > 0 {
		s.writesAfterAbandon.Add(1)
	}
	return s.Terminal.Write(p)
}

func TestAbandonedWriteFrameAndConcurrentTerminalLifecycle(t *testing.T) {
	t.Run("abandoned_output_blocks_late_write_frame", func(t *testing.T) {
		term := &stallClipboardTerminal{
			Terminal: matrixtest.NewTerminal(50, 8),
			entered:  make(chan struct{}),
			release:  make(chan struct{}),
		}
		var releaseOnce sync.Once
		unblock := func() { releaseOnce.Do(func() { close(term.release) }) }
		defer unblock()

		var clipMu sync.Mutex
		var clipHandle m.ClipboardHandle
		var setTick func(int)
		app := m.View(func(c *m.Ctx) m.Node {
			tick, set := m.UseState(c, 0)
			clip := m.UseClipboard(c)
			clipMu.Lock()
			clipHandle = clip
			setTick = set
			clipMu.Unlock()
			return m.Textf("abandon-frame:%d", tick)
		})

		root, err := m.CreateRoot(
			m.WithTerminal(term),
			m.WithoutProbe(),
			m.WithoutSignals(),
		)
		if err != nil {
			t.Fatalf("CreateRoot failed: %v", err)
		}
		root.Render(app())

		runDone := make(chan error, 1)
		go func() { runDone <- root.Run(context.Background()) }()

		deadline := time.Now().Add(2 * time.Second)
		for (!term.RawMode() || !strings.Contains(term.Output(), "abandon-frame:0")) && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if !strings.Contains(term.Output(), "abandon-frame:0") {
			root.Quit()
			unblock()
			<-runDone
			t.Fatal("timed out waiting for initial render")
		}

		// Hold termWriteMu via an off-loop CopyClipboard call.
		clipMu.Lock()
		ch := clipHandle
		st := setTick
		clipMu.Unlock()
		copyDone := make(chan struct{})
		go func() {
			defer close(copyDone)
			ch.Copy("hold-term-write-mu")
		}()
		select {
		case <-term.entered:
		case <-time.After(2 * time.Second):
			root.Quit()
			unblock()
			<-runDone
			t.Fatal("timed out waiting for CopyClipboard to hold termWriteMu")
		}

		// Queue a frame whose flusher goroutine will park on termWriteMu.Lock().
		root.FlushSync(func() { st(1) })
		time.Sleep(40 * time.Millisecond)

		// Quit triggers teardown, which abandons the stalled flusher after defaultFlushGrace.
		root.Quit()
		select {
		case err := <-runDone:
			if err != nil {
				t.Fatalf("Root.Run returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			unblock()
			t.Fatal("timed out waiting for Root.Run teardown to abandon stalled write")
		}

		// Unblock termWriteMu; the parked writeFrame must re-check abandoned under termWriteMu and skip Write.
		term.afterAbandon.Store(true)
		unblock()
		<-copyDone
		time.Sleep(30 * time.Millisecond)

		if got := term.writesAfterAbandon.Load(); got != 0 {
			t.Fatalf("parked writeFrame wrote %d time(s) after output was abandoned", got)
		}
	})

	t.Run("concurrent_open_tty_lifecycle_and_write_after_close", func(t *testing.T) {
		inR, inW, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe(in) failed: %v", err)
		}
		defer inR.Close()
		defer inW.Close()
		outR, outW, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe(out) failed: %v", err)
		}
		defer outR.Close()
		defer outW.Close()

		drainDone := make(chan struct{})
		var outBuf bytes.Buffer
		var outMu sync.Mutex
		go func() {
			defer close(drainDone)
			var tmp [256]byte
			for {
				n, rErr := outR.Read(tmp[:])
				if n > 0 {
					outMu.Lock()
					outBuf.Write(tmp[:n])
					outMu.Unlock()
				}
				if rErr != nil {
					return
				}
			}
		}()

		term, err := m.OpenTTY(inR, outW)
		if err != nil {
			t.Fatalf("OpenTTY failed: %v", err)
		}
		if alt, ok := term.(m.AltScreenController); ok {
			alt.SetAltScreen(true)
		}

		readDone := make(chan struct{})
		go func() {
			defer close(readDone)
			var buf [32]byte
			_, _ = term.Read(buf[:])
		}()

		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 20 {
					_ = term.EnterRaw()
					_ = term.Restore()
					_, _, _ = term.Size()
					_, _ = term.Write([]byte("ping"))
					if ca, ok := term.(m.CapabilityApplier); ok {
						ca.ApplyCapabilities(m.Capabilities{ColorProfile: m.ProfileTrueColor, MouseSGR: true})
					}
				}
			}()
		}

		// Close concurrently with transition/write traffic.
		time.Sleep(5 * time.Millisecond)
		var closeWG sync.WaitGroup
		for range 3 {
			closeWG.Add(1)
			go func() {
				defer closeWG.Done()
				_ = term.Close()
			}()
		}
		wg.Wait()
		closeWG.Wait()

		select {
		case <-readDone:
		case <-time.After(2 * time.Second):
			t.Fatal("Read did not unblock after Close")
		}

		// Post-Close EnterRaw and Write must return os.ErrClosed and write zero bytes.
		if err := term.EnterRaw(); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("EnterRaw after Close = %v, want os.ErrClosed", err)
		}
		if n, err := term.Write([]byte("MUST-NOT-WRITE")); !errors.Is(err, os.ErrClosed) || n != 0 {
			t.Fatalf("Write after Close = (%d, %v), want (0, os.ErrClosed)", n, err)
		}
		_ = outW.Close()
		<-drainDone

		outMu.Lock()
		got := outBuf.String()
		outMu.Unlock()
		if strings.Contains(got, "MUST-NOT-WRITE") {
			t.Fatalf("Write after Close leaked bytes to output stream: %q", got)
		}
	})
}

func TestRunUnmountStartupRace(t *testing.T) {
	runCase := func(t *testing.T, premount bool, iterations int) {
		for i := range iterations {
			term := matrixtest.NewTerminal(80, 24)
			root, err := m.CreateRoot(
				m.WithTerminal(term),
				m.WithoutProbe(),
				m.WithoutSignals(),
			)
			if err != nil {
				t.Fatalf("iter %d: CreateRoot failed: %v", i, err)
			}

			var mounted atomic.Int32
			var cleanups atomic.Int32
			var capturedRef atomic.Pointer[m.Ref[*m.HostNode]]

			app := m.View(func(c *m.Ctx) m.Node {
				nodeRef := m.UseRef(c, (*m.HostNode)(nil))
				capturedRef.Store(nodeRef)
				m.UseEffect(c, func() m.Cleanup {
					mounted.Add(1)
					return func() {
						cleanups.Add(1)
					}
				}, m.OnMount)
				return m.Box(m.Props{Ref: nodeRef}, m.Text("startup-race"))
			})
			root.Render(app())
			if premount {
				root.FlushSync(nil)
				if got := mounted.Load(); got != 1 {
					t.Fatalf("iter %d: premount expected mounted=1, got %d", i, got)
				}
				if r := capturedRef.Load(); r == nil || r.Current == nil {
					t.Fatalf("iter %d: premount expected attached ref", i)
				}
			}

			errCh := make(chan error, 1)
			go func() {
				if i%4 == 1 {
					runtime.Gosched()
				}
				errCh <- root.Run(context.Background())
			}()
			if i%4 == 2 {
				runtime.Gosched()
			}
			root.Unmount()

			if term.RawMode() {
				t.Fatalf("iter %d: terminal still in raw mode when Unmount returned", i)
			}
			if premount {
				if got := cleanups.Load(); got != 1 {
					t.Fatalf("iter %d: premount cleanup count = %d when Unmount returned, want 1", i, got)
				}
			}

			select {
			case runErr := <-errCh:
				if runErr != nil {
					t.Fatalf("iter %d: Root.Run returned error: %v", i, runErr)
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("iter %d: timed out waiting for Root.Run to exit after Unmount", i)
			}

			if term.RawMode() {
				t.Fatalf("iter %d: terminal left in raw mode after Run exited", i)
			}
			gotMounted := mounted.Load()
			gotCleanups := cleanups.Load()
			if gotCleanups > 1 {
				t.Fatalf("iter %d: effect cleanup ran %d times, want at most 1", i, gotCleanups)
			}
			if gotCleanups != gotMounted {
				t.Fatalf("iter %d: cleanups=%d != mounted=%d", i, gotCleanups, gotMounted)
			}
			if r := capturedRef.Load(); r != nil && r.Current != nil {
				t.Fatalf("iter %d: ref still attached after Unmount and Run exit", i)
			}
		}
	}

	t.Run("unflushed", func(t *testing.T) {
		runCase(t, false, 100)
	})
	t.Run("premounted", func(t *testing.T) {
		runCase(t, true, 50)
	})
}

func TestWindowScreenInlineDisablesFullPixelAndAllowsPrintAbove(t *testing.T) {
	caps := m.Capabilities{
		ColorProfile:   m.ProfileTrueColor,
		ITerm2Graphics: true,
		CellWidthPx:    10,
		CellHeightPx:   20,
	}

	// 1. Alt-screen root + RenderPixels + iTerm2 switching to <Window Screen={ScreenInline}>
	// disables full-pixel mode, avoids OSC 1337 / CSI H, and emits PrintAbove cleanly.
	term := matrixtest.NewTerminal(40, 8)
	root, err := m.CreateRoot(
		m.WithTerminal(term),
		m.WithAltScreen(),
		m.WithRenderMode(m.RenderPixels),
		m.WithoutProbe(),
		m.WithoutSignals(),
		m.WithCapabilities(caps),
	)
	if err != nil {
		t.Fatalf("CreateRoot (alt) failed: %v", err)
	}
	defer root.Unmount()

	root.Render(m.Box(m.Props{}, m.Window(m.WindowProps{Screen: m.ScreenInline}), m.Text("inline-ui")))
	root.PrintAbove(m.Text("above-ok"))
	root.FlushSync(nil)

	raw := term.TakeOutput()
	if !strings.Contains(raw, "above-ok") {
		t.Fatalf("expected PrintAbove output %q in inline mode, got %q", "above-ok", raw)
	}
	if !strings.Contains(raw, "inline-ui") {
		t.Fatalf("expected inline UI text %q in output, got %q", "inline-ui", raw)
	}
	if strings.Contains(raw, "\x1b]1337;File=") {
		t.Fatalf("unexpected full-frame iTerm2 image emitted in Window ScreenInline mode: %q", raw)
	}
	if strings.Contains(raw, "\x1b[H") {
		t.Fatalf("unexpected cursor-home CSI H emitted in Window ScreenInline mode: %q", raw)
	}
	if term.AltScreen() {
		t.Fatal("expected terminal alt-screen to be disabled after Window ScreenInline")
	}

	// 2. Reverse: WithInline() + RenderPixels + iTerm2 switching to <Window Screen={ScreenAlt}>
	// activates full-pixel mode and emits full-frame iTerm2 (OSC 1337).
	term2 := matrixtest.NewTerminal(40, 8)
	root2, err := m.CreateRoot(
		m.WithTerminal(term2),
		m.WithInline(),
		m.WithRenderMode(m.RenderPixels),
		m.WithoutProbe(),
		m.WithoutSignals(),
		m.WithCapabilities(caps),
	)
	if err != nil {
		t.Fatalf("CreateRoot (inline) failed: %v", err)
	}
	defer root2.Unmount()

	root2.Render(m.Box(m.Props{}, m.Window(m.WindowProps{Screen: m.ScreenAlt}), m.Text("alt-ui")))
	root2.FlushSync(nil)

	rawAlt := term2.TakeOutput()
	if !strings.Contains(rawAlt, "\x1b]1337;File=") {
		t.Fatalf("expected full-frame iTerm2 image in Window ScreenAlt mode, got %q", rawAlt)
	}
	if !term2.AltScreen() {
		t.Fatal("expected terminal alt-screen to be enabled after Window ScreenAlt")
	}

	// PrintAbove called while in full-pixel alt-screen must not leave stale lines queued
	// that later leak when switching back to inline mode.
	root2.PrintAbove(m.Text("stale-alt-above"))
	root2.FlushSync(nil)
	term2.TakeOutput()

	root2.Render(m.Box(m.Props{}, m.Window(m.WindowProps{Screen: m.ScreenInline}), m.Text("back-inline")))
	root2.FlushSync(nil)

	rawBack := term2.TakeOutput()
	if !strings.Contains(rawBack, "back-inline") {
		t.Fatalf("expected %q after switching back to inline mode, got %q", "back-inline", rawBack)
	}
	if strings.Contains(rawBack, "stale-alt-above") {
		t.Fatalf("stale alt-screen PrintAbove leaked after returning to inline mode: %q", rawBack)
	}
	if strings.Contains(rawBack, "\x1b]1337;File=") || strings.Contains(rawBack, "\x1b[H") {
		t.Fatalf("unexpected full-pixel/CSI H output after returning to inline mode: %q", rawBack)
	}
}

func TestWindowModeRestoreAfterUnmountWhileReleased(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	defer pr.Close()

	var out syncBuffer
	var unmountedRendered atomic.Bool

	app := m.Component(func(_ *m.Ctx, withWindow bool) m.Node {
		if withWindow {
			return m.Box(m.Props{},
				m.Window(m.WindowProps{
					Mouse:                 m.MouseModeNone,
					DisableBracketedPaste: true,
				}),
				m.Text("win-mounted"),
			)
		}
		unmountedRendered.Store(true)
		return m.Box(m.Props{}, m.Text("win-unmounted"))
	})

	root, err := m.CreateRoot(
		m.WithIO(pr, &out),
		m.WithWindowSize(40, 8),
		m.WithCapabilities(m.Capabilities{
			ColorProfile: m.ProfileTrueColor,
			MouseSGR:     true,
		}),
		m.WithoutProbe(),
		m.WithoutSignals(),
	)
	if err != nil {
		t.Fatalf("CreateRoot failed: %v", err)
	}
	root.Render(app(true))

	runDone := make(chan error, 1)
	go func() { runDone <- root.Run(context.Background()) }()
	var runErr error
	var stopOnce sync.Once
	stop := func() error {
		stopOnce.Do(func() {
			root.Quit()
			_ = pw.Close()
			select {
			case runErr = <-runDone:
			case <-time.After(3 * time.Second):
				runErr = errors.New("timed out waiting for Root.Run exit")
			}
		})
		return runErr
	}
	defer func() { _ = stop() }()

	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(out.String(), "win-mounted") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	initialOut := out.String()
	if !strings.Contains(initialOut, "win-mounted") {
		t.Fatalf("timed out waiting for initial render; output=%q", initialOut)
	}
	if !strings.Contains(initialOut, "\x1b[?1006l") || !strings.Contains(initialOut, "\x1b[?2004l") {
		t.Fatalf("expected initial <Window> to disable mouse tracking and bracketed paste; output=%q", initialOut)
	}

	if err := root.ReleaseTerminal(); err != nil {
		t.Fatalf("ReleaseTerminal failed: %v", err)
	}

	// Unmount <Window> and flush reconciliation while released.
	root.Render(app(false))
	root.FlushSync(nil)
	deadline = time.Now().Add(2 * time.Second)
	for !unmountedRendered.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !unmountedRendered.Load() {
		t.Fatal("timed out waiting for unmounted <Window> render while released")
	}
	// Round-trip a no-op control request on the event loop so the stepFrame that
	// reconciled app(false) has completed syncWindows() before RestoreTerminal.
	if err := root.ReleaseTerminal(); err != nil {
		t.Fatalf("ReleaseTerminal barrier failed: %v", err)
	}

	mark := len(out.String())
	if err := root.RestoreTerminal(); err != nil {
		t.Fatalf("RestoreTerminal failed: %v", err)
	}

	restoredOut := out.String()[mark:]
	if !strings.Contains(restoredOut, "\x1b[?1000h") || !strings.Contains(restoredOut, "\x1b[?1006h") {
		t.Fatalf("expected mouse tracking (\\x1b[?1000h / \\x1b[?1006h) to be re-emitted on RestoreTerminal, got %q", restoredOut)
	}
	if !strings.Contains(restoredOut, "\x1b[?2004h") {
		t.Fatalf("expected bracketed paste (\\x1b[?2004h) to be re-emitted on RestoreTerminal, got %q", restoredOut)
	}

	deadline = time.Now().Add(2 * time.Second)
	for !strings.Contains(out.String()[mark:], "win-unmounted") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(out.String()[mark:], "win-unmounted") {
		t.Fatalf("timed out waiting for restored frame; output=%q", out.String()[mark:])
	}

	if err := stop(); err != nil {
		t.Fatalf("Root.Run returned error: %v", err)
	}
}

func TestTabFocusCyclingRespectsModifiers(t *testing.T) {
	h := matrixtest.Render(t, m.HStack(
		m.Button(m.ButtonProps{ID: "a", Label: "A", Compact: true, AutoFocus: true}),
		m.Button(m.ButtonProps{ID: "b", Label: "B", Compact: true}),
	))

	if got := h.Root().ActiveFocusID(); got != "a" {
		t.Fatalf("initial focus = %q, want %q", got, "a")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyTab, Mod: m.ModCtrl})
	if got := h.Root().ActiveFocusID(); got != "a" {
		t.Fatalf("after Ctrl+Tab focus = %q, want %q", got, "a")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyTab, Mod: m.ModAlt})
	if got := h.Root().ActiveFocusID(); got != "a" {
		t.Fatalf("after Alt+Tab focus = %q, want %q", got, "a")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyTab, Mod: m.ModShift})
	if got := h.Root().ActiveFocusID(); got != "b" {
		t.Fatalf("after Shift+Tab (KeyTab+ModShift) focus = %q, want %q", got, "b")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyBackTab, Mod: m.ModCtrl})
	if got := h.Root().ActiveFocusID(); got != "b" {
		t.Fatalf("after Ctrl+BackTab focus = %q, want %q", got, "b")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyBackTab, Mod: m.ModCtrl | m.ModShift})
	if got := h.Root().ActiveFocusID(); got != "b" {
		t.Fatalf("after Ctrl+Shift+Tab focus = %q, want %q", got, "b")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyTab, Mod: m.ModNone})
	if got := h.Root().ActiveFocusID(); got != "a" {
		t.Fatalf("after plain Tab focus = %q, want %q", got, "a")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyBackTab, Mod: m.ModShift})
	if got := h.Root().ActiveFocusID(); got != "b" {
		t.Fatalf("after BackTab+ModShift focus = %q, want %q", got, "b")
	}

	h.Dispatch(m.KeyEvent{Key: m.KeyBackTab, Mod: m.ModNone})
	if got := h.Root().ActiveFocusID(); got != "a" {
		t.Fatalf("after BackTab+ModNone focus = %q, want %q", got, "a")
	}
}

func TestWithFPSHugeValueDoesNotPanic(t *testing.T) {
	var frames atomic.Int32
	var sawPositiveDT atomic.Bool

	app := m.View(func(c *m.Ctx) m.Node {
		n, setN := m.UseState(c, 0)
		m.UseFrame(c, true, func(dt time.Duration) {
			if dt > 0 {
				sawPositiveDT.Store(true)
			}
			cur := frames.Add(1)
			setN(int(cur))
		})
		return m.Textf("huge-fps=%d", n)
	})

	live := matrixtest.Run(t, app(),
		matrixtest.WithSize(40, 6),
		matrixtest.WithRootOptions(
			m.WithFPS(math.MaxInt),
			m.WithoutSignals(),
		),
	)
	live.WaitText("huge-fps=")
	live.WaitFor(func() bool { return frames.Load() >= 3 }, 2*time.Second)
	if !sawPositiveDT.Load() {
		t.Fatal("expected UseFrame to receive positive dt with WithFPS(math.MaxInt)")
	}
	if err := live.Stop(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("live.Stop returned unexpected error: %v", err)
	}
}

// Input is rendered ahead of everything else, and alone. A frame still has to render the
// animation tick it started with, or a steady stream of pointer motion leaves every
// animation waiting on the next frame, where more motion is waiting ahead of it.
func TestAnimationKeepsRunningWhileThePointerMoves(t *testing.T) {
	var animated, moves atomic.Int64
	app := m.View(func(c *m.Ctx) m.Node {
		elapsed, setElapsed := m.UseState(c, time.Duration(0))
		x, setX := m.UseState(c, 0)
		m.UseFrame(c, true, func(dt time.Duration) { setElapsed(elapsed + dt) })
		animated.Store(int64(elapsed))
		return m.Box(m.Props{
			Style: m.NewStyle().WPct(100).HPct(100),
			OnMouseMove: func(ev *m.MouseEvent) {
				moves.Add(1)
				setX(ev.X)
			},
		}, m.Textf("pointer=%d clock=%dms", x, elapsed.Milliseconds()))
	})

	live := matrixtest.Run(t, app(), matrixtest.WithSize(60, 8), matrixtest.WithRootOptions(m.WithFPS(60), m.WithoutSignals()))
	live.WaitText("pointer=0")
	live.WaitFor(func() bool { return animated.Load() > 0 }, 2*time.Second)

	measure := func(d time.Duration, during func()) float64 {
		before, start := animated.Load(), time.Now()
		for end := start.Add(d); time.Now().Before(end); time.Sleep(4 * time.Millisecond) {
			during()
		}
		return float64(animated.Load()-before) / float64(time.Since(start))
	}
	if idle := measure(600*time.Millisecond, func() {}); idle < 0.7 {
		t.Fatalf("an idle animation advanced %.0f%% of real time", idle*100)
	}
	x := 1
	live.Input("\x1b[<0;2;2M")
	dragging := measure(1200*time.Millisecond, func() {
		x = x%50 + 1
		live.Input("\x1b[<32;" + strconv.Itoa(x+1) + ";2M")
	})
	live.Input("\x1b[<0;2;2m")
	if moves.Load() < 50 {
		t.Fatalf("only %d pointer moves reached the handler", moves.Load())
	}
	if dragging < 0.6 {
		t.Fatalf("the animation advanced only %.0f%% of real time while the pointer moved", dragging*100)
	}
}
