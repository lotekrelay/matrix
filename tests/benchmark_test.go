package matrix_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

// Measure the full synchronous dispatch/reconcile/layout/paint/encode path,
// excluding terminal emulation and the construction of fixture data.
func BenchmarkDashboard(b *testing.B) {
	for _, mode := range []m.GraphicsMode{m.GraphicsHalfBlock, m.GraphicsKitty, m.GraphicsSixel} {
		b.Run(mode.String(), func(b *testing.B) {
			panel := m.PixelsMode(mode, 0, m.Props{Style: m.NewStyle().W(80).H(12)}, func(f *m.Framebuffer, _ int) { f.Clear(m.Hex("#4189bd")) })
			var set func(bool)
			indicator := m.View(func(c *m.Ctx) m.Node {
				x, change := m.UseState(c, false)
				set = change
				fg := m.Hex("#22cc88")
				if x {
					fg = m.Hex("#c89451")
				}
				return m.Text("X", m.NewStyle().W(1).H(1).FGColor(fg))
			})
			h := matrixtest.Render(b, m.Col(m.Props{}, panel, indicator()), matrixtest.WithSize(120, 36), matrixtest.WithCapabilities(graphicsCaps(mode)))
			h.Terminal().ResetOutput()
			b.ReportAllocs()
			on := false
			for b.Loop() {
				on = !on
				set(on)
				h.Flush()
				h.Terminal().ResetOutput()
			}
			stats := h.Root().LastFrameStats()
			b.ReportMetric(float64(stats.CellsPainted), "painted/op")
			b.ReportMetric(float64(stats.BytesWritten), "wire-B/op")
		})
	}
}

func BenchmarkVirtualList(b *testing.B) {
	items := make([]string, 50000)
	for i := range items {
		items[i] = fmt.Sprintf("event %05d / status healthy", i)
	}
	h := matrixtest.Render(b, m.VirtualList(m.VirtualListProps[string]{AutoFocus: true, Items: items}), matrixtest.WithSize(120, 36))
	h.PressKey(m.KeyPageDown)
	h.PressKey(m.KeyPageDown)
	b.ReportAllocs()
	i := 72
	for b.Loop() {
		if i == len(items)-1 {
			h.PressKey(m.KeyHome)
			i = 0
		}
		h.PressKey(m.KeyDown)
		h.Terminal().ResetOutput()
		i++
	}
}

func BenchmarkAnimatedControls(b *testing.B) {
	children := make([]m.Node, 100)
	for i := range children {
		children[i] = m.Spinner()
	}
	h := matrixtest.Render(b, m.Row(m.Props{}, children...), matrixtest.WithSize(120, 36))
	b.ReportAllocs()
	for b.Loop() {
		h.Advance(80 * time.Millisecond)
		h.Terminal().ResetOutput()
	}
}

func BenchmarkInput(b *testing.B) {
	for _, n := range []int{1, 1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			payload := strings.Repeat("x", n)
			var clear func(string)
			view := m.View(func(c *m.Ctx) m.Node {
				value, set := m.UseState(c, "")
				clear = set
				return m.Input(m.InputProps{AutoFocus: true, Value: &value, OnChange: set})
			})
			h := matrixtest.Render(b, view(), matrixtest.WithSize(80, 24))
			b.ReportAllocs()
			for b.Loop() {
				h.Paste(payload)
				clear("")
				h.Flush()
				h.Terminal().ResetOutput()
			}
		})
	}
}

func BenchmarkResize(b *testing.B) {
	h := matrixtest.Render(b, m.Card(m.CardProps{Title: "Resize"}, m.Text(strings.Repeat("sample text ", 200))), matrixtest.WithSize(120, 36))
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		h.Resize(80+40*(i%2), 24+12*(i%2))
		h.Terminal().ResetOutput()
		i++
	}
}

func BenchmarkIdle(b *testing.B) {
	h := matrixtest.Render(b, m.Text("standing by"), matrixtest.WithSize(120, 36))
	h.Terminal().ResetOutput()
	b.ReportAllocs()
	for b.Loop() {
		h.Flush()
	}
	if h.Terminal().Output() != "" {
		b.Fatal("idle flush wrote output")
	}
}

func BenchmarkTypingUnderLoad(b *testing.B) {
	// One input event and one 80 ms animation step are due in the same flush.
	controls := make([]m.Node, 100)
	for i := range controls {
		controls[i] = m.Spinner()
	}
	h := matrixtest.Render(b, m.Col(m.Props{}, m.Row(m.Props{}, controls...), m.Input(m.InputProps{AutoFocus: true})), matrixtest.WithSize(120, 36))
	keys := [2]m.KeyEvent{{Key: m.KeyRune, Rune: 'x'}, {Key: m.KeyBackspace}}
	var latency [8192]time.Duration
	i, wire := 0, 0
	h.Terminal().ResetOutput()
	b.ReportAllocs()
	for b.Loop() {
		h.Clock().Advance(80 * time.Millisecond)
		start := time.Now()
		h.Dispatch(keys[i%2])
		latency[i%len(latency)] = time.Since(start)
		wire += h.Terminal().OutputLen()
		h.Terminal().ResetOutput()
		i++
	}
	samples := latency[:min(i, len(latency))]
	slices.Sort(samples)
	b.ReportMetric(float64(samples[(len(samples)-1)*95/100].Nanoseconds()), "p95-ns/op")
	b.ReportMetric(float64(samples[(len(samples)-1)*99/100].Nanoseconds()), "p99-ns/op")
	b.ReportMetric(float64(wire)/float64(i), "wire-B/op")
}
