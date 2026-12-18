package matrix_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func graphicsCaps(mode m.GraphicsMode) m.Capabilities {
	return m.Capabilities{ColorProfile: m.ProfileTrueColor, KittyGraphics: mode == m.GraphicsKitty, Sixel: mode == m.GraphicsSixel, CellWidthPx: 8, CellHeightPx: 16, SyncOutput: true}
}

func TestPaintIsolation(t *testing.T) {
	for _, mode := range []m.GraphicsMode{m.GraphicsHalfBlock, m.GraphicsKitty, m.GraphicsSixel} {
		t.Run(mode.String(), func(t *testing.T) {
			draws := 0
			render := func(n int, fg m.Color, width int) m.Node {
				return m.Col(m.Props{},
					m.PixelsMode(mode, n, m.Props{Style: m.NewStyle().W(8).H(3)}, func(f *m.Framebuffer, i int) {
						draws++
						f.Clear(m.RGB(uint8(i), 90, 120))
					}),
					m.Text("hello", m.NewStyle().W(width).H(1).FGColor(fg)))
			}
			h := matrixtest.Render(t, render(80, m.Hex("#ff0000"), 6), matrixtest.WithSize(40, 12), matrixtest.WithCapabilities(graphicsCaps(mode)))
			sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
			sim.CellWidthPx, sim.CellHeightPx = 8, 16
			consume := func() string {
				out := h.Terminal().TakeOutput()
				if mode == m.GraphicsKitty {
					sim.Consume(t, "retained graphics", out)
					if sim.PlacementCount() != 1 {
						t.Fatalf("lost or duplicated image: %v", sim.Placements())
					}
				}
				return out
			}
			first := consume()
			if mode == m.GraphicsSixel && !strings.Contains(first, "\x1bP") {
				t.Fatal("missing initial Sixel image")
			}
			green := m.Hex("#00ff00")
			h.ReRender(render(80, green, 6))
			out := consume()
			if draws != 1 || len(out) == 0 {
				t.Fatalf("color change drew %d images, wrote %d bytes", draws, len(out))
			}
			if c := h.Screen().At(0, 3); c.Rune != 'h' || c.FG != green {
				t.Fatalf("color change cell (0,3) = %+v, want green 'h'", c)
			}
			if strings.Contains(out, "\x1b_G") || strings.Contains(out, "\x1bP") {
				t.Fatal("retransmitted untouched graphics")
			}
			h.ReRender(render(150, green, 6))
			out = consume()
			if draws != 2 || len(out) == 0 {
				t.Fatalf("raster change drew %d images, wrote %d bytes", draws, len(out))
			}
			h.ReRender(render(150, green, 10))
			consume()
			h.ExpectText("hello")
		})
	}
}

type shortTerminal struct{ *matrixtest.Terminal }

func (s shortTerminal) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "short-write") {
		return 2, nil
	}
	return s.Terminal.Write(p)
}

func TestFrameWriteError(t *testing.T) {
	term := shortTerminal{matrixtest.NewTerminal(40, 8)}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := m.RunContext(ctx, m.Text("short-write"), m.WithoutProbe(), m.WithoutSignals(), m.WithTerminal(term))
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("err = %v, want %v", err, io.ErrShortWrite)
	}
}

func TestPriorityIsolation(t *testing.T) {
	var normal, slow func(int)
	var renders []int
	app := m.View(func(c *m.Ctx) m.Node {
		a, sa := m.UseState(c, 0)
		b, sb := m.UseState(c, 0)
		normal, slow = sa, sb
		renders = append(renders, a+10*b)
		return m.Textf("%d %d", a, b)
	})
	h := matrixtest.Render(t, app())
	h.Root().StartTransition(func() {
		slow(1)
		done := make(chan struct{})
		go func() { normal(1); close(done) }()
		<-done
	})
	h.Flush()
	h.ExpectText("1 1")
	for _, state := range renders {
		if state == 1 {
			return
		}
	}
	t.Fatalf("worker update inherited transition priority: %v", renders)
}

func TestAnimatedControlsShareFrameClock(t *testing.T) {
	children := make([]m.Node, 100)
	for i := range children {
		children[i] = m.Spinner()
	}
	h := matrixtest.Render(t, m.Row(m.Props{}, children...), matrixtest.WithSize(120, 4))
	if got := h.Clock().PendingCount(); got != 0 {
		t.Fatalf("100 controls scheduled %d timers", got)
	}
	first := h.PlainText()
	h.Advance(100 * time.Millisecond)
	if first == h.PlainText() {
		t.Fatal("animations did not advance")
	}
	h.ReRender(m.Text("idle"))
	h.Terminal().ResetOutput()
	h.Advance(time.Second)
	if h.Terminal().Output() != "" {
		t.Fatal("unmounted animations still paint")
	}
}

func TestCommandsFirstMatch(t *testing.T) {
	var calls []int
	app := m.View(func(c *m.Ctx) m.Node {
		m.UseCommands(c,
			m.Command("x1", "", nil, "x").WithHandler(func(*m.KeyEvent) { calls = append(calls, 1) }),
			m.Command("x2", "", nil, "x").WithHandler(func(*m.KeyEvent) { calls = append(calls, 2) }))
		return m.Text("press x")
	})
	h := matrixtest.Render(t, app())
	h.Press("x")
	if len(calls) != 1 || calls[0] != 1 {
		t.Fatalf("calls %v", calls)
	}
}

