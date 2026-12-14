package main

import (
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestPixels3D(t *testing.T) {
	h := matrixtest.Render(t, appRoot(),
		matrixtest.WithSize(120, 34),
		matrixtest.WithRootOptions(m.WithFrameStats(telemetry.Record)),
	)
	h.ExpectText("3D Studio")
	h.ExpectText("Phong Torus")
	h.ExpectText("Telemetry")
	h.ExpectText("Wireframe")

	// Advance animation and verify all 4 scenes + blitter cycling + HUD toggle + light mode work cleanly.
	h.Advance(100 * time.Millisecond)

	h.Press("s")
	h.Advance(60 * time.Millisecond)
	h.ExpectText("Crystal & Orbits")

	h.Press("s")
	h.Advance(60 * time.Millisecond)
	h.ExpectText("OKLCH Plasma")

	h.Press("s")
	h.Advance(60 * time.Millisecond)
	h.ExpectText("Julia Fractal")

	h.Press("b")
	h.ExpectText("Sextant")

	h.Press("space")
	h.ExpectText("PAUSED")

	h.Press("h")
	if strings.Contains(h.PlainText(), "Telemetry") {
		t.Fatal("HUD did not hide on 'h'")
	}
	h.Press("h")
	h.ExpectText("Telemetry")

	// Toggle to light mode and verify background actually switches bright.
	h.Press("m")
	if bg := h.Screen().At(0, 0).BG; bg.Luminance() < 0.5 {
		t.Fatalf("light mode kept dark background %s", bg.HexString())
	}
}

func TestPixels3DKittyOcclusion(t *testing.T) {
	caps := m.Capabilities{
		ColorProfile:  m.ProfileTrueColor,
		SyncOutput:    true,
		KittyGraphics: true,
		CellWidthPx:   10,
		CellHeightPx:  20,
		MouseSGR:      true,
	}
	sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = 10, 20
	term := matrixtest.NewTerminal(100, 30)
	term.SetCapabilities(caps)

	h := matrixtest.Render(t, appRoot(), matrixtest.WithTerminal(term))
	sim.Consume(t, "initial 3D + glass HUD", term.TakeOutput())
	if len(sim.Placements()) < 2 {
		t.Fatalf("expected occluded Kitty placements around floating HUD, got %d", len(sim.Placements()))
	}
	h.Advance(50 * time.Millisecond)
	sim.Consume(t, "animated 3D frame", term.TakeOutput())
}
