package main

import (
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestRain(t *testing.T) {
	h := matrixtest.Render(t, app(),
		matrixtest.WithSize(112, 32),
		matrixtest.WithRootOptions(m.WithFrameStats(perf.Record)),
	)
	for _, size := range [][2]int{{112, 32}, {80, 24}, {44, 20}, {120, 36}} {
		h.Resize(size[0], size[1])
		for _, label := range []string{"Digital Rain", "Emerald", "Katakana", "Steady", "Pause", "Pulse"} {
			h.ExpectText(label)
		}
	}

	start := h.PlainText()
	h.Advance(100 * time.Millisecond)
	if h.PlainText() == start {
		t.Fatal("animation is stationary")
	}

	h.Press("space")
	h.ExpectText("PAUSED")
	h.ExpectText("Resume")
	still := h.PlainText()
	h.Advance(200 * time.Millisecond)
	if h.PlainText() != still {
		t.Fatal("rain moved while paused")
	}

	// Click on the background rain canvas to trigger a luminous phosphor burst.
	h.Click(7, 10)
	if cell := h.Screen().At(7, 10); !cell.Attrs.Has(m.AttrBold) || cell.FG.HexString() != palettes[0].Head.HexString() {
		t.Fatalf("mouse burst did not repaint paused field: cell=%+v", cell)
	}

	// Cycle alphabet, speed, phosphor palette, figure-8 trace, and panel visibility.
	h.Press("c")
	h.ExpectText("Geometric")
	h.Press("=")
	h.ExpectText("1.25")
	h.Press("t")
	h.ExpectText("Cyan")
	h.Press("x")
	h.ExpectText("LIVE")
	h.Press("o")
	if strings.Contains(h.PlainText(), "Digital Rain") {
		t.Fatal("panel did not hide on 'o'")
	}
	h.Press("o")
	h.ExpectText("Geometric")
}
