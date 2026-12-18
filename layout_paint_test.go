package matrix_test

import (
	"fmt"
	"math"
	"strings"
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
	// 40 total - 10 fixed - 2 gaps = 28 remaining split 1fr:2fr => Mid width = 9, Right width = 19.
	if measured.W != 9 || measured.H != 3 {
		t.Fatalf("expected measured 1fr Grid item 9x3, got %+v", measured)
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

func TestGridSpanTracksRespectFrRatiosAndMaxLimit(t *testing.T) {
	// 1. Definite W(40).Grid(Fr(1), Fr(3)) with a 36-wide Span(2, 1) header must preserve 1:3 -> 10:30.
	var c0, c1 *matrix.HostNode
	matrixtest.Render(t, matrix.Grid(matrix.Props{
		Style: matrix.NewStyle().W(40).Grid(matrix.Fr(1), matrix.Fr(3)),
	},
		matrix.Box(matrix.Props{Style: matrix.NewStyle().W(36).H(1).Span(2, 1)}, matrix.Text("Header")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { c0 = n }, Style: matrix.NewStyle().H(1)}, matrix.Text("A")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { c1 = n }, Style: matrix.NewStyle().H(1)}, matrix.Text("B")),
	), matrixtest.WithSize(40, 6))
	if c0 == nil || c1 == nil {
		t.Fatal("expected definite Fr grid refs to attach")
	}
	if b0, b1 := c0.Bounds(), c1.Bounds(); b0.X != 0 || b0.W != 10 || b1.X != 10 || b1.W != 30 {
		t.Fatalf("W(40).Grid(Fr(1),Fr(3)) with Span(2,1) header: col0=%+v col1=%+v, want X=0/W=10 and X=10/W=30", b0, b1)
	}

	// 2. Auto-width Grid(Fr(1), Fr(9)) inside 120-wide AlignStart parent with 20-wide Span(2, 1) item -> width 20 (tracks 2 + 18).
	var autoFrGrid, af0, af1 *matrix.HostNode
	matrixtest.Render(t, matrix.Col(matrix.Props{
		Style: matrix.NewStyle().W(120).Align(matrix.AlignStart),
	},
		matrix.Grid(matrix.Props{
			Ref:   func(n *matrix.HostNode) { autoFrGrid = n },
			Style: matrix.NewStyle().Grid(matrix.Fr(1), matrix.Fr(9)),
		},
			matrix.Box(matrix.Props{Style: matrix.NewStyle().W(20).H(1).Span(2, 1)}),
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { af0 = n }, Style: matrix.NewStyle().H(1)}),
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { af1 = n }, Style: matrix.NewStyle().H(1)}),
		),
	), matrixtest.WithSize(120, 6))
	if autoFrGrid == nil || af0 == nil || af1 == nil {
		t.Fatal("expected auto-width Fr grid refs to attach")
	}
	if g := autoFrGrid.Bounds(); g.W != 20 {
		t.Fatalf("auto-width Grid(Fr(1),Fr(9)) with W(20).Span(2,1): grid=%+v, want W=20", g)
	}
	if b0, b1 := af0.Bounds(), af1.Bounds(); b0.W != 2 || b1.X != 2 || b1.W != 18 {
		t.Fatalf("auto-width Grid(Fr(1),Fr(9)) tracks: col0=%+v col1=%+v, want W=2 and X=2/W=18", b0, b1)
	}

	// 3. Definite W(40).Grid(TrackAuto(), Fr(1), Fr(3)) with 36-wide Span(3, 1) header and "*" in col 0 -> col 0 width 1.
	var autoCol, fr1Col, fr3Col *matrix.HostNode
	matrixtest.Render(t, matrix.Grid(matrix.Props{
		Style: matrix.NewStyle().W(40).Grid(matrix.TrackAuto(), matrix.Fr(1), matrix.Fr(3)),
	},
		matrix.Box(matrix.Props{Style: matrix.NewStyle().W(36).H(1).Span(3, 1)}, matrix.Text("Header")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { autoCol = n }, Style: matrix.NewStyle().H(1)}, matrix.Text("*")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { fr1Col = n }, Style: matrix.NewStyle().H(1)}, matrix.Text("A")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { fr3Col = n }, Style: matrix.NewStyle().H(1)}, matrix.Text("B")),
	), matrixtest.WithSize(40, 6))
	if autoCol == nil || fr1Col == nil || fr3Col == nil {
		t.Fatal("expected mixed Auto+Fr grid refs to attach")
	}
	if b0, b1, b2 := autoCol.Bounds(), fr1Col.Bounds(), fr3Col.Bounds(); b0.W != 1 || b1.X != 1 || b1.W != 10 || b2.X != 11 || b2.W != 29 {
		t.Fatalf("W(40).Grid(Auto,Fr(1),Fr(3)) with Span(3,1): col0=%+v col1=%+v col2=%+v, want W=1, X=1/W=10, X=11/W=29", b0, b1, b2)
	}

	// 4. Auto-width Grid(MinMax(TrackAuto(), TrackCells(5)), TrackAuto()) inside 40-wide AlignStart VStack
	// with W(20).Span(2, 1) must water-fill surplus past the 5-cell maxLimit into col 1 -> width 20 (tracks 5 + 15).
	var cappedGrid, cap0, cap1 *matrix.HostNode
	matrixtest.Render(t, matrix.VStack(
		matrix.Grid(matrix.Props{
			Ref:   func(n *matrix.HostNode) { cappedGrid = n },
			Style: matrix.NewStyle().Grid(matrix.MinMax(matrix.TrackAuto(), matrix.TrackCells(5)), matrix.TrackAuto()),
		},
			matrix.Box(matrix.Props{Style: matrix.NewStyle().W(20).H(1).Span(2, 1)}),
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { cap0 = n }, Style: matrix.NewStyle().H(1)}),
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { cap1 = n }, Style: matrix.NewStyle().H(1)}),
		),
	).Style(matrix.NewStyle().W(40).Align(matrix.AlignStart)), matrixtest.WithSize(40, 6))
	if cappedGrid == nil || cap0 == nil || cap1 == nil {
		t.Fatal("expected capped intrinsic grid refs to attach")
	}
	if g, b0, b1 := cappedGrid.Bounds(), cap0.Bounds(), cap1.Bounds(); g.W != 20 || b0.W != 5 || b1.X != 5 || b1.W != 15 {
		t.Fatalf("auto-width Grid(MinMax(Auto,5),Auto) with W(20).Span(2,1): grid=%+v col0=%+v col1=%+v, want grid W=20, col0 W=5, col1 X=5/W=15", g, b0, b1)
	}
}

