package matrix

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

func TestPlotRangeIndex(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, n := range []int{0, 1, 64, 65, 127, 128, 129, 257, 1025, 1041} {
		samples := make([]float64, n)
		for i := range samples {
			samples[i] = float64(rng.IntN(10))
			if i%11 == 1 {
				samples[i] = math.NaN()
			}
			if i%17 == 7 {
				samples[i] = math.Inf(-1)
			}
		}
		idx := indexPlotValues(samples)
		for range 1000 {
			start := rng.IntN(n+30) - 10
			size := rng.IntN(n + 20)
			got := idx.stats(start, size)
			want := idx.scan(max(0, start), min(n, max(0, start+size)))
			if size <= 0 {
				want = plotSampleStats{first: -1, last: -1, minIdx: -1, maxIdx: -1}
			}
			if got != want {
				t.Fatalf("n=%d [%d, +%d) got %+v want %+v", n, start, size, got, want)
			}
		}
	}
}

func TestDenseProjectionKeepsOrderedExtremaAndGaps(t *testing.T) {
	values := make([]float64, 1024)
	values[15], values[34], values[42], values[43] = 100, math.NaN(), -100, -100
	series := newPlotSeries(values)
	var ys []int
	var starts []bool
	series.project(1, 201, func(_, y float64, start bool) {
		ys = append(ys, int(y))
		starts = append(starts, start)
	})
	if !slices.Equal(ys, []int{100, 0, 200, 100}) || !slices.Equal(starts, []bool{true, false, true, false}) {
		t.Fatalf("projection %v %v", ys, starts)
	}
	for i := range values {
		if i < 34 {
			values[i] = 100
		} else if i > 34 {
			values[i] = -100
		}
	}
	series = newPlotSeries(values)
	col := series.columns(1, 201)[0]
	if !reflect.DeepEqual(col.breaks, []plotSpan{{0, 0}}) || col.top != 200 {
		t.Fatalf("gap bridged %+v", col)
	}
}

func TestDenseProjectionMatchesRoundedColumns(t *testing.T) {
	rng := rand.New(rand.NewPCG(365, 89))
	for _, n := range []int{1025, 10003} {
		values := make([]float64, n)
		for i := range values {
			values[i] = rng.Float64()
		}
		s := newPlotSeries(values)
		for _, w := range []int{1, 3, 39, 100, 211} {
			type extent struct{ min, max float64 }
			collect := func() ([]extent, func(float64, float64, bool)) {
				cols := make([]extent, w)
				for i := range cols {
					cols[i] = extent{math.Inf(1), math.Inf(-1)}
				}
				return cols, func(x, y float64, _ bool) {
					col := &cols[int(math.Round(x))]
					col.min, col.max = min(y, col.min), max(y, col.max)
				}
			}
			got, emit := collect()
			want, naive := collect()
			s.project(w, 20, emit)
			for i := range s.values {
				naive(s.position(i, w, 20))
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("n=%d w=%d x=%d got %+v want %+v", n, w, i, got[i], want[i])
				}
			}
		}
	}
}
