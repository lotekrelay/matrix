package main

import (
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

func TestWorkbench(t *testing.T) {
	h := utils.Render(t, workbench(),
		utils.WithSize(132, 38),
		utils.WithRootOptions(m.WithAutoTheme(wbDarkTheme, wbLightTheme)),
	)
	for _, size := range [][2]int{{80, 24}, {110, 32}, {132, 38}, {160, 46}} {
		h.Resize(size[0], size[1])
		h.ExpectText("ORBIT")
		h.ExpectText("edge-gateway")
	}
	h.Resize(132, 38)
	// Tree renders rounded branch connectors in the sidebar.
	h.ExpectText("╰──")

	// Table supports native inline '/' fuzzy filtering.
	h.Press("/")
	h.Type("search")
	h.ExpectText("search-index")
	h.ExpectText("1/8")
	h.Press("esc")

	// Select next service and open Inspector Drawer (allow spring slide-in/out).
	h.Press("down")
	h.Press("enter")
	h.Advance(400 * time.Millisecond)
	h.ExpectText("Service Inspector")
	h.ExpectText("checkout-api")
	h.Press("esc")
	h.Advance(800 * time.Millisecond)

	// Plot metric switch updates active metric readout for checkout-api.
	x, y := findTextCell(t, h.Screen(), "▐ RPS ▌")
	h.Click(x+2, y)
	h.ExpectText("9200 req/s")
	x, y = findTextCell(t, h.Screen(), "▐ Err% ▌")
	h.Click(x+2, y)
	h.ExpectText("0.08%")
	x, y = findTextCell(t, h.Screen(), "▐ P95 ▌")
	h.Click(x+2, y)
	h.ExpectText("84 ms")

	// Table header click sorts rows by column ascending then descending.
	tx, ty := findTextCell(t, h.Screen(), "Release ↕")
	h.Click(tx, ty)
	h.ExpectText("Release ↑")
	h.Click(tx, ty)
	h.ExpectText("Release ↓")
	// Descending by Release version places search-index (v51) above ledger-core (v12).
	txt := h.PlainText()
	if strings.Index(txt, "search-index") > strings.Index(txt, "ledger-core") {
		t.Fatalf("expected descending Release sort to order search-index before ledger-core:\n%s", txt)
	}

	// Tree scoping filters the fleet table and displays a scope pill in the header.
	x, y = findTextCell(t, h.Screen(), "staging (1)")
	h.Click(x, y)
	h.ExpectText("canary-router")
	if strings.Contains(h.PlainText(), "edge-gateway") {
		t.Fatalf("expected staging Tree scope to hide production services:\n%s", h.PlainText())
	}
	x, y = findTextCell(t, h.Screen(), "All Fleet (8)")
	h.Click(x, y)
	h.ExpectText("edge-gateway")

	// Density change via View popover visibly changes card spacing.
	comfyScreen := h.PlainText()
	x, y = findTextCell(t, h.Screen(), "View")
	h.Click(x, y)
	h.ExpectText("Appearance")
	x, y = findTextCell(t, h.Screen(), "Compact")
	h.Click(x, y)
	if got := h.Root().Theme().Density; got != m.DensityCompact {
		t.Fatalf("expected DensityCompact, got %v", got)
	}
	h.Press("esc")
	compactScreen := h.PlainText()
	if compactScreen == comfyScreen {
		t.Fatal("switching to Compact density did not visibly update layout")
	}
	x, y = findTextCell(t, h.Screen(), "View")
	h.Click(x, y)
	x, y = findTextCell(t, h.Screen(), "Spacious")
	h.Click(x, y)
	if got := h.Root().Theme().Density; got != m.DensitySpacious {
		t.Fatalf("expected DensitySpacious, got %v", got)
	}
	h.Press("esc")
	spaciousScreen := h.PlainText()
	if spaciousScreen == compactScreen || spaciousScreen == comfyScreen {
		t.Fatal("switching to Spacious density did not visibly update layout")
	}
	x, y = findTextCell(t, h.Screen(), "View")
	h.Click(x, y)
	x, y = findTextCell(t, h.Screen(), "Comfy")
	h.Click(x, y)
	h.Press("esc")

	// Switch across KeepMounted Tabs: Timeline (VirtualViewport), Activity (50k Stream), Engine Perf.
	h.Press("2")
	h.ExpectText("Operations Timeline")
	h.ExpectText("Today")

	h.Press("3")
	h.ExpectText("49999")
	h.ExpectText("y copy")
	h.Press("/")
	h.Type("tls\n")
	h.ExpectText("tls rotated")
	h.Press("esc")
	// Lowercase 'y' copies selected line(s) and fires the Copied toast.
	h.Press("y")
	h.ExpectText("Copied")
	h.ExpectText("1 log line(s)")

	h.Press("4")
	h.Advance(300 * time.Millisecond)
	h.ExpectText("Render Latency")
	h.ExpectText("Pipeline Breakdown")

	// Open Command Palette and return to Overview.
	h.Press("ctrl+k")
	h.Type("overview\n")
	h.ExpectText("edge-gateway")

	// Toggle light mode via root UseThemeControls.
	h.Press("m")
	if bg := h.Screen().At(0, 0).BG; bg.Luminance() < 0.5 {
		t.Fatalf("light mode kept dark background %s", bg.HexString())
	}
}

func TestLocalRollout(t *testing.T) {
	h := utils.Render(t, workbench(),
		utils.WithSize(132, 38),
		utils.WithRootOptions(m.WithAutoTheme(wbDarkTheme, wbLightTheme)),
	)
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