func TestFlexAndGridWrapCJKAndPathsViaUAX14MinContent(t *testing.T) {
	// 1. CJK sentence inside a W(20) Row wraps cleanly within 20 cells.
	var cjkChild *matrix.HostNode
	matrixtest.Render(t, matrix.Col(matrix.Props{
		Style: matrix.NewStyle().W(40).Align(matrix.AlignStart),
	},
		matrix.Row(matrix.Props{
			Style: matrix.NewStyle().W(20).Align(matrix.AlignStart),
		},
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { cjkChild = n }},
				matrix.Text("こんにちは世界、日本語の長い文章テストです"),
			),
		),
	), matrixtest.WithSize(40, 8))
	if cjkChild == nil {
		t.Fatal("expected CJK child ref to attach")
	}
	if b := cjkChild.Bounds(); b.W > 20 || b.H <= 1 {
		t.Fatalf("expected CJK text in W(20) Row to wrap within 20 cols, got %+v", b)
	}

	// 2. Slash-delimited path inside W(20).Grid(Fr(1)) wraps cleanly within 20 cells.
	var pathChild *matrix.HostNode
	matrixtest.Render(t, matrix.Col(matrix.Props{
		Style: matrix.NewStyle().W(40).Align(matrix.AlignStart),
	},
		matrix.Grid(matrix.Props{
			Style: matrix.NewStyle().W(20).Grid(matrix.Fr(1)),
		},
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { pathChild = n }},
				matrix.Text("/usr/local/share/matrix/components/layout_flex.go"),
			),
		),
	), matrixtest.WithSize(40, 8))
	if pathChild == nil {
		t.Fatal("expected path child ref to attach")
	}
	if b := pathChild.Bounds(); b.W > 20 || b.H <= 1 {
		t.Fatalf("expected path text in W(20) Grid(Fr(1)) to wrap within 20 cols, got %+v", b)
	}

	// 3. ANSI OSC sequence containing spaces and ANSI-only WrapChar text do not inflate min-content width.
	var oscChild, oscAfter, ansiCharAfter *matrix.HostNode
	matrixtest.Render(t, matrix.Col(matrix.Props{
		Style: matrix.NewStyle().W(20).Align(matrix.AlignStart),
	},
		matrix.Row(matrix.Props{
			Style: matrix.NewStyle().W(10).Align(matrix.AlignStart),
		},
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { oscChild = n }},
				matrix.Text("\x1b]0;Hello World\x07ok"),
			),
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { oscAfter = n }, Style: matrix.NewStyle().W(1).H(1)}),
		),
		matrix.Row(matrix.Props{
			Style: matrix.NewStyle().W(10).Align(matrix.AlignStart),
		},
			matrix.Text("\x1b[31m\x1b[0m", matrix.NewStyle().WrapMode(matrix.WrapChar)),
			matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { ansiCharAfter = n }, Style: matrix.NewStyle().W(1).H(1)}),
		),
	), matrixtest.WithSize(20, 6))
	if oscChild == nil || oscAfter == nil || ansiCharAfter == nil {
		t.Fatal("expected ANSI text refs to attach")
	}
	if b := oscChild.Bounds(); b.W != 2 || oscAfter.Bounds().X != 2 {
		t.Fatalf("OSC text in W(10) Row: child=%+v after=%+v, want W=2 and after.X=2", b, oscAfter.Bounds())
	}
	if x := ansiCharAfter.Bounds().X; x != 0 {
		t.Fatalf("ANSI-only WrapChar text in W(10) Row: after.X=%d, want 0", x)
	}
}

