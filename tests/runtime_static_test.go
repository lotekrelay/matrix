package matrix_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
		m.WithRenderWidth(50),
		m.WithRenderTheme(m.DefaultDarkTheme()),
		m.WithRenderProfile(m.ProfileTrueColor),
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
	s256 := m.RenderString(m.Text("hello", m.NewStyle().FGColor(m.Hex("#ff4422"))), m.WithRenderProfile(m.ProfileANSI256))
	if !strings.Contains(s256, "38;5;") || strings.Contains(s256, "38;2;") {
		t.Fatalf("expected ANSI256 SGR in RenderString, got %q", s256)
	}

	// ProfileANSI16 emits 4-bit SGR color codes.
	s16 := m.RenderString(m.Text("hello", m.NewStyle().FGColor(m.Hex("#ff4422"))), m.WithRenderProfile(m.ProfileANSI16))
	if strings.Contains(s16, "38;2;") || strings.Contains(s16, "38;5;") || !strings.Contains(s16, "\x1b[") {
		t.Fatalf("expected ANSI16 SGR in RenderString, got %q", s16)
	}

	// ProfileNone keeps bold/underline attributes while omitting color sequences.
	sNone := m.RenderString(m.Text("hello", m.NewStyle().Bold().FGColor(m.Hex("#ff4422"))), m.WithRenderProfile(m.ProfileNone))
	if !strings.Contains(sNone, "\x1b[1m") || strings.Contains(sNone, "38;") || strings.Contains(sNone, "48;") {
		t.Fatalf("expected ProfileNone to keep bold and strip colors, got %q", sNone)
	}

	// ProfilePlain strips ALL SGR and OSC 8 sequences.
	sPlain := m.RenderString(node, m.WithRenderWidth(50), m.WithRenderProfile(m.ProfilePlain))
	if strings.Contains(sPlain, "\x1b") {
		t.Fatalf("expected ProfilePlain RenderString to contain zero escape sequences, got %q", sPlain)
	}
	if !strings.Contains(sPlain, "Deploy") || !strings.Contains(sPlain, "docs") || !strings.Contains(sPlain, "resp-wide") {
		t.Fatalf("expected ProfilePlain RenderString to keep text content:\n%s", sPlain)
	}

	// Explicit WithRenderHeight fixes row count; auto height shrinks tightly.
	fixed := m.RenderString(m.Text("one"), m.WithRenderWidth(20), m.WithRenderHeight(4), m.WithRenderProfile(m.ProfilePlain))
	if got := len(strings.Split(fixed, "\n")); got != 4 {
		t.Fatalf("expected 4 rows with WithRenderHeight(4), got %d: %q", got, fixed)
	}
	auto := m.RenderString(m.Text("one"), m.WithRenderWidth(20), m.WithRenderProfile(m.ProfilePlain))
	if auto != "one" {
		t.Fatalf("expected auto-fit RenderString to trim trailing blanks and rows, got %q", auto)
	}

	// WithRenderCapabilities disables live Kitty/Sixel pixel escapes and falls back to cell text.
	caps := m.Capabilities{ColorProfile: m.ProfileTrueColor, KittyGraphics: true, Sixel: true, OSC8: true}
	plotOut := m.RenderString(m.Plot(m.PlotProps{Values: []float64{2, 6, 3, 9}, Style: m.NewStyle().H(3)}),
		m.WithRenderWidth(20), m.WithRenderCapabilities(caps))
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

	// Explicit WithRenderProfile overrides non-TTY plain default.
	var explicitBuf bytes.Buffer
	if err := m.Fprint(&explicitBuf, styled, m.WithRenderProfile(m.ProfileTrueColor)); err != nil {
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

func TestNewColorWriterDownsamplingAndStreaming(t *testing.T) {
	sample := "\x1b[1;38;2;255;80;40;48;2;20;30;40mHi\x1b[0m \x1b[38:2::10:200:50mColon\x1b[39m \x1b]8;;https://go.dev\x1b\\Go\x1b]8;;\x1b\\"

	// ProfileTrueColor passes through identically.
	var tc bytes.Buffer
	if _, err := io.WriteString(m.NewColorWriter(&tc, m.ProfileTrueColor), sample); err != nil {
		t.Fatal(err)
	}
	if tc.String() != sample {
		t.Fatalf("TrueColor ColorWriter altered stream: got %q", tc.String())
	}

	// ProfileANSI256 downsamples RGB -> 38;5; / 48;5; even when split byte-by-byte!
	var b256 bytes.Buffer
	w256 := m.NewColorWriter(&b256, m.ProfileANSI256)
	for i := 0; i < len(sample); i++ {
		if n, err := w256.Write([]byte{sample[i]}); err != nil || n != 1 {
			t.Fatalf("byte write %d failed: n=%d err=%v", i, n, err)
		}
	}
	out256 := b256.String()
	if strings.Contains(out256, "38;2;") || strings.Contains(out256, "48;2;") || strings.Contains(out256, "38:2:") {
		t.Fatalf("ANSI256 ColorWriter leaked TrueColor SGR: %q", out256)
	}
	if !strings.Contains(out256, "38;5;") || !strings.Contains(out256, "48;5;") || !strings.Contains(out256, "Hi") || !strings.Contains(out256, "Colon") {
		t.Fatalf("ANSI256 ColorWriter missing downgraded colors or text: %q", out256)
	}

	// ProfileANSI16 downsamples RGB -> 30-37/90-97/40-47/100-107.
	var b16 bytes.Buffer
	_, _ = io.WriteString(m.NewColorWriter(&b16, m.ProfileANSI16), sample)
	out16 := b16.String()
	if strings.Contains(out16, "38;2;") || strings.Contains(out16, "38;5;") || strings.Contains(out16, "48;5;") {
		t.Fatalf("ANSI16 ColorWriter leaked extended SGR: %q", out16)
	}
	if !strings.Contains(out16, "\x1b[1;") || !strings.Contains(out16, "Hi") {
		t.Fatalf("ANSI16 ColorWriter missing bold/color or text: %q", out16)
	}

	// ProfileNone keeps bold (1) and reset (0), drops all color params and empty color-only SGRs.
	var bNone bytes.Buffer
	_, _ = io.WriteString(m.NewColorWriter(&bNone, m.ProfileNone), "\x1b[1;38;2;255;0;0mBold\x1b[0m \x1b[38;2;0;255;0mPlainColor\x1b[39m")
	if got := bNone.String(); got != "\x1b[1mBold\x1b[0m PlainColor" {
		t.Fatalf("ProfileNone ColorWriter mismatch: got %q", got)
	}

	// ProfilePlain strips ALL SGR and OSC 8 sequences cleanly even across chunk splits.
	var bPlain bytes.Buffer
	wPlain := m.NewColorWriter(&bPlain, m.ProfilePlain)
	for i := 0; i < len(sample); i += 3 {
		end := min(len(sample), i+3)
		if _, err := wPlain.Write([]byte(sample[i:end])); err != nil {
			t.Fatal(err)
		}
	}
	if got := bPlain.String(); got != "Hi Colon Go" {
		t.Fatalf("ProfilePlain ColorWriter expected %q, got %q", "Hi Colon Go", got)
	}
}

func TestStyledPrintAboveAndPrintAboveNode(t *testing.T) {
	var appHandle m.AppHandle
	app := m.View(func(c *m.Ctx) m.Node {
		appHandle = m.UseApp(c)
		return m.Box(m.Props{Style: m.NewStyle().H(1)}, m.Text("LivePrompt"))
	})

	vt := matrixtest.NewVT(60, 10)
	term := matrixtest.NewTerminal(60, 10)
	h := matrixtest.Render(t, app(), matrixtest.WithTerminal(term), matrixtest.WithRootOptions(m.WithInline()))
	vt.Feed(term.TakeOutput())

	// 1. Styled PrintAbove preserves SGR + OSC 8, auto-closes unclosed link, and strips hijacks & bad UTF-8!
	evil := "\x1b[1;38;2;10;200;120mOK\x1b[0m " +
		"\x1b]8;;https://example.com\x1b\\Docs\x1b]8;;\x1b\\ " +
		"\x1b]8;;https://unclosed.test\x1b\\Open " +
		"\x1b[2A\x1b[1;1H\x1b[2J\x1b[?1049h\x1b]2;HijackedTitle\x07\x1b_Gi=1;AAAA\x1b\\" +
		"\x00\x07\x08\u009b2J\xffSAFE\tTAB"
	h.Root().PrintAbove(evil)
	h.Flush()
	raw := term.TakeOutput()
	vt.Feed(raw)

	if !utf8.ValidString(raw) {
		t.Fatalf("PrintAbove emitted invalid UTF-8: %q", raw)
	}
	if !strings.Contains(raw, "\x1b[1;38;2;10;200;120mOK\x1b[0m") {
		t.Fatalf("expected safe SGR preserved in PrintAbove: %q", raw)
	}
	if !strings.Contains(raw, "\x1b]8;;https://example.com\x1b\\Docs\x1b]8;;\x1b\\") {
		t.Fatalf("expected safe OSC 8 preserved in PrintAbove: %q", raw)
	}
	if !strings.Contains(raw, "\x1b]8;;https://unclosed.test\x1b\\Open ") || !strings.Contains(raw, "SAFE\tTAB\x1b]8;;\x1b\\") {
		t.Fatalf("expected unclosed OSC 8 auto-closed and tab preserved: %q", raw)
	}
	for _, forbidden := range []string{"\x1b[2A", "\x1b[1;1H", "\x1b[2J", "\x1b[?1049h", "HijackedTitle", "\x1b_G", "\u009b"} {
		if strings.Contains(raw, forbidden) {
			t.Fatalf("PrintAbove failed to strip dangerous sequence %q from output: %q", forbidden, raw)
		}
	}
	if vt.Title == "HijackedTitle" || vt.UsedAlt {
		t.Fatalf("PrintAbove drove terminal state (title=%q alt=%v)", vt.Title, vt.UsedAlt)
	}

	// 2. PrintAboveNode (via AppHandle & Root) renders styled components cleanly into scrollback above live UI!
	appHandle.PrintAboveNode(m.Card(m.CardProps{Title: "Summary"}, m.Text("All checks green", m.NewStyle().Bold())))
	h.Flush()
	rawNode := term.TakeOutput()
	vt.Feed(rawNode)
	combined := strings.Join(vt.History, "\n") + "\n" + vt.Text()
	if !strings.Contains(combined, "Summary") || !strings.Contains(combined, "All checks green") || !strings.Contains(vt.Text(), "LivePrompt") {
		t.Fatalf("expected PrintAboveNode card above live inline UI:\n%s", combined)
	}
	if !strings.Contains(rawNode, "\x1b[1") {
		t.Fatalf("expected styled SGR output from PrintAboveNode: %q", rawNode)
	}
}

func TestRuntimeOptionsProfileSizeFilterLogAndPlainDiff(t *testing.T) {
	// 1. WithColorProfile(ProfilePlain) strips ALL SGR & OSC 8 in live diffRenderer AND survives startup probe!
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
	out := term.Output()
	if strings.Contains(out, "\x1b[0m") || strings.Contains(out, "38;2;") || strings.Contains(out, "\x1b]8;") {
		t.Fatalf("ProfilePlain diffRenderer emitted SGR or OSC 8: %q", out)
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

	// 3. LogToFile writes prefixed entries to file.
	origOut := log.Writer()
	origPrefix := log.Prefix()
	defer func() {
		log.SetOutput(origOut)
		log.SetPrefix(origPrefix)
	}()
	logPath := filepath.Join(t.TempDir(), "matrix.log")
	f, err := m.LogToFile(logPath, "tui:")
	if err != nil {
		t.Fatalf("LogToFile failed: %v", err)
	}
	log.Println("boot-ok")
	_ = f.Close()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "tui: ") || !strings.Contains(string(data), "boot-ok") {
		t.Fatalf("unexpected log file contents: %q", string(data))
	}
}

func TestPanicRecoveryRestoresTerminal(t *testing.T) {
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

	// 1. Default mode: catches panic, restores terminal, returns wrapped ErrPanic.
	term1 := matrixtest.NewTerminal(40, 8)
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

	// 2. WithoutCatchPanics: restores terminal FIRST, then re-panics cleanly.
	term2 := matrixtest.NewTerminal(40, 8)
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
	if err := h.Root().Exec(cmd, nil); err != nil {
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
	if err := h.Root().Exec(cmd2, nil); err != nil {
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
		m.Text("Short header!", m.NewStyle().Bold().FGColor(m.RGB(230, 235, 245))),
		m.Text("Line two", m.NewStyle().FGColor(m.RGB(180, 200, 220))),
		m.Text("Line 3", m.NewStyle().FGColor(m.RGB(160, 180, 200))),
	)
	st.Frame()
	st.Element = m.Box(m.Props{Style: m.NewStyle().W(80).H(16).BGColor(bg).Col()},
		m.Text("Short header?", m.NewStyle().Bold().FGColor(m.RGB(230, 235, 245))),
		m.Text("Line two", m.NewStyle().FGColor(m.RGB(180, 200, 220))),
		m.Text("Line 3", m.NewStyle().FGColor(m.RGB(160, 180, 200))),
	)
	st.Frame()
	if diff := st.Mismatch(0); diff != "" {
		t.Fatalf("short leftward move VT mismatch: %s", diff)
	}
}

type fakeExecCommand struct {
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	ran    bool
	err    error
}

func (f *fakeExecCommand) SetStdin(r io.Reader)  { f.stdin = r }
func (f *fakeExecCommand) SetStdout(w io.Writer) { f.stdout = w }
func (f *fakeExecCommand) SetStderr(w io.Writer) { f.stderr = w }
func (f *fakeExecCommand) Run() error {
	f.ran = true
	return f.err
}

func TestExecCommandAndOpenEditor(t *testing.T) {
	// 1. Custom ExecCommand via Root.ExecCommand & AppHandle.ExecCommand.
	var appHandle m.AppHandle
	var resumed atomic.Int32
	app := m.View(func(c *m.Ctx) m.Node {
		appHandle = m.UseApp(c)
		m.UseResume(c, func() { resumed.Add(1) })
		return m.Text("exec-cmd")
	})
	h := matrixtest.Render(t, app())

	fc := &fakeExecCommand{}
	var cbCalled bool
	if err := appHandle.ExecCommand(fc, func(err error) {
		cbCalled = err == nil
	}); err != nil {
		t.Fatalf("AppHandle.ExecCommand failed: %v", err)
	}
	if !fc.ran || !cbCalled || fc.stdin == nil || fc.stdout == nil || fc.stderr == nil || resumed.Load() == 0 {
		t.Fatalf("ExecCommand lifecycle incomplete: ran=%v cb=%v streams=%v/%v/%v resumed=%d",
			fc.ran, cbCalled, fc.stdin != nil, fc.stdout != nil, fc.stderr != nil, resumed.Load())
	}

	fc2 := &fakeExecCommand{}
	if err := h.Root().ExecCommand(fc2, nil); err != nil || !fc2.ran {
		t.Fatalf("Root.ExecCommand failed: err=%v ran=%v", err, fc2.ran)
	}

	// 2. OpenEditor resolves $VISUAL with flags, falls back to $EDITOR, and falls back to vi/nano/notepad.
	t.Setenv("VISUAL", "code --wait --reuse-window")
	t.Setenv("EDITOR", "nano")
	cmd, err := m.OpenEditor("/tmp/notes.md")
	if err != nil {
		t.Fatalf("OpenEditor($VISUAL) failed: %v", err)
	}
	wantArgs := []string{"code", "--wait", "--reuse-window", "/tmp/notes.md"}
	if strings.Join(cmd.Args, "|") != strings.Join(wantArgs, "|") {
		t.Fatalf("OpenEditor($VISUAL) args = %v, want %v", cmd.Args, wantArgs)
	}

	t.Setenv("VISUAL", "   ")
	t.Setenv("EDITOR", `"/opt/my editor/bin" -w`)
	cmd2, err := m.OpenEditor("hello.txt")
	if err != nil {
		t.Fatalf("OpenEditor($EDITOR) failed: %v", err)
	}
	wantArgs2 := []string{"/opt/my editor/bin", "-w", "hello.txt"}
	if strings.Join(cmd2.Args, "|") != strings.Join(wantArgs2, "|") {
		t.Fatalf("OpenEditor($EDITOR) args = %v, want %v", cmd2.Args, wantArgs2)
	}

	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	if _, lookErr := exec.LookPath("vi"); lookErr == nil {
		cmd3, err := m.OpenEditor("fallback.txt")
		if err != nil {
			t.Fatalf("OpenEditor fallback failed: %v", err)
		}
		if len(cmd3.Args) != 2 || cmd3.Args[1] != "fallback.txt" {
			t.Fatalf("unexpected fallback OpenEditor args: %v", cmd3.Args)
		}
	}
}

func TestQueryCursorPositionAndCursorColor(t *testing.T) {
	term := matrixtest.NewTerminal(80, 24)
	var cprReply atomic.Value
	cprReply.Store("\x1b[7;15R")
	term.Respond(func(written []byte) []byte {
		s := string(written)
		var out strings.Builder
		if strings.Contains(s, "\x1b[6n") {
			out.WriteString(cprReply.Load().(string))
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

	// Confirm ZERO query replies leaked into user keystrokes.
	if got := keyCount.Load(); got != 0 {
		t.Fatalf("expected 0 leaked keystrokes from cursor queries, got %d (last=%q)", got, lastKey.Load())
	}

	// 4. When NOT querying cursor position, \x1b[1;2R still decodes as Shift+F3!
	live.Input("\x1b[1;2R")
	deadline := time.Now().Add(2 * time.Second)
	for keyCount.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := lastKey.Load().(string); got != "shift+f3" {
		t.Fatalf("expected Shift+F3 when not querying CPR, got %q", got)
	}
}

func TestWindowsCrossCompilation(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
	cmd := exec.Command("go", "vet", "..")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("GOOS=windows go vet failed: %v\n%s", err, out)
	}
}
