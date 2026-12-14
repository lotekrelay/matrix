package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/tests/utils"
)

func findTextCell(t *testing.T, buf *m.Buffer, needle string) (int, int) {
	t.Helper()
	lines := strings.Split(buf.PlainText(), "\n")
	for y, line := range lines {
		if byteIdx := strings.Index(line, needle); byteIdx >= 0 {
			return m.StringWidth(line[:byteIdx]), y
		}
	}
	t.Fatalf("text %q not found on screen:\n%s", needle, buf.PlainText())
	return 0, 0
}

func TestNeoStudio(t *testing.T) {
	h := utils.Render(t, studio(),
		utils.WithSize(120, 36),
		utils.WithRootOptions(m.WithAutoTheme(studioDark, studioLight)),
	)
	for _, size := range [][2]int{{80, 26}, {100, 30}, {120, 36}, {160, 46}} {
		h.Resize(size[0], size[1])
		h.Advance(600 * time.Millisecond)
		for _, label := range []string{"Neo Studio", "Deep", "High", "Controls", "65%"} {
			h.ExpectText(label)
		}
	}
	h.Resize(120, 36)
	h.Advance(300 * time.Millisecond)

	// Toggle Glass and Drop Shadow shortcuts and verify visible surface readout/render changes.
	h.ExpectText("Tint")
	h.Press("g")
	h.ExpectText("Glass ")
	beforeShadow := h.PlainText()
	h.Press("s")
	if h.PlainText() == beforeShadow {
		t.Fatal("toggling shadow via 's' did not visibly update rendered screen")
	}
	h.Press("s")
	h.Press("g")

	// Density switching (Compact / Comfy / Spacious) visibly reflows cards and showcase buttons.
	comfyScreen := h.PlainText()
	x, y := findTextCell(t, h.Screen(), "Compact")
	h.Click(x, y)
	if got := h.Root().Theme().Density; got != m.DensityCompact {
		t.Fatalf("expected DensityCompact, got %v", got)
	}
	compactScreen := h.PlainText()
	if compactScreen == comfyScreen {
		t.Fatal("switching to Compact density did not visibly change layout")
	}
	x, y = findTextCell(t, h.Screen(), "Spacious")
	h.Click(x, y)
	if got := h.Root().Theme().Density; got != m.DensitySpacious {
		t.Fatalf("expected DensitySpacious, got %v", got)
	}
	spaciousScreen := h.PlainText()
	if spaciousScreen == compactScreen || spaciousScreen == comfyScreen {
		t.Fatal("switching to Spacious density did not visibly change layout")
	}
	x, y = findTextCell(t, h.Screen(), "Comfy")
	h.Click(x, y)

	// Cycle OKLCH seed, toggle Light mode, rotate directional light, trigger FLIP Motion reorder.
	h.Press("c")
	h.ExpectText("Deep Cobalt")
	h.Press("m")
	h.ExpectText("light")
	h.Press("l")
	h.ExpectText("top-right")
	h.Press("o")
	h.Advance(250 * time.Millisecond)
	h.ExpectText("Inset")

	// Switch to Palette & Island tab and verify scoped island uses opposite polarity.
	h.Press("2")
	h.ExpectText("Derived Palette")
	h.ExpectText("Dark Island")
	ix, iy := findTextCell(t, h.Screen(), "Dark Island")
	if outerLum := h.Screen().At(0, 0).BG.Luminance(); outerLum < 0.5 {
		t.Fatalf("expected bright outer light-mode canvas, got lum=%.2f", outerLum)
	}
	if islandLum := h.Screen().At(ix, iy).BG.Luminance(); islandLum > 0.35 {
		t.Fatalf("expected dark scoped island surface, got lum=%.2f", islandLum)
	}
	// Flip main app back to Dark mode and verify island switches to bright Light Island.
	h.Press("m")
	h.ExpectText("Light Island")
	ix, iy = findTextCell(t, h.Screen(), "Light Island")
	if islandLum := h.Screen().At(ix, iy).BG.Luminance(); islandLum < 0.5 {
		t.Fatalf("expected bright scoped light island surface, got lum=%.2f", islandLum)
	}

	// Switch to Forms tab and verify TextArea editing updates live character counter.
	h.Press("3")
	h.ExpectText("Editor")
	h.ExpectText("Semantic Badges")
	h.ExpectText(fmt.Sprintf("%d chars", len(sampleSnippet)))
	tx, ty := findTextCell(t, h.Screen(), "Elevation: 3,")
	h.Click(tx, ty)
	h.Type("!")
	h.ExpectText(fmt.Sprintf("%d chars", len(sampleSnippet)+1))
	// Blur the TextArea (where Ctrl+K kills to end of line) before opening Command Palette.
	h.Press("tab")

	// Open Command Palette via Ctrl+K and confirm Esc dismisses without quitting.
	h.Press("ctrl+k")
	h.ExpectText("Toggle Dark / Light")
	h.Press("esc")
	h.ExpectText("Neo Studio")
}