func TestDisplayTextSuffixWideAndCombiningChars(t *testing.T) {
	// Wide CJK suffix ("円/月", display width 5) must reserve full cell width and emit
	// Width=2 lead + Width=0 continuation cells so VT output matches the buffer exactly.
	vtWide := matrixtest.NewVT(20, 4)
	stWide := matrixtest.NewStage(t, vtWide, matrixtest.WithRootOptions(matrix.WithRenderMode(matrix.RenderText)))
	stWide.Element = matrix.Col(matrix.Props{Style: matrix.NewStyle().W(20).H(4).Align(matrix.AlignStart)},
		matrix.DisplayText("42", matrix.DisplayTextProps{Suffix: "円/月"}),
	)
	stWide.Frame()
	if diff := stWide.Mismatch(0); diff != "" {
		t.Fatalf("VT mismatch for DisplayText wide suffix:\n%s", diff)
	}
	bufWide := stWide.Harness.Screen()
	foundYen, foundMonth := false, false
	for y := range bufWide.Height {
		for x := range bufWide.Width {
			c := bufWide.At(x, y)
			if c.Rune == '円' {
				if c.Width != 2 || x+1 >= bufWide.Width || bufWide.At(x+1, y).Width != 0 {
					t.Fatalf("expected '円' at (%d,%d) to occupy Width=2 + Width=0 continuation, got %+v and next %+v",
						x, y, c, bufWide.At(x+1, y))
				}
				foundYen = true
			}
			if c.Rune == '月' {
				if c.Width != 2 || x+1 >= bufWide.Width || bufWide.At(x+1, y).Width != 0 {
					t.Fatalf("expected '月' at (%d,%d) to occupy Width=2 + Width=0 continuation, got %+v and next %+v",
						x, y, c, bufWide.At(x+1, y))
				}
				foundMonth = true
			}
		}
	}
	if !foundYen || !foundMonth {
		t.Fatalf("expected both '円' and '月' suffix cells to render:\n%s", bufWide.PlainText())
	}
	if !strings.Contains(vtWide.Text(), "円/月") {
		t.Fatalf("expected VT screen to contain suffix %q:\n%s", "円/月", vtWide.Text())
	}

	// Combining-mark grapheme suffix ("e\u0301", display width 1) must render as a single
	// Width=1 grapheme cell rather than two separate Width=1 cells.
	vtComb := matrixtest.NewVT(20, 4)
	stComb := matrixtest.NewStage(t, vtComb, matrixtest.WithRootOptions(matrix.WithRenderMode(matrix.RenderText)))
	stComb.Element = matrix.Col(matrix.Props{Style: matrix.NewStyle().W(20).H(4).Align(matrix.AlignStart)},
		matrix.DisplayText("99", matrix.DisplayTextProps{Suffix: "e\u0301"}),
	)
	stComb.Frame()
	if diff := stComb.Mismatch(0); diff != "" {
		t.Fatalf("VT mismatch for DisplayText combining suffix:\n%s", diff)
	}
	bufComb := stComb.Harness.Screen()
	foundComb := false
	for y := range bufComb.Height {
		for x := range bufComb.Width {
			c := bufComb.At(x, y)
			if c.Grapheme == "e\u0301" {
				if c.Width != 1 {
					t.Fatalf("expected combining grapheme cell at (%d,%d) to have Width=1, got %+v", x, y, c)
				}
				foundComb = true
			}
			if c.Rune == '\u0301' {
				t.Fatalf("unexpected standalone combining mark cell at (%d,%d): %+v", x, y, c)
			}
		}
	}
	if !foundComb {
		t.Fatalf("expected combining grapheme %q cell in buffer:\n%s", "e\u0301", bufComb.PlainText())
	}
	if !strings.Contains(vtComb.Text(), "e\u0301") {
		t.Fatalf("expected VT screen to contain suffix %q:\n%s", "e\u0301", vtComb.Text())
	}
}

func TestIncrementalDamagePropagatesToOverflowingDescendants(t *testing.T) {
	red := matrix.RGB(220, 40, 40)
	blue := matrix.RGB(40, 120, 240)

	for _, tc := range []struct {
		name     string
		overflow matrix.Overflow
	}{
		{name: "OverflowVisible", overflow: matrix.OverflowVisible},
		{name: "OverflowHidden", overflow: matrix.OverflowHidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			render := func(fg matrix.Color) matrix.Node {
				wrapperStyle := matrix.NewStyle().Absolute().LeftOffset(10).TopOffset(0).W(6).H(1)
				wrapperStyle.Overflow = tc.overflow
				return matrix.Box(
					matrix.Props{Style: matrix.NewStyle().W(5).H(1).FGColor(fg)},
					matrix.Box(
						matrix.Props{Style: wrapperStyle},
						matrix.Text("HELLO"),
					),
				)
			}

			h := matrixtest.Render(t, render(red), matrixtest.WithSize(30, 6))
			if c := h.Screen().At(10, 0); c.Rune != 'H' || c.FG != red {
				t.Fatalf("frame 1 cell (10,0): got rune=%q fg=%+v, want 'H' and %+v", c.Rune, c.FG, red)
			}

			h.ReRender(render(blue))
			for i, wantRune := range "HELLO" {
				if c := h.Screen().At(10+i, 0); c.Rune != wantRune || c.FG != blue {
					t.Fatalf("frame 2 cell (%d,0): got rune=%q fg=%+v, want %q and %+v", 10+i, c.Rune, c.FG, wantRune, blue)
				}
			}
		})
	}
}