func TestGraphicsScrollBand(t *testing.T) {
	for _, mode := range []m.GraphicsMode{m.GraphicsKitty, m.GraphicsSixel} {
		t.Run(mode.String(), func(t *testing.T) {
			fb := m.NewFramebuffer(80, 32)
			fb.Clear(m.Hex("#56ccf2"))
			app := func(first int) m.Node {
				rows := []m.Node{m.Image(fb, mode, m.Props{Style: m.NewStyle().W(10).H(2)})}
				for i := first; i < first+20; i++ {
					rows = append(rows, m.Text(strings.Repeat(string(rune('A'+i)), 39), m.NewStyle().H(1)))
				}
				return m.Col(m.Props{}, rows...)
			}
			h := matrixtest.Render(t, app(0), matrixtest.WithSize(40, 24), matrixtest.WithCapabilities(graphicsCaps(mode)))
			h.Terminal().ResetOutput()
			h.ReRender(app(1))
			out := h.Terminal().Output()
			if !strings.Contains(out, "\x1b[3;22r") {
				t.Fatalf("expected scroll band escape below graphics, got %q", out)
			}
			if strings.Contains(out, "\x1b_G") || strings.Contains(out, "\x1bP") {
				t.Fatal("image retransmitted on scroll")
			}
			h.ExpectText("UUUU")
		})
	}
}

func TestLabelPaintPreservesLayout(t *testing.T) {
	var bangRef *m.HostNode
	label := func(s string) m.Node {
		return m.HStack(m.Text(s, m.NewStyle().NoWrapText()), m.Box(m.Props{Ref: func(n *m.HostNode) { bangRef = n }}, m.Text("!")))
	}
	h := matrixtest.Render(t, label("120"), matrixtest.WithSize(18, 4))
	beforeX := bangRef.Bounds().X
	h.ReRender(label("999"))
	h.ExpectText("999!")
	if bangRef.Bounds().X != beforeX {
		t.Fatalf("same-width label shifted sibling: got X=%d want %d", bangRef.Bounds().X, beforeX)
	}
	h.ReRender(label("1000"))
	h.ExpectText("1000!")
	if bangRef.Bounds().X != beforeX+1 {
		t.Fatalf("wider label did not shift sibling: got X=%d want %d", bangRef.Bounds().X, beforeX+1)
	}
	h.ReRender(label("界"))
	h.ExpectText("界!")
}

func TestGraphemePrintableBlocksRawC1AndInvalidUTF8(t *testing.T) {
	const untrusted = "\x9b\u03012J\x98\u0301\x9d\u0301\x90\u0301\x9f\u0301\xff\u0301ok"

	checkSafeOutput := func(t *testing.T, name, out string) {
		t.Helper()
		if !utf8.ValidString(out) {
			t.Fatalf("%s: output is not valid UTF-8: %q", name, out)
		}
		for i := 0; i < len(out); {
			b := out[i]
			if b < utf8.RuneSelf {
				i++
				continue
			}
			r, size := utf8.DecodeRuneInString(out[i:])
			if r == utf8.RuneError && size == 1 {
				t.Fatalf("%s: invalid UTF-8 byte 0x%02x at offset %d in %q", name, b, i, out)
			}
			if r >= 0x80 && r <= 0x9f {
				t.Fatalf("%s: leaked C1 rune U+%04X at offset %d in %q", name, r, i, out)
			}
			i += size
		}
		if !strings.Contains(out, "ok") {
			t.Fatalf("%s: expected \"ok\" to be rendered, got %q", name, out)
		}
		if !strings.Contains(out, "\uFFFD") {
			t.Fatalf("%s: expected invalid grapheme replacement U+FFFD, got %q", name, out)
		}
	}

	plainOut := m.RenderString(m.Text(untrusted), m.WithColorProfile(m.ProfilePlain))
	checkSafeOutput(t, "RenderString(ProfilePlain)", plainOut)

	trueColorOut := m.RenderString(m.Text(untrusted), m.WithColorProfile(m.ProfileTrueColor))
	checkSafeOutput(t, "RenderString(ProfileTrueColor)", trueColorOut)

	h := matrixtest.Render(t, m.Text(untrusted), matrixtest.WithSize(40, 4))
	liveOut := h.Terminal().TakeOutput()
	checkSafeOutput(t, "live terminal output", liveOut)

	// Valid combining marks and multi-codepoint emoji clusters must remain intact.
	const valid = "cafe\u0301 \U0001f44d\U0001f3fd \U0001f468\u200d\U0001f469\u200d\U0001f467"
	checkValidOutput := func(t *testing.T, name, out string) {
		t.Helper()
		if !utf8.ValidString(out) {
			t.Fatalf("%s: output is not valid UTF-8: %q", name, out)
		}
		if strings.Contains(out, "\uFFFD") {
			t.Fatalf("%s: valid graphemes were unexpectedly replaced: %q", name, out)
		}
		for _, want := range []string{"e\u0301", "\U0001f44d\U0001f3fd", "\U0001f468\u200d\U0001f469\u200d\U0001f467"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s: missing valid grapheme %q in %q", name, want, out)
			}
		}
	}

	checkValidOutput(t, "valid RenderString(ProfilePlain)", m.RenderString(m.Text(valid), m.WithColorProfile(m.ProfilePlain)))
	checkValidOutput(t, "valid RenderString(ProfileTrueColor)", m.RenderString(m.Text(valid), m.WithColorProfile(m.ProfileTrueColor)))
	h.ReRender(m.Text(valid))
	checkValidOutput(t, "valid live terminal output", h.Terminal().TakeOutput())
}
