package matrix_test

import (
	"fmt"
	"testing"

	"github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestFlexboxCSSGridStickyAndMeasure(t *testing.T) {
	var measured matrix.Rect
	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		ref, r := matrix.UseMeasure(c)
		measured = r
		return matrix.Grid(matrix.Props{
			Style: matrix.NewStyle().W(40).H(10).Grid(matrix.TrackCells(10), matrix.Fr(1), matrix.Fr(2)).GapAll(1),
		},
			matrix.Box(matrix.Props{Style: matrix.NewStyle().H(3).BGColor(matrix.Hex("#223344"))}, matrix.Text("Left")),
			matrix.Box(matrix.Props{Ref: ref, Style: matrix.NewStyle().H(3).BGColor(matrix.Hex("#334455"))}, matrix.Text("Mid")),
			matrix.Box(matrix.Props{Style: matrix.NewStyle().H(3).BGColor(matrix.Hex("#445566"))}, matrix.Text("Right")),
		)
	})

	h := matrixtest.Render(t, app(), matrixtest.WithSize(40, 10))
	h.ExpectText("Left")
	h.ExpectText("Mid")
	h.ExpectText("Right")
	// 40 total - 10 fixed - 2 gaps = 28 remaining split 1fr:2fr => Mid width = 10, Right width = 18.
	if measured.W != 10 || measured.H != 3 {
		t.Fatalf("expected measured 1fr Grid item 10x3, got %+v", measured)
	}

	// Sticky header inside an uncontrolled OverflowScroll container stays pinned at row 0 on wheel scroll.
	rows := make([]matrix.Node, 0, 20)
	rows = append(rows, matrix.Box(matrix.Props{
		Style: matrix.NewStyle().WPct(100).H(1).Sticky().TopOffset(0).BGColor(matrix.Hex("#112233")),
	}, matrix.Text("STICKY-HEADER")))
	for i := range 18 {
		rows = append(rows, matrix.Text(fmt.Sprintf("Item-%02d", i)))
	}
	hScroll := matrixtest.Render(t, matrix.Col(matrix.Props{
		Style: matrix.NewStyle().W(24).H(6).Scroll(),
	}, rows...), matrixtest.WithSize(24, 6))

	hScroll.ExpectText("STICKY-HEADER")
	hScroll.ExpectText("Item-00")
	hScroll.Wheel(4, 3, matrix.MouseWheelDown)
	hScroll.Wheel(4, 3, matrix.MouseWheelDown)
	hScroll.ExpectText("STICKY-HEADER")
	if hScroll.Contains("Item-00") {
		t.Fatalf("expected Item-00 to have scrolled out under sticky header")
	}
	hScroll.ExpectText("Item-06")
}

func TestRichTextSpansLosslessBlittersAndPortalOcclusion(t *testing.T) {
	// RichText inline multi-span styling, word-wrapping, and OSC 8 hyperlinks.
	vt := matrixtest.NewVT(26, 6)
	st := matrixtest.NewStage(t, vt)
	st.Element = matrix.Col(matrix.Props{Style: matrix.NewStyle().W(26).H(6)},
		matrix.RichText(matrix.Props{Style: matrix.NewStyle().W(20)},
			matrix.S("Matrix ", matrix.NewStyle().FGColor(matrix.Hex("#66ccff")).Bold()),
			matrix.S("React19 ", matrix.NewStyle().FGColor(matrix.Hex("#ff9966")).Italic()),
			matrix.S("Docs", matrix.NewStyle().FGColor(matrix.Hex("#88ff88")).Underline().Link("https://example.com/docs")),
		),
	)
	st.Cursor = matrix.Cursor{Active: true, X: 2, Y: 3, Shape: matrix.CursorBar, Blink: true}
	st.Frame()
	if diff := st.Mismatch(0); diff != "" {
		t.Fatalf("VT screen mismatch on RichText + Cursor:\n%s", diff)
	}
	if vt.At(15, 0).Link != "https://example.com/docs" {
		t.Fatalf("expected OSC 8 link on 'Docs' span, got %q", vt.At(15, 0).Link)
	}

	// Lossless subcell blitters (HalfBlock, Quadrant, Sextant, Braille) via PixelsMode.
	modes := []matrix.GraphicsMode{
		matrix.GraphicsHalfBlock,
		matrix.GraphicsQuadrant,
		matrix.GraphicsSextant,
		matrix.GraphicsBraille,
	}
	for _, m := range modes {
		fb := matrix.NewFramebuffer(16, 12)
		fb.Clear(matrix.RGB(20, 30, 50))
		fb.FillCircle(8, 6, 4, matrix.RGB(240, 120, 60))
		vtSub := matrixtest.NewVT(16, 6)
		stSub := matrixtest.NewStage(t, vtSub)
		stSub.Framebuffer = fb
		stSub.Mode = m
		stSub.Frame()
		if diff := stSub.Mismatch(0); diff != "" {
			t.Fatalf("VT diff mismatch for blitter mode %v:\n%s", m, diff)
		}
	}

	// Kitty image occluded by a modal Portal splits cleanly into 4 non-overlapping sub-placements
	// so the Portal text renders legibly with zero Kitty z-index bleed!
	kittyCaps := matrix.Capabilities{
		ColorProfile:  matrix.ProfileTrueColor,
		SyncOutput:    true,
		KittyGraphics: true,
		CellWidthPx:   8,
		CellHeightPx:  16,
		OSC8:          true,
		MouseSGR:      true,
	}
	sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = 8, 16
	term := matrixtest.NewTerminal(30, 12)
	term.SetCapabilities(kittyCaps)

	bgImg := matrix.NewFramebuffer(160, 160)
	bgImg.Clear(matrix.RGB(40, 90, 180))

	hOcc := matrixtest.Render(t,
		matrix.Box(matrix.Props{Style: matrix.NewStyle().W(30).H(12)},
			matrix.Image(bgImg, matrix.GraphicsKitty, matrix.Props{Style: matrix.NewStyle().W(20).H(10)}),
			matrix.Portal(100,
				matrix.Box(matrix.Props{
					Style: matrix.NewStyle().Absolute().LeftOffset(5).TopOffset(3).W(10).H(4).BGColor(matrix.RGB(20, 20, 25)),
				}, matrix.Text("ModalTop")),
			),
		),
		matrixtest.WithTerminal(term),
	)
	hOcc.ExpectText("ModalTop")
	sim.Feed(term.TakeOutput())
	if err := sim.Err(); err != nil {
		t.Fatalf("KittySim error during 4-piece portal occlusion: %v", err)
	}
	// None of the remaining Kitty placements may overlap the Portal rectangle (5,3 10x4).
	portalRect := matrix.Rect{X: 5, Y: 3, W: 10, H: 4}
	if overlapping := sim.PlacementsAt(portalRect); len(overlapping) != 0 {
		t.Fatalf("expected 0 Kitty placements overlapping Portal rect, got %d", len(overlapping))
	}
}