func TestPaintRootLayerSurfaceLinkReclaimAndNoDoubleBlend(t *testing.T) {
	kittyCaps := matrix.Capabilities{
		ColorProfile:  matrix.ProfileTrueColor,
		SyncOutput:    true,
		KittyGraphics: true,
		CellWidthPx:   8,
		CellHeightPx:  16,
		OSC8:          true,
		MouseSGR:      true,
	}

	t.Run("LinkReclaim", func(t *testing.T) {
		fb := matrix.NewFramebuffer(64, 64)
		fb.Clear(matrix.RGB(30, 80, 140))

		render := func(i int) matrix.Node {
			return matrix.Box(
				matrix.Props{Style: matrix.NewStyle().W(30).H(10)},
				matrix.Image(fb, matrix.GraphicsKitty, matrix.Props{Style: matrix.NewStyle().W(8).H(4)}),
				matrix.Portal(10,
					matrix.Box(
						matrix.Props{Style: matrix.NewStyle().Absolute().LeftOffset(12).TopOffset(1).W(10).H(1)},
						matrix.Text("LinkText", matrix.NewStyle().Link(fmt.Sprintf("https://example.com/%d", i))),
					),
				),
			)
		}

		h := matrixtest.Render(t, render(0), matrixtest.WithSize(30, 10), matrixtest.WithCapabilities(kittyCaps))
		for i := 1; i < 1100; i++ {
			h.Terminal().ResetOutput()
			h.ReRender(render(i))
		}
		if out := h.Terminal().Output(); !strings.Contains(out, "https://example.com/1099") {
			t.Fatalf("expected final frame output to emit latest OSC 8 link URL, got %q", out)
		}
	})

	t.Run("AbortedDamageFallbackNoDoubleBlend", func(t *testing.T) {
		fb := matrix.NewFramebuffer(64, 64)
		fb.Clear(matrix.RGB(30, 80, 140))

		backdropBG := matrix.RGBA(220, 60, 60, 128)
		initialBodyBG := matrix.RGB(25, 35, 55)
		finalBodyBG := matrix.RGB(20, 30, 50)

		render := func(bodyBG matrix.Color, openModal bool) matrix.Node {
			children := []matrix.Node{
				matrix.Box(matrix.Props{
					Style:  matrix.NewStyle().W(4).H(1),
					Cursor: matrix.Cursor{Active: true, X: 0, Y: 0, Shape: matrix.CursorBlock},
				}, matrix.Text("C")),
				matrix.Box(matrix.Props{
					Style: matrix.NewStyle().W(30).H(10).BGColor(bodyBG),
				}, matrix.Text("Body")),
				matrix.Portal(10,
					matrix.Image(fb, matrix.GraphicsKitty, matrix.Props{
						Style: matrix.NewStyle().Absolute().LeftOffset(20).TopOffset(0).W(8).H(4),
					}),
				),
			}
			if openModal {
				children = append(children, matrix.Portal(20,
					matrix.Box(matrix.Props{
						Style:  matrix.NewStyle().Absolute().LeftOffset(2).TopOffset(4).W(12).H(4).BGColor(backdropBG),
						Cursor: matrix.Cursor{Active: true, X: 1, Y: 1, Shape: matrix.CursorBlock},
					}, matrix.Text("Modal")),
				))
			}
			return matrix.Col(matrix.Props{
				Style: matrix.NewStyle().W(30).H(12).BGColor(finalBodyBG),
			}, children...)
		}

		// Frame 1: initial full paint populates buf.images with the Portal Kitty image.
		h := matrixtest.Render(t, render(initialBodyBG, false), matrixtest.WithSize(30, 12), matrixtest.WithCapabilities(kittyCaps))
		// Frame 2: >50% damage forces paintFull -> paintRootLayerSurface, caching root.layerBuf and lastCompositeBuf.
		h.ReRender(render(finalBodyBG, false))
		// Frame 3: opens translucent cursor-bearing Portal -> paintDamage mutates buf then aborts on cursor conflict.
		h.ReRender(render(finalBodyBG, true))

		ref := matrixtest.Render(t, render(finalBodyBG, true), matrixtest.WithSize(30, 12), matrixtest.WithCapabilities(kittyCaps))
		got, want := h.Screen(), ref.Screen()
		if got.Width != want.Width || got.Height != want.Height {
			t.Fatalf("buffer size mismatch: got %dx%d, want %dx%d", got.Width, got.Height, want.Width, want.Height)
		}
		for y := range want.Height {
			for x := range want.Width {
				if gc, wc := got.At(x, y), want.At(x, y); gc != wc {
					t.Fatalf("cell mismatch at (%d,%d): got %+v, want %+v", x, y, gc, wc)
				}
			}
		}
	})

	t.Run("TranslucentThemeBGNoGhostResidue", func(t *testing.T) {
		th := matrix.DefaultDarkTheme()
		th.BG = matrix.RGBA(20, 40, 80, 128)

		fb := matrix.NewFramebuffer(64, 64)
		fb.Clear(matrix.RGB(30, 80, 140))
		portalBG := matrix.RGB(240, 40, 40)

		render := func(portalX int, rootImage bool) matrix.Node {
			var children []matrix.Node
			if rootImage {
				children = append(children, matrix.Image(fb, matrix.GraphicsKitty, matrix.Props{
					Style: matrix.NewStyle().W(8).H(4),
				}))
			} else {
				children = append(children, matrix.Portal(5,
					matrix.Image(fb, matrix.GraphicsKitty, matrix.Props{
						Style: matrix.NewStyle().Absolute().LeftOffset(0).TopOffset(0).W(8).H(4),
					}),
				))
			}
			children = append(children, matrix.Portal(10,
				matrix.Box(matrix.Props{
					Style: matrix.NewStyle().Absolute().LeftOffset(portalX).TopOffset(1).W(10).H(6).BGColor(portalBG),
				}, matrix.Text("Popup")),
			))
			return matrix.Box(matrix.Props{
				Style: matrix.NewStyle().W(24).H(8),
			}, children...)
		}

		for _, tc := range []struct {
			name      string
			rootImage bool
		}{
			{name: "RootKittyImage", rootImage: true},
			{name: "PortalKittyImage", rootImage: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				h := matrixtest.Render(t, render(2, tc.rootImage), matrixtest.WithSize(24, 8), matrixtest.WithCapabilities(kittyCaps), matrixtest.WithRootOptions(matrix.WithTheme(th)))
				h.ReRender(render(12, tc.rootImage))
				h.ReRender(render(4, tc.rootImage))

				ref := matrixtest.Render(t, render(4, tc.rootImage), matrixtest.WithSize(24, 8), matrixtest.WithCapabilities(kittyCaps), matrixtest.WithRootOptions(matrix.WithTheme(th)))
				got, want := h.Screen(), ref.Screen()
				for _, pt := range [][2]int{{2, 5}, {15, 5}, {0, 7}} {
					if bg := got.At(pt[0], pt[1]).BG; bg != th.BG {
						t.Fatalf("cell (%d,%d) BG mismatch: got %+v, want translucent Theme.BG %+v", pt[0], pt[1], bg, th.BG)
					}
				}
				for y := range want.Height {
					for x := range want.Width {
						if gc, wc := got.At(x, y), want.At(x, y); gc != wc {
							t.Fatalf("cell mismatch at (%d,%d): got %+v, want %+v", x, y, gc, wc)
						}
					}
				}
			})
		}
	})
}

