package matrix_test

import (
	"math"
	"testing"

	m "github.com/nickheyer/matrix"
	mt "github.com/nickheyer/matrix/matrixtest"
)

func TestPlotOrdinaryPointerUsesPaintedColumn(t *testing.T) {
	for _, pair := range [][2]int{{7, 5}, {10, 7}, {12, 10}, {33, 18}, {79, 34}} {
		n, width := pair[0], pair[1]
		values := make([]float64, n)
		for i := range values {
			values[i] = float64(i)
		}
		selected := -1
		h := mt.Render(t, m.Plot(m.PlotProps{
			Values:   values,
			OnChange: func(i int) { selected = i },
		}), mt.WithSize(width, 6), mt.WithRootOptions(m.WithRenderMode(m.RenderText)))
		for x := range width {
			h.Click(x, 2)
			found := false
			for y := range 6 {
				if h.Screen().At(x, y).Rune == '●' {
					found = true
					break
				}
			}
			if !found || (x == 0 && selected != 0) || (x == width-1 && selected != n-1) {
				t.Errorf("size=%d width=%d click x=%d chose index=%d in a different column\n%s", n, width, x, selected, h.PlainText())
				break
			}
		}
	}
}

func TestPlotScaleIsNotASampleAndGapCursor(t *testing.T) {
	idx := 25
	var hits int
	values := make([]float64, 60)
	for i := range values {
		values[i] = float64(i)
	}
	values[26] = math.NaN()
	h := mt.Render(t, m.VStack(
		m.Plot(m.PlotProps{
			ID:       "plot",
			Values:   values,
			Index:    &idx,
			Style:    m.NewStyle().H(8).Fixed(),
			OnChange: func(int) { hits++ },
		}),
		m.Input(m.InputProps{ID: "editor", AutoFocus: true}),
	), mt.WithSize(64, 10), mt.WithRootOptions(m.WithRenderMode(m.RenderText)))
	if !h.Contains(" 25 ") {
		t.Errorf("controlled cursor hidden without focus\n%s", h.PlainText())
	}
	h.Click(0, 2)
	if hits != 0 {
		t.Fatalf("clicked scale, selected a record")
	}

	idx = 26
	h.ReRender(m.VStack(
		m.Plot(m.PlotProps{
			ID:     "plot",
			Values: values,
			Index:  &idx,
			Style:  m.NewStyle().H(8).Fixed(),
		}),
		m.Input(m.InputProps{ID: "editor", AutoFocus: true}),
	))
	h.ExpectText("Gap")
}
