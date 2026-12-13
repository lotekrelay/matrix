package ultraviolet_test

import (
	"bytes"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

// Paired with BenchmarkMatrixCell in the root module.
func BenchmarkUltravioletCell(b *testing.B) {
	for _, tc := range []struct {
		name   string
		scroll bool
	}{{"scroll", true}, {"no-scroll", false}} {
		b.Run(tc.name, func(b *testing.B) {
			scroll := tc.scroll
			var out bytes.Buffer
			r := uv.NewTerminalRenderer(&out, []string{"TERM=xterm-256color"})
			r.SetFullscreen(true)
			r.Resize(120, 36)
			buf := uv.NewRenderBuffer(120, 36)
			r.SetScrollOptim(scroll)
			cells := [2]uv.Cell{{Content: "A", Width: 1}, {Content: "B", Width: 1}}
			buf.SetCell(60, 18, &cells[0])
			r.Render(buf)
			if err := r.Flush(); err != nil {
				b.Fatal(err)
			}
			i, total := 0, 0
			b.ReportAllocs()
			for b.Loop() {
				out.Reset()
				i ^= 1
				buf.SetCell(60, 18, &cells[i])
				r.Render(buf)
				if err := r.Flush(); err != nil {
					b.Fatal(err)
				}
				total += out.Len()
			}
			if total < b.N {
				b.Fatal("missing output")
			}
			b.ReportMetric(float64(total)/float64(b.N), "wire-B/op")
		})
	}
}