func TestMorphSurfaceBorderlessToggleUpdatesContentRect(t *testing.T) {
	ref := &matrix.Ref[*matrix.HostNode]{}
	render := func(borderless bool) matrix.Node {
		st := matrix.NewStyle().WPct(100).HPct(100).Raised(2)
		if borderless {
			st = st.Borderless()
		}
		return matrix.Box(matrix.Props{Ref: ref, Style: st}, matrix.Text("hi"))
	}

	h := matrixtest.Render(t, render(true), matrixtest.WithSize(10, 1))
	if ref.Current == nil {
		t.Fatal("expected mounted Box host node ref")
	}
	wantBorderless := matrix.Rect{X: 0, Y: 0, W: 10, H: 1}
	if got := ref.Current.ContentRect(); got != wantBorderless {
		t.Fatalf("initial borderless ContentRect = %+v, want %+v", got, wantBorderless)
	}

	h.ReRender(render(false))
	wantBordered := matrix.Rect{X: 1, Y: 0, W: 8, H: 1}
	if got := ref.Current.ContentRect(); got != wantBordered {
		t.Fatalf("after removing Borderless ContentRect = %+v, want %+v", got, wantBordered)
	}

	h.ReRender(render(true))
	if got := ref.Current.ContentRect(); got != wantBorderless {
		t.Fatalf("after restoring Borderless ContentRect = %+v, want %+v", got, wantBorderless)
	}
}

func TestDimensionClampAndMinMaxBounds(t *testing.T) {
	// Direct Dimension.Resolve checks including CSS min-wins precedence and unbounded sides.
	d := matrix.Clamp(matrix.Cells(20), matrix.Pct(50), matrix.Cells(40))
	if v, ok := d.Resolve(30); !ok || v != 20 {
		t.Fatalf("Clamp(20, 50%%, 40) at 30 = (%d, %v), want (20, true)", v, ok)
	}
	if v, ok := d.Resolve(60); !ok || v != 30 {
		t.Fatalf("Clamp(20, 50%%, 40) at 60 = (%d, %v), want (30, true)", v, ok)
	}
	if v, ok := d.Resolve(100); !ok || v != 40 {
		t.Fatalf("Clamp(20, 50%%, 40) at 100 = (%d, %v), want (40, true)", v, ok)
	}
	// When min > max, CSS clamp gives precedence to min.
	inv := matrix.Clamp(matrix.Cells(30), matrix.Pct(50), matrix.Cells(10))
	if v, ok := inv.Resolve(40); !ok || v != 30 {
		t.Fatalf("Clamp(30, 50%%, 10) at 40 = (%d, %v), want (30, true)", v, ok)
	}
	// One-sided clamp (max-only) caps percentages without imposing a floor.
	capOnly := matrix.Clamp(matrix.Auto(), matrix.Pct(100), matrix.Cells(24))
	if v, ok := capOnly.Resolve(16); !ok || v != 16 {
		t.Fatalf("Clamp(Auto, 100%%, 24) at 16 = (%d, %v), want (16, true)", v, ok)
	}
	if v, ok := capOnly.Resolve(40); !ok || v != 24 {
		t.Fatalf("Clamp(Auto, 100%%, 24) at 40 = (%d, %v), want (24, true)", v, ok)
	}
	// Style.Merge preserves explicit MinW(0) over an unset Auto() min-width.
	merged := matrix.NewStyle().MinW(10).Merge(matrix.NewStyle().MinW(0))
	if v, ok := merged.MinWidth.Resolve(100); !ok || v != 0 {
		t.Fatalf("Style.Merge MinW(0): MinWidth.Resolve(100) = (%d, %v), want (0, true)", v, ok)
	}

	// Layout-level test: WClamp, MinWPct, and MaxHPct resize smoothly without double-clamping.
	var clampedBox, pctBoundBox *matrix.HostNode
	view := matrix.Col(matrix.Props{Style: matrix.NewStyle().WPct(100).HPct(100).Align(matrix.AlignStart)},
		matrix.Box(matrix.Props{
			Ref:   func(n *matrix.HostNode) { clampedBox = n },
			Style: matrix.NewStyle().WClamp(matrix.Cells(20), matrix.Pct(50), matrix.Cells(40)).H(2),
		}, matrix.Text("Clamped")),
		matrix.Box(matrix.Props{
			Ref:   func(n *matrix.HostNode) { pctBoundBox = n },
			Style: matrix.NewStyle().WPct(100).MinWPct(25).MaxWPct(40).HPct(100).MaxHPct(50),
		}, matrix.Text("PctBounded")),
	)

	h := matrixtest.Render(t, view, matrixtest.WithSize(100, 20))
	if got := clampedBox.Bounds().W; got != 40 {
		t.Fatalf("WClamp(20, 50%%, 40) at width 100: got W=%d, want 40", got)
	}
	// MaxWPct(40) of 100 must resolve once to 40 (not double-clamped to 40% of 40 = 16).
	if got := pctBoundBox.Bounds(); got.W != 40 || got.H != 10 {
		t.Fatalf("MaxWPct(40)+MaxHPct(50) at 100x20: got %+v, want W=40 H=10", got)
	}

	h.Resize(60, 20)
	if got := clampedBox.Bounds().W; got != 30 {
		t.Fatalf("WClamp(20, 50%%, 40) at width 60: got W=%d, want 30", got)
	}
	if got := pctBoundBox.Bounds(); got.W != 24 || got.H != 10 {
		t.Fatalf("MaxWPct(40)+MaxHPct(50) at 60x20: got %+v, want W=24 H=10", got)
	}

	h.Resize(30, 20)
	if got := clampedBox.Bounds().W; got != 20 {
		t.Fatalf("WClamp(20, 50%%, 40) at width 30: got W=%d, want 20", got)
	}
}

