package matrix_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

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
			stats := h.Root().LastFrameStats()
			if draws != 1 || !stats.IncrementalPaint || stats.LayoutVisited != 0 || stats.CellsPainted != 6 || stats.CellsChanged == 0 || stats.BytesWritten != len(out) {
				t.Fatalf("color change drew %d images, stats %+v", draws, stats)
			}
			if strings.Contains(out, "\x1b_G") || strings.Contains(out, "\x1bP") {
				t.Fatal("retransmitted untouched graphics")
			}
			h.ReRender(render(150, green, 6))
			consume()
			if s := h.Root().LastFrameStats(); draws != 2 || !s.PixelsOnlyPaint || s.LayoutVisited != 0 || s.CellsPainted != 24 {
				t.Fatalf("raster change drew %d images, stats %+v", draws, s)
			}
			h.ReRender(render(150, green, 10))
			consume()
			if h.Root().LastFrameStats().LayoutVisited == 0 {
				t.Fatal("width must invalidate layout")
			}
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
	var stats m.FrameStats
	term := shortTerminal{matrixtest.NewTerminal(40, 8)}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := m.RunContext(ctx, m.Text("short-write"), m.WithoutProbe(), m.WithoutSignals(), m.WithTerminal(term), m.WithFrameStats(func(s m.FrameStats) { stats = s }))
	if !errors.Is(err, io.ErrShortWrite) || stats.WriteError != io.ErrShortWrite || stats.BytesWritten != 2 {
		t.Fatalf("err %v, stats %+v", err, stats)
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
			if s := h.Root().LastFrameStats(); s.RowsScrolled == 0 {
				t.Fatalf("no scroll below graphics: %+v", s)
			}
			out := h.Terminal().Output()
			if strings.Contains(out, "\x1b_G") || strings.Contains(out, "\x1bP") {
				t.Fatal("image retransmitted on scroll")
			}
			h.ExpectText("UUUU")
		})
	}
}

func TestLabelPaintPreservesLayout(t *testing.T) {
	label := func(s string) m.Node { return m.HStack(m.Text(s, m.NewStyle().NoWrapText()), m.Text("!")) }
	h := matrixtest.Render(t, label("120"), matrixtest.WithSize(18, 4))
	h.ReRender(label("999"))
	h.ExpectText("999!")
	if stats := h.Root().LastFrameStats(); stats.LayoutVisited != 0 {
		t.Fatalf("same width recomputed layout: %+v", stats)
	}
	h.ReRender(label("1000"))
	h.ExpectText("1000!")
	h.ReRender(label("界"))
	h.ExpectText("界!")
}
