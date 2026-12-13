package matrix

import (
	"bytes"
	"testing"
)

// Paired with BenchmarkUltravioletCell in benchmarks/ultraviolet.
func BenchmarkMatrixCell(b *testing.B) {
	for _, tc := range []struct {
		name   string
		scroll bool
	}{{"scroll", true}, {"no-scroll", false}} {
		b.Run(tc.name, func(b *testing.B) {
			scroll := tc.scroll
			var out bytes.Buffer
			r := newDiffRenderer(120, 36, ProfileTrueColor)
			r.SyncOutput = false
			r.NoScrollRegions = !scroll
			cells := [2]Cell{{Rune: 'A', Width: 1}, {Rune: 'B', Width: 1}}
			r.Back.SetCell(60, 18, cells[0])
			data, _ := r.diffEncode(true)
			out.Write(data)
			i, total := 0, 0
			b.ReportAllocs()
			for b.Loop() {
				out.Reset()
				i ^= 1
				r.Back.SetCell(60, 18, cells[i])
				data, _ = r.diffEncode(false)
				out.Write(data)
				total += out.Len()
			}
			if total < b.N {
				b.Fatal("missing output")
			}
			b.ReportMetric(float64(total)/float64(b.N), "wire-B/op")
		})
	}
}