func TestFlexShorthandStabilityAndMinWZeroOverride(t *testing.T) {
	// 1. Two Flex(1) sibling cards keep an exact 50/50 split when dynamic content expands/collapses.
	var leftRef, rightRef *matrix.HostNode
	renderCards := func(expanded bool) matrix.Node {
		var content matrix.Node = matrix.Text("Short")
		if expanded {
			content = matrix.Text("Much wider dynamic content that previously shifted the sibling card boundary")
		}
		return matrix.Row(matrix.Props{
			Style: matrix.NewStyle().WPct(100).HPct(100).GapAll(2),
		},
			matrix.Card(matrix.CardProps{
				Title: "Left",
				Style: matrix.NewStyle().Flex(1),
			}, matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { leftRef = n }}, matrix.Text("Body"))),
			matrix.Card(matrix.CardProps{
				Title: "Right",
				Style: matrix.NewStyle().Flex(1),
			}, matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { rightRef = n }}, content)),
		)
	}

	h := matrixtest.Render(t, renderCards(true), matrixtest.WithSize(102, 12))
	expLeftW, expRightW := leftRef.Bounds().W, rightRef.Bounds().W
	if expLeftW != expRightW {
		t.Fatalf("expected equal Flex(1) cards when expanded, got left=%d right=%d", expLeftW, expRightW)
	}

	h.ReRender(renderCards(false))
	colLeftW, colRightW := leftRef.Bounds().W, rightRef.Bounds().W
	if colLeftW != expLeftW || colRightW != expRightW {
		t.Fatalf("collapsing dynamic content shifted Flex(1) columns: expanded=(%d,%d) collapsed=(%d,%d)",
			expLeftW, expRightW, colLeftW, colRightW)
	}

	// 2. Explicit MinW(0) overrides CSS min-width: auto on unclipped flex items.
	var wideChild, peerChild *matrix.HostNode
	matrixtest.Render(t, matrix.Row(matrix.Props{
		Style: matrix.NewStyle().W(20).H(4),
	},
		matrix.Box(matrix.Props{
			Ref:   func(n *matrix.HostNode) { wideChild = n },
			Style: matrix.NewStyle().Flex(1).MinW(0),
		}, matrix.Text("SuperLongUnbreakableIdentifier", matrix.NewStyle().Truncate())),
		matrix.Box(matrix.Props{
			Ref:   func(n *matrix.HostNode) { peerChild = n },
			Style: matrix.NewStyle().Flex(1).MinW(0),
		}, matrix.Text("Peer")),
	), matrixtest.WithSize(20, 4))
	if wb, pb := wideChild.Bounds(), peerChild.Bounds(); wb.W != 10 || pb.W != 10 || pb.X != 10 {
		t.Fatalf("Flex(1).MinW(0) with wide unbreakable word: wide=%+v peer=%+v, want W=10 each", wb, pb)
	}

	// 3. Wrapped flex row with Flex(1) and clamped MinWidth stacks cleanly when narrow.
	var itemA, itemB *matrix.HostNode
	wrapView := matrix.Row(matrix.Props{
		Style: matrix.NewStyle().WPct(100).WrapItems().GapXY(2, 1),
	},
		matrix.Box(matrix.Props{
			Ref: func(n *matrix.HostNode) { itemA = n },
			Style: matrix.Style{
				FlexGrow:  1,
				FlexBasis: matrix.Cells(0),
				MinWidth:  matrix.Clamp(matrix.Cells(0), matrix.Cells(44), matrix.Pct(100)),
				Height:    matrix.Cells(3),
			},
		}, matrix.Text("A")),
		matrix.Box(matrix.Props{
			Ref: func(n *matrix.HostNode) { itemB = n },
			Style: matrix.Style{
				FlexGrow:  1,
				FlexBasis: matrix.Cells(0),
				MinWidth:  matrix.Clamp(matrix.Cells(0), matrix.Cells(44), matrix.Pct(100)),
				Height:    matrix.Cells(3),
			},
		}, matrix.Text("B")),
	)
	hw := matrixtest.Render(t, wrapView, matrixtest.WithSize(100, 12))
	if a, b := itemA.Bounds(), itemB.Bounds(); a.Y != b.Y || a.W != 49 || b.W != 49 {
		t.Fatalf("wrapped Flex row at 100: a=%+v b=%+v, want same row W=49", a, b)
	}
	hw.Resize(80, 12)
	if a, b := itemA.Bounds(), itemB.Bounds(); a.Y == b.Y || a.W != 80 || b.W != 80 {
		t.Fatalf("wrapped Flex row at 80: a=%+v b=%+v, want stacked full width 80", a, b)
	}
	hw.Resize(36, 12)
	if a, b := itemA.Bounds(), itemB.Bounds(); a.Y == b.Y || a.W != 36 || b.W != 36 {
		t.Fatalf("wrapped Flex row at 36 (below 44 min): a=%+v b=%+v, want stacked clamped W=36", a, b)
	}
}

