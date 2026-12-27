package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	m "github.com/lotekrelay/matrix"
	"github.com/lotekrelay/matrix/matrixtest"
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
	h := matrixtest.Render(t, studio(),
		matrixtest.WithSize(120, 36),
		matrixtest.WithRootOptions(m.WithAutoTheme(studioDark, studioLight)),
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

	// Toggle Glass and Drop Shadow shortcuts and verify visible surface readout/render changes
	// without shifting layout geometry.
	h.ExpectText("Tint")
	h.Press("g")
	h.ExpectText("Glass ")
	sx, sy := findTextCell(t, h.Screen(), "Shadow")
	cx, cy := findTextCell(t, h.Screen(), "Controls")
	rx, ry := findTextCell(t, h.Screen(), "Raised")
	beforeShadow := h.PlainText()
	h.Press("s")
	if h.PlainText() == beforeShadow {
		t.Fatal("toggling shadow via 's' did not visibly update rendered screen")
	}
	if nx, ny := findTextCell(t, h.Screen(), "Shadow"); nx != sx || ny != sy {
		t.Fatalf("toggling shadow shifted Shadow label from (%d,%d) to (%d,%d)", sx, sy, nx, ny)
	}
	if nx, ny := findTextCell(t, h.Screen(), "Controls"); nx != cx || ny != cy {
		t.Fatalf("toggling shadow shifted Controls card from (%d,%d) to (%d,%d)", cx, cy, nx, ny)
	}
	if nx, ny := findTextCell(t, h.Screen(), "Raised"); nx != rx || ny != ry {
		t.Fatalf("toggling shadow shifted Raised tile from (%d,%d) to (%d,%d)", rx, ry, nx, ny)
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
	h.ExpectText("Semantic Surfaces")
	h.ExpectText(fmt.Sprintf("%d chars", len(sampleSnippet)))
	// Collapsing an Accordion inside Disclosures must not shift the Editor/Disclosures column split.
	disXBefore, _ := findTextCell(t, h.Screen(), "Disclosures")
	accX, accY := findTextCell(t, h.Screen(), "Semantic Surfaces")
	h.Click(accX, accY)
	disXAfter, _ := findTextCell(t, h.Screen(), "Disclosures")
	if disXBefore != disXAfter {
		t.Fatalf("collapsing Semantic Surfaces shifted Disclosures column X from %d to %d", disXBefore, disXAfter)
	}
	h.Click(accX, accY)

	tx, ty := findTextCell(t, h.Screen(), "Elevation: 3,")
	h.Click(tx, ty)
	h.Type("!")
	h.ExpectText(fmt.Sprintf("%d chars", len(sampleSnippet)+1))
	// Blur the TextArea (where Ctrl+K kills to end of line) before opening Command Palette.
	h.Press("tab")

	// Switch back to Controls tab, click Solid twice (in-place update) and Filled (long error with Detail),
	// let toasts auto-dismiss, then open Notification Center via 'n' to inspect full error details.
	h.Press("1")
	solX, solY := findTextCell(t, h.Screen(), "Solid")
	h.Click(solX, solY)
	h.ExpectText("Pulse")
	h.ExpectText("on")
	h.Click(solX, solY)
	h.ExpectText("off")
	if got := strings.Count(h.PlainText(), "Pulse"); got != 1 {
		t.Fatalf("expected in-place Pulse toast, found %d occurrences:\n%s", got, h.PlainText())
	}
	fillX, fillY := findTextCell(t, h.Screen(), "Filled")
	h.Click(fillX, fillY)
	h.ExpectText("Sample Error")
	h.ExpectText("Details ▸")
	h.Advance(9 * time.Second)
	if h.Contains("Sample Error") {
		t.Fatalf("expected floating Sample Error toast to auto-dismiss:\n%s", h.PlainText())
	}
	h.Press("n")
	h.Advance(600 * time.Millisecond)
	h.ExpectText("Notifications")
	h.ExpectText("Sample Error")
	h.ExpectText("Sample diagnostic line 1")
	h.Press("esc")
	h.Advance(600 * time.Millisecond)

	// Switch to 4th tab ("Gallery"):
	// 1. Starts collapsed to the bottom-right Settings tab; Phong Torus is stationary at rest,
	//    tracks mouse drag, and springs back to center with a bounce.
	h.Press("4")
	h.Advance(60 * time.Millisecond)
	h.ExpectText("Settings")
	if h.Contains("Phong Torus") {
		t.Fatal("expected Gallery settings tab to start collapsed")
	}

	torusAtRest := h.PlainText()
	h.Advance(120 * time.Millisecond)
	if h.PlainText() != torusAtRest {
		t.Fatal("Phong Torus should remain stationary at rest rather than pointlessly spinning")
	}

	// Drag the torus diagonally across the Gallery viewport and verify it visibly tilts.
	h.Dispatch(m.MouseEvent{X: 60, Y: 22, Button: m.MouseLeft, Action: m.MousePress})
	h.Dispatch(m.MouseEvent{X: 78, Y: 28, Button: m.MouseLeft, Action: m.MouseDrag})
	torusDragged := h.PlainText()
	if torusDragged == torusAtRest {
		t.Fatal("dragging mouse on Phong Torus did not rotate the 3D donut")
	}

	// Release mouse and verify underdamped spring bounces back and settles cleanly to center pose.
	h.Dispatch(m.MouseEvent{X: 78, Y: 28, Button: m.MouseLeft, Action: m.MouseRelease})
	h.Advance(80 * time.Millisecond)
	torusMidBounce := h.PlainText()
	if torusMidBounce == torusDragged || torusMidBounce == torusAtRest {
		t.Fatal("expected Phong Torus to animate through spring bounce after release")
	}
	for range 45 {
		h.Advance(25 * time.Millisecond)
	}
	if h.PlainText() != torusAtRest {
		t.Fatal("expected Phong Torus to settle back to exact center pose after spring bounce")
	}

	// Open bottom-right Settings tab via click (or 'h') and verify Wireframe is gone; cycle scenes via ']'.
	tabX, tabY := findTextCell(t, h.Screen(), "Settings")
	h.Click(tabX, tabY)
	h.ExpectText("Phong Torus")
	if h.Contains("Wireframe") {
		t.Fatal("expected Wireframe control to be removed")
	}

	h.Press("]")
	h.ExpectText("Crystal & Orbits")
	h.Advance(50 * time.Millisecond)

	h.Press("]")
	h.ExpectText("OKLCH Plasma")
	// Holding and dragging the mouse on OKLCH Plasma must not pause or freeze shader animation.
	h.Dispatch(m.MouseEvent{X: 80, Y: 22, Button: m.MouseLeft, Action: m.MousePress})
	plasmaBefore := h.PlainText()
	h.Dispatch(m.MouseEvent{X: 92, Y: 25, Button: m.MouseLeft, Action: m.MouseDrag})
	h.Advance(60 * time.Millisecond)
	if h.PlainText() == plasmaBefore {
		t.Fatal("OKLCH Plasma froze while mouse button was held/dragged")
	}
	h.Dispatch(m.MouseEvent{X: 92, Y: 25, Button: m.MouseLeft, Action: m.MouseRelease})

	h.Press("]")
	h.ExpectText("Julia Fractal")
	h.Press("b")
	h.ExpectText("Sextant")

	h.Press("]")
	h.ExpectText("Matrix Rain")
	// Collapse Settings tab via 'h' so we verify pure Matrix Rain animates and supports click bursts.
	h.Press("h")
	if h.Contains("Matrix Rain") {
		t.Fatal("expected 'h' to collapse Gallery settings tab")
	}
	h.Advance(50 * time.Millisecond)
	rainStart := h.PlainText()
	h.Advance(120 * time.Millisecond)
	if h.PlainText() == rainStart {
		t.Fatal("Matrix Rain scene in Gallery tab is stationary")
	}
	h.Click(60, 22)

	// Open Command Palette via Ctrl+K and confirm Esc dismisses without quitting.
	h.Press("ctrl+k")
	h.ExpectText("Toggle Dark / Light")
	h.Press("esc")
	h.ExpectText("Neo Studio")
}

func TestNeoStudioTextModeShadowSwitchToggle(t *testing.T) {
	darkText := studioDark
	darkText.RenderMode = m.RenderText
	lightText := studioLight
	lightText.RenderMode = m.RenderText

	h := matrixtest.Render(t, studio(),
		matrixtest.WithSize(140, 38),
		matrixtest.WithRootOptions(m.WithAutoTheme(darkText, lightText)),
	)
	h.Advance(300 * time.Millisecond)

	anchors := []string{"Deep", "Inset", "Flat", "Raised", "High", "Controls", "Theme", "Shadow"}
	posBefore := make(map[string][2]int, len(anchors))
	for _, label := range anchors {
		x, y := findTextCell(t, h.Screen(), label)
		posBefore[label] = [2]int{x, y}
	}

	// Forced text mode frames a surface in flush hairlines and casts no shadow behind it, so the
	// Shadow switch shows in the ink of the frame. Locate the bottom hairline ('▔') of the Raised tile.
	raisedX, raisedY := posBefore["Raised"][0], posBefore["Raised"][1]
	edgeRow := -1
	for y := raisedY + 1; y < raisedY+5; y++ {
		if h.Screen().At(raisedX, y).Rune == '▔' {
			edgeRow = y
			break
		}
	}
	if edgeRow < 0 {
		t.Fatalf("could not find bottom hairline edge beneath Raised at (%d,%d)", raisedX, raisedY)
	}
	canvasBG := h.Screen().At(0, 0).BG
	edgeOn := h.Screen().At(raisedX, edgeRow)
	if edgeOn.BG != canvasBG {
		t.Fatalf("expected the hairline to sit on the canvas (%v) with no shadow halo, got %v", canvasBG, edgeOn.BG)
	}

	// Click the Shadow switch directly to turn Shadow OFF.
	swX, swY := posBefore["Shadow"][0], posBefore["Shadow"][1]
	h.Click(swX, swY)
	h.Advance(300 * time.Millisecond)

	for _, label := range anchors {
		nx, ny := findTextCell(t, h.Screen(), label)
		if want := posBefore[label]; nx != want[0] || ny != want[1] {
			t.Fatalf("clicking Shadow OFF shifted %q from (%d,%d) to (%d,%d)", label, want[0], want[1], nx, ny)
		}
	}
	edgeOff := h.Screen().At(raisedX, edgeRow)
	if edgeOff.Rune != '▔' || edgeOff.BG != canvasBG {
		t.Fatalf("expected Shadow OFF to keep the hairline on the canvas, got %q on %v", edgeOff.Rune, edgeOff.BG)
	}
	if edgeOff.FG == edgeOn.FG {
		t.Fatalf("expected Shadow OFF to dim the hairline, still %v", edgeOff.FG)
	}

	// Click the EXACT same coordinates again to turn Shadow back ON.
	h.Click(swX, swY)
	h.Advance(300 * time.Millisecond)

	for _, label := range anchors {
		nx, ny := findTextCell(t, h.Screen(), label)
		if want := posBefore[label]; nx != want[0] || ny != want[1] {
			t.Fatalf("clicking Shadow ON shifted %q from (%d,%d) to (%d,%d)", label, want[0], want[1], nx, ny)
		}
	}
	if edgeBack := h.Screen().At(raisedX, edgeRow).FG; edgeBack != edgeOn.FG {
		t.Fatalf("expected Shadow back ON to restore the hairline ink %v, got %v", edgeOn.FG, edgeBack)
	}
}

func TestNeoStudioLightModeRainNotificationDrawerKitty(t *testing.T) {
	caps := m.Capabilities{
		ColorProfile:  m.ProfileTrueColor,
		SyncOutput:    true,
		KittyGraphics: true,
		CellWidthPx:   16,
		CellHeightPx:  32,
		MouseSGR:      true,
	}
	sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = 16, 32
	term := matrixtest.NewTerminal(140, 40)
	term.SetCapabilities(caps)

	h := matrixtest.Render(t, studio(),
		matrixtest.WithTerminal(term),
		matrixtest.WithRootOptions(m.WithAutoTheme(studioDark, studioLight)),
	)
	sim.Consume(t, "initial render", term.TakeOutput())

	// Push an error notification, switch to Light mode, and open the Rain tab.
	fillX, fillY := findTextCell(t, h.Screen(), "Filled")
	h.Click(fillX, fillY)
	sim.Consume(t, "push error toast", term.TakeOutput())

	h.Press("m")
	sim.Consume(t, "switch to light mode", term.TakeOutput())
	h.ExpectText("light")

	rx, ry := findTextCell(t, h.Screen(), "Gallery")
	h.Click(rx, ry)
	// Cycle to Matrix Rain scene inside the Gallery tab so rain animates beneath the drawer in Light Mode.
	for range 4 {
		h.Press("]")
	}
	h.Advance(50 * time.Millisecond)
	sim.Consume(t, "switch to Gallery rain scene", term.TakeOutput())

	// Open the Notification Center drawer via 'n' over Light Mode Rain and step through spring frames.
	h.Press("n")
	sim.Consume(t, "open notif drawer frame 0", term.TakeOutput())
	uploadsAfterOpenFrame0 := sim.Stats.Uploads

	for range 25 {
		h.Advance(16 * time.Millisecond)
		sim.Consume(t, "open notif drawer slide frame", term.TakeOutput())
	}
	h.ExpectText("Sample Error")
	// Steady Drawer backdrop must only upload the Drawer's own morph strips once as they slide into view,
	// never re-uploading background Kitty strips per spring tick; a second open must do 0 uploads.
	if extraUploads := sim.Stats.Uploads - uploadsAfterOpenFrame0; extraUploads > 24 {
		t.Fatalf("expected steady backdrop during drawer slide-in without Kitty upload storm, got %d extra uploads", extraUploads)
	}

	// Pressing Escape starts sliding the drawer closed while keeping notification cards mounted mid-slide.
	h.Press("esc")
	h.Advance(32 * time.Millisecond)
	sim.Consume(t, "closing notif drawer mid-slide", term.TakeOutput())
	h.ExpectText("Sample Error")

	h.Advance(600 * time.Millisecond)
	sim.Consume(t, "closed notif drawer", term.TakeOutput())
	if h.Contains("Sample diagnostic line 1") {
		t.Fatalf("expected notification drawer to unmount after closing:\n%s", h.PlainText())
	}

	// Re-opening the Notification Center across 25 spring frames must hit kittyStore without a re-upload storm.
	uploadsBeforeReopen := sim.Stats.Uploads
	h.Press("n")
	sim.Consume(t, "reopen notif drawer frame 0", term.TakeOutput())
	for range 25 {
		h.Advance(16 * time.Millisecond)
		sim.Consume(t, "reopen notif drawer slide frame", term.TakeOutput())
	}
	if reopenUploads := sim.Stats.Uploads - uploadsBeforeReopen; reopenUploads > 8 {
		t.Fatalf("expected cached Kitty strips when reopening notification drawer, got %d uploads", reopenUploads)
	}
}

func TestNeoStudio3DKittyOcclusionAndStreaming(t *testing.T) {
	for _, dialect := range []matrixtest.KittyDialect{matrixtest.KittyDialectKitty, matrixtest.KittyDialectKonsole} {
		t.Run(dialect.String(), func(t *testing.T) {
			caps := m.Capabilities{
				ColorProfile:  m.ProfileTrueColor,
				SyncOutput:    true,
				KittyGraphics: true,
				CellWidthPx:   16,
				CellHeightPx:  32,
				MouseSGR:      true,
			}
			sim := matrixtest.NewKittySim(dialect)
			sim.CellWidthPx, sim.CellHeightPx = 16, 32
			term := matrixtest.NewTerminal(120, 36)
			term.SetCapabilities(caps)

			h := matrixtest.Render(t, studio(),
				matrixtest.WithTerminal(term),
				matrixtest.WithRootOptions(m.WithAutoTheme(studioDark, studioLight)),
			)
			sim.Consume(t, "initial studio", term.TakeOutput())

			h.Press("4")
			h.Press("h")
			h.Advance(20 * time.Millisecond)
			sim.Consume(t, "Gallery tab torus + opaque settings dock", term.TakeOutput())
			h.ExpectText("Phong Torus")
			if len(sim.Placements()) < 3 {
				t.Fatalf("expected occluded Kitty placements around docked Gallery settings, got %d", len(sim.Placements()))
			}

			// Switch to animated Crystal & Orbits and stream 10 frames; ephemeral 3D frames must evict 1-for-1.
			h.Press("]")
			sim.Consume(t, "switch to crystal", term.TakeOutput())
			storedBeforeStream := sim.StoredImages()
			bytesBeforeStream := sim.StoredBytes()
			for range 10 {
				h.Advance(20 * time.Millisecond)
				sim.Consume(t, "animated crystal frame", term.TakeOutput())
			}
			if dialect == matrixtest.KittyDialectKitty {
				if extraImgs := sim.StoredImages() - storedBeforeStream; extraImgs > 1 {
					t.Fatalf("expected ephemeral streaming frames to evict immediately, leaked +%d images (+%d bytes)",
						extraImgs, sim.StoredBytes()-bytesBeforeStream)
				}
			}
		})
	}
}

func TestMeshOutwardWinding(t *testing.T) {
	check := func(name string, mesh *mesh3D) {
		t.Helper()
		if len(mesh.tris) == 0 {
			t.Fatalf("%s has no triangles", name)
		}
		for i, tr := range mesh.tris {
			a, b, c := mesh.verts[tr.a], mesh.verts[tr.b], mesh.verts[tr.c]
			ab := vec3{b.x - a.x, b.y - a.y, b.z - a.z}
			ac := vec3{c.x - a.x, c.y - a.y, c.z - a.z}
			cross := vec3{
				ab.y*ac.z - ab.z*ac.y,
				ab.z*ac.x - ab.x*ac.z,
				ab.x*ac.y - ab.y*ac.x,
			}
			na, nb, nc := mesh.norms[tr.a], mesh.norms[tr.b], mesh.norms[tr.c]
			avgN := vec3{na.x + nb.x + nc.x, na.y + nb.y + nc.y, na.z + nb.z + nc.z}
			dot := cross.x*avgN.x + cross.y*avgN.y + cross.z*avgN.z
			if dot <= 0 {
				t.Fatalf("%s triangle %d (%+v) has inward/inverted winding: dot(cross, norm) = %f <= 0", name, i, tr, dot)
			}
		}
	}
	check("torus", newTorusMesh())
	check("crystal", newCrystalMesh())
}

func TestTorusForegroundOccludesBackgroundAndCameraYaw(t *testing.T) {
	torus := newTorusMesh()
	topRGB, botRGB := defaultBackdropStops(true)
	fb := m.NewFramebuffer(240, 180)
	torus.render(fb, 0, 0, 1.0, true, false, true, 0, topRGB, botRGB)

	cx, cy := fb.Width/2, fb.Height/2
	centerIdx := cy*fb.Width + cx
	gotInvZ := torus.zbuf[centerIdx]
	centerPlaneInvZ := float32(1.0 / 3.4)
	if gotInvZ <= centerPlaneInvZ {
		t.Fatalf("expected foreground front tube (invZ > %.4f) at screen center, got invZ=%.4f",
			centerPlaneInvZ, gotInvZ)
	}

	// Verify camera-space horizontal yaw actually swivels the tilted torus in 3D (unlike local-Y spin).
	fbRest := m.NewFramebuffer(240, 180)
	torus.render(fbRest, 0, torusRestPitch, 1.0, true, false, true, 0, topRGB, botRGB)
	hashRest := fbRest.ContentHash()

	fbSwivel := m.NewFramebuffer(240, 180)
	torus.render(fbSwivel, 0.55, torusRestPitch, 1.0, true, false, true, 0, topRGB, botRGB)
	if fbSwivel.ContentHash() == hashRest {
		t.Fatal("expected camera-space yaw drag to swivel tilted torus silhouette in 3D")
	}

	// Verify background 3D lines behind foreground torus surface are rejected by Z-testing.
	fbEdge := m.NewFramebuffer(240, 180)
	torus.render(fbEdge, 0, 0.2, 1.0, true, false, true, 0, topRGB, botRGB)
	before := fbEdge.Pixel(cx, cy)
	drawLineAA3D(fbEdge, torus.zbuf, float64(cx-30), float64(cy), 0.22, float64(cx+30), float64(cy), 0.22, 0.0025, m.RGB(255, 0, 0))
	if after := fbEdge.Pixel(cx, cy); after != before {
		t.Fatalf("background 3D line bled over foreground torus surface: %v -> %v", before, after)
	}
}

func TestCrystalOrbitsZBufferedOcclusion(t *testing.T) {
	crystal := newCrystalMesh()
	topRGB, botRGB := defaultBackdropStops(true)
	fb := m.NewFramebuffer(200, 160)
	crystal.render(fb, 0, 0, 1.0, true, true, false, 0, topRGB, botRGB)

	cx, cy := fb.Width/2, fb.Height/2
	crystalPixel := fb.Pixel(cx, cy)
	crystalInvZ := crystal.zbuf[cy*fb.Width+cx]
	if crystalInvZ <= float32(1.0/3.4) {
		t.Fatalf("expected crystal front facet at center, got invZ=%.4f", crystalInvZ)
	}

	fillSphere3D(fb, crystal.zbuf, cx, cy, 5, 0.204, m.RGB(255, 20, 20))
	if got := fb.Pixel(cx, cy); got != crystalPixel {
		t.Fatalf("background satellite sphere occluded foreground crystal: got %v, want %v", got, crystalPixel)
	}

	frontCol := m.RGB(40, 250, 120)
	fillSphere3D(fb, crystal.zbuf, cx, cy, 5, 0.526, frontCol)
	if got := fb.Pixel(cx, cy); got != frontCol {
		t.Fatalf("foreground satellite sphere did not render over crystal: got %v, want %v", got, frontCol)
	}
}
