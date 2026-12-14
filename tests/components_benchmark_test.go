package matrix_test

import (
	"math"
	"strconv"
	"testing"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

// Alternate two positions in the same visible window, including the terminal diff.
func BenchmarkComponentNavigation(b *testing.B) {
	rows := make([]string, 50000)
	for i := range rows {
		rows[i] = "row " + strconv.Itoa(i)
	}
	cols := make([]m.TableColumn[string], 6)
	for i := range cols {
		cols[i] = m.TableColumn[string]{Title: "Column " + strconv.Itoa(i), Cell: func(v string, _ bool) m.Node { return m.Text(v, m.NewStyle().Truncate()) }}
	}
	values := make([]float64, 50000)
	for i := range values {
		values[i] = math.Sin(float64(i) / 400)
	}
	run := func(b *testing.B, node m.Node, forward, back m.Key) {
		h := matrixtest.Render(b, node, matrixtest.WithSize(100, 24))
		h.PressKey(forward)
		keys := [2]m.Key{back, forward}
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			h.Terminal().ResetOutput()
			h.PressKey(keys[i%2])
			i++
		}
	}
	b.Run("Table", func(b *testing.B) {
		run(b, m.Table(m.TableProps[string]{Rows: rows, Columns: cols, AutoFocus: true, Style: m.NewStyle().H(24)}), m.KeyDown, m.KeyUp)
	})
	b.Run("Plot", func(b *testing.B) {
		run(b, m.Plot(m.PlotProps{Values: values, Fill: m.NeoBlue.Alpha(.2), AutoFocus: true}), m.KeyEnd, m.KeyHome)
	})
}