func TestGridAutoFitAndAutoFillResponsiveLayout(t *testing.T) {
	// AutoFit with 4 items (min 12, 1fr, gap 2):
	// - width 80: fits 5 tracks, collapses the 5th empty track & gap -> 4 equal columns filling 80 (18,19? (80-6)/4 = 18.5 -> 19,19,18,18)
	// - width 40: fits 2 columns -> 2x2 grid (19 each)
	// - width 20: fits 1 column -> 1x4 vertical stack (20 each)
	// - width 8 (below 12): clamps single column to 8 (zero overflow)
	var cells [4]*matrix.HostNode
	autoFitView := matrix.Grid(matrix.Props{
		Style: matrix.NewStyle().WPct(100).
			Grid(matrix.AutoFit(matrix.MinMax(matrix.TrackCells(12), matrix.Fr(1)))).
			GapXY(2, 1),
	},
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { cells[0] = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("0")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { cells[1] = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("1")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { cells[2] = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("2")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { cells[3] = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("3")),
	)

	h := matrixtest.Render(t, autoFitView, matrixtest.WithSize(80, 20))
	if c0, c3 := cells[0].Bounds(), cells[3].Bounds(); c0.Y != c3.Y || c3.Right() != 80 {
		t.Fatalf("AutoFit at width 80: c0=%+v c3=%+v, want single row spanning full 80 (empty track collapsed)", c0, c3)
	}

	// Exact 3-column boundary: 12 + 2 + 12 + 2 + 12 = 40.
	h.Resize(40, 20)
	if c0, c2, c3 := cells[0].Bounds(), cells[2].Bounds(), cells[3].Bounds(); c0.Y != c2.Y || c3.Y == c0.Y || c0.W != 12 || c2.Right() != 40 {
		t.Fatalf("AutoFit at width 40: c0=%+v c2=%+v c3=%+v, want 3+1 grid with W=12", c0, c2, c3)
	}

	// Below 3-column boundary (38): cleanly collapses to a 2x2 grid with W=18 each.
	h.Resize(38, 20)
	if c0, c1, c2 := cells[0].Bounds(), cells[1].Bounds(), cells[2].Bounds(); c0.Y != c1.Y || c2.Y == c0.Y || c0.W != 18 || c1.W != 18 {
		t.Fatalf("AutoFit at width 38: c0=%+v c1=%+v c2=%+v, want 2x2 grid with W=18", c0, c1, c2)
	}

	h.Resize(20, 20)
	if c0, c1 := cells[0].Bounds(), cells[1].Bounds(); c0.Y == c1.Y || c0.W != 20 || c1.W != 20 {
		t.Fatalf("AutoFit at width 20: c0=%+v c1=%+v, want 1-col stack W=20", c0, c1)
	}

	h.Resize(8, 20)
	if c0 := cells[0].Bounds(); c0.W != 8 {
		t.Fatalf("AutoFit at width 8 (below track min 12): c0=%+v, want clamped W=8", c0)
	}

	// AutoFill preserves empty track slots so 2 items in a 4-track width occupy only the first 2 slots.
	var fill0, fill1 *matrix.HostNode
	matrixtest.Render(t, matrix.Grid(matrix.Props{
		Style: matrix.NewStyle().WPct(100).
			Grid(matrix.AutoFill(matrix.MinMax(matrix.TrackCells(20), matrix.Fr(1)))).
			GapXY(2, 0),
	},
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { fill0 = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("A")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { fill1 = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("B")),
	), matrixtest.WithSize(86, 6))
	// 4 tracks fit: (86+2)/(20+2) = 4, each gets (86 - 3*2)/4 = 20.
	if b0, b1 := fill0.Bounds(), fill1.Bounds(); b0.W != 20 || b1.X != 22 || b1.W != 20 {
		t.Fatalf("AutoFill 2 items in 86-wide container: b0=%+v b1=%+v, want 2 of 4 slots at W=20", b0, b1)
	}

	// AutoFit inside ScrollView measures wrapped height accurately so scrolling activates when narrow.
	var gridRef *matrix.HostNode
	scrollAutoFit := matrix.ScrollView(matrix.ScrollViewProps{Style: matrix.NewStyle().WPct(100).HPct(100)},
		matrix.Grid(matrix.Props{
			Ref: func(n *matrix.HostNode) { gridRef = n },
			Style: matrix.NewStyle().WPct(100).
				Grid(matrix.AutoFit(matrix.MinMax(matrix.TrackCells(30), matrix.Fr(1)))).
				GapXY(2, 1),
		},
			matrix.Box(matrix.Props{Style: matrix.NewStyle().H(8)}, matrix.Text("TopCard")),
			matrix.Box(matrix.Props{Style: matrix.NewStyle().H(8)}, matrix.Text("BottomCard")),
		),
	)
	hs := matrixtest.Render(t, scrollAutoFit, matrixtest.WithSize(70, 12))
	if gridRef.Bounds().H != 8 {
		t.Fatalf("AutoFit inside ScrollView at width 70: grid H=%d, want 8 (side-by-side)", gridRef.Bounds().H)
	}
	hs.Resize(50, 12)
	if gridRef.Bounds().H != 17 {
		t.Fatalf("AutoFit inside ScrollView at width 50: grid H=%d, want 17 (8 + 1 gap + 8 stacked)", gridRef.Bounds().H)
	}

	// Clamped MinHeight inside ScrollView fills medium viewports, scrolls on short ones, and caps on tall ones.
	var clampedGrid *matrix.HostNode
	scrollClamped := matrix.ScrollView(matrix.ScrollViewProps{Style: matrix.NewStyle().WPct(100).HPct(100)},
		matrix.Grid(matrix.Props{
			Ref: func(n *matrix.HostNode) { clampedGrid = n },
			Style: matrix.Style{
				Width:               matrix.Pct(100),
				MinHeight:           matrix.Clamp(matrix.Auto(), matrix.Pct(100), matrix.Cells(24)),
				Display:             matrix.DisplayGrid,
				GridTemplateColumns: []matrix.GridTrack{matrix.AutoFit(matrix.MinMax(matrix.TrackCells(30), matrix.Fr(1)))},
				ColGap:              2,
				RowGap:              1,
			},
		},
			matrix.Box(matrix.Props{Style: matrix.NewStyle().H(8)}, matrix.Text("A")),
			matrix.Box(matrix.Props{Style: matrix.NewStyle().H(8)}, matrix.Text("B")),
		),
	)
	hc := matrixtest.Render(t, scrollClamped, matrixtest.WithSize(70, 20))
	if got := clampedGrid.Bounds().H; got != 20 {
		t.Fatalf("clamped MinHeight grid at 70x20: H=%d, want 20", got)
	}
	hc.Resize(70, 40)
	if got := clampedGrid.Bounds().H; got != 24 {
		t.Fatalf("clamped MinHeight grid at 70x40: H=%d, want capped 24", got)
	}
	hc.Resize(50, 12)
	if got := clampedGrid.Bounds().H; got != 17 {
		t.Fatalf("clamped MinHeight grid stacked at 50x12: H=%d, want 17 (scrollable)", got)
	}

	// Mixed fixed sidebar + AutoFit main tracks collapse empty trailing auto-fit slots cleanly.
	var sideRef, mainRef *matrix.HostNode
	matrixtest.Render(t, matrix.Grid(matrix.Props{
		Style: matrix.NewStyle().WPct(100).
			Grid(matrix.TrackCells(20), matrix.AutoFit(matrix.MinMax(matrix.TrackCells(24), matrix.Fr(1)))).
			GapXY(2, 0),
	},
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { sideRef = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("Side")),
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { mainRef = n }, Style: matrix.NewStyle().H(2)}, matrix.Text("Main")),
	), matrixtest.WithSize(100, 6))
	if sb, mb := sideRef.Bounds(), mainRef.Bounds(); sb.W != 20 || mb.X != 22 || mb.W != 78 {
		t.Fatalf("fixed + AutoFit grid at width 100: side=%+v main=%+v, want side W=20 and main X=22/W=78", sb, mb)
	}
}

func TestTextAreaFlexExpansionHonorsRowsMinimum(t *testing.T) {
	var taWrap *matrix.HostNode
	val := "line 1\nline 2"
	view := matrix.Card(matrix.CardProps{
		Title: "Editor",
		Style: matrix.NewStyle().WPct(100).HPct(100),
	},
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { taWrap = n }, Style: matrix.NewStyle().Flex(1)},
			matrix.TextArea(matrix.TextAreaProps{
				ID:    "ta-flex",
				Value: &val,
				Rows:  4,
				Style: matrix.NewStyle().Flex(1),
			}),
		),
		matrix.Text("Footer", matrix.NewStyle().Fixed()),
	)

	h := matrixtest.Render(t, view, matrixtest.WithSize(60, 20))
	if got := taWrap.Bounds().H; got < 12 {
		t.Fatalf("expected Flex(1) TextArea inside 20-row Card to grow past Rows=4, got H=%d", got)
	}
	// When parent is auto-height, TextArea still preserves Rows as its minimum height (4 + 2 borders = 6).
	var autoCard *matrix.HostNode
	h.ReRender(matrix.Col(matrix.Props{Style: matrix.NewStyle().WPct(100).Align(matrix.AlignStart)},
		matrix.Box(matrix.Props{Ref: func(n *matrix.HostNode) { autoCard = n }, Style: matrix.NewStyle().W(40)},
			matrix.TextArea(matrix.TextAreaProps{
				ID:    "ta-auto-flex",
				Value: &val,
				Rows:  4,
				Style: matrix.NewStyle().Flex(1),
			}),
		),
	))
	if got := autoCard.Bounds().H; got != 6 {
		t.Fatalf("expected Flex(1) TextArea with Rows=4 in auto-height container to keep min height 6, got H=%d", got)
	}
}

