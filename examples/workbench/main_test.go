package main

import (
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestWorkbench(t *testing.T) {
	h := matrixtest.Render(t, workbench(),
		matrixtest.WithSize(132, 38),
		matrixtest.WithRootOptions(m.WithFrameStats(perf.Record)),
	)
	for _, size := range [][2]int{{80, 24}, {110, 32}, {132, 38}, {160, 46}} {
		h.Resize(size[0], size[1])
		h.ExpectText("ORBIT")
		h.ExpectText("edge-gateway")
	}

	// Select next service and open Inspector Drawer (allow spring slide-in).
	h.Press("down")
	h.Press("enter")
	h.Advance(400 * time.Millisecond)
	h.ExpectText("Service Inspector")
	h.ExpectText("checkout-api")
	h.Press("esc")
	h.Advance(400 * time.Millisecond)

	// Switch across KeepMounted Tabs: Timeline (VirtualViewport), Activity (50k Stream), Engine Perf.
	h.Press("2")
	h.ExpectText("Operations Timeline")
	h.ExpectText("Today")

	h.Press("3")
	h.ExpectText("49999")

	h.Press("4")
	h.ExpectText("Render Latency")
	h.ExpectText("Pipeline Breakdown")

	// Open Command Palette and return to Overview.
	h.Press("ctrl+k")
	h.Type("overview\n")
	h.ExpectText("edge-gateway")
}

func TestLocalRollout(t *testing.T) {
	h := matrixtest.Render(t, workbench(), matrixtest.WithSize(132, 38))
	start := func() {
		h.Press("d")
		h.ExpectText("Deploy checkout-api v25?")
		h.Press("tab")
		h.Press("enter")
		h.ExpectText("Rollout Started")
	}
	h.Press("down")
	start()
	h.Advance(time.Second)
	h.ExpectText("1/4")
	h.Press("d")
	h.ExpectText("Rollout Cancelled")
	h.Advance(5 * time.Second)
	h.ExpectText("v24")

	start()
	h.Press("down")
	for range 4 {
		h.Advance(time.Second)
	}
	h.ExpectText("Rollout Complete")
	h.Press("up")
	h.Press("d")
	h.ExpectText("Deploy checkout-api v26?")
}