func TestSharedFlexGridEdges(t *testing.T) {
	for _, weights := range [][]float64{{1, 2}, {1, 1, 1}, {1, 2, 5, 1, 2, 3}, {.25, .5, .25}, {.25, .25}} {
		flexRefs := make([]matrix.Ref[*matrix.HostNode], len(weights))
		gridRefs := make([]matrix.Ref[*matrix.HostNode], len(weights))
		var flex, grid []matrix.Node
		var tracks []matrix.GridTrack
		sumW := 0.0
		for i, w := range weights {
			sumW += w
			flex = append(flex, matrix.Box(matrix.Props{Ref: &flexRefs[i], Style: matrix.NewStyle().Flex(w)}))
			grid = append(grid, matrix.Box(matrix.Props{Ref: &gridRefs[i]}))
			tracks = append(tracks, matrix.Fr(w))
		}
		div := max(sumW, 1.0)
		st := matrix.NewStyle().WPct(100).H(1).PadXY(1, 0).GapAll(1)
		h := matrixtest.Render(t, matrix.VStack(
			matrix.Row(matrix.Props{Style: st}, flex...),
			matrix.Grid(matrix.Props{Style: st.Grid(tracks...)}, grid...),
		), matrixtest.WithSize(82, 2))
		for width := len(weights) + 1; width <= 240; width++ {
			h.Resize(width, 2)
			avail := max(0, width-2-(len(weights)-1))
			cumWeight := 0.0
			cursor := 1
			for i, w := range weights {
				f, g := flexRefs[i].Current.Bounds(), gridRefs[i].Current.Bounds()
				if f.X != g.X || f.W != g.W {
					t.Fatalf("width %d weights %v track %d: flex %+v != grid %+v", width, weights, i, f, g)
				}
				if f.X != cursor {
					t.Fatalf("width %d weights %v track %d: expected X=%d, got %d", width, weights, i, cursor, f.X)
				}
				cumWeight += w
				idealEdge := float64(avail) * cumWeight / div
				actualEdge := float64((f.X - 1 - i) + f.W)
				if math.Abs(actualEdge-idealEdge) > 0.5+1e-6 {
					t.Fatalf("width %d weights %v track %d: cumulative edge %.0f drifted >0.5 from ideal %.3f", width, weights, i, actualEdge, idealEdge)
				}
				cursor = f.X + f.W + 1
			}
		}
	}
}

func TestGridEdgesRespectFixedTracksMinimaAndPercentages(t *testing.T) {
	var cells [4]matrix.Ref[*matrix.HostNode]
	makeRow := func(tracks ...matrix.GridTrack) matrix.Node {
		children := make([]matrix.Node, len(tracks))
		for i := range tracks {
			children[i] = matrix.Box(matrix.Props{Ref: &cells[i]})
		}
		return matrix.Grid(matrix.Props{Style: matrix.NewStyle().WPct(100).H(1).Grid(tracks...)}, children...)
	}
	h := matrixtest.Render(t, makeRow(matrix.TrackCells(5), matrix.MinMax(matrix.TrackCells(8), matrix.Fr(1)), matrix.Fr(1), matrix.Fr(2)), matrixtest.WithSize(23, 1))
	check := func(want ...int) {
		t.Helper()
		for i, size := range want {
			if got := cells[i].Current.Bounds().W; got != size {
				t.Fatalf("track %d has width %d, want %d", i, got, size)
			}
		}
	}
	check(5, 8, 3, 7)
	h.ReRender(makeRow(matrix.TrackPct(25), matrix.TrackPct(25), matrix.TrackPct(50)))
	check(6, 6, 11)
}
