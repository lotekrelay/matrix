package matrix_test

import (
	"math"
	"testing"

	"github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/tests/utils"
)

func TestOKLCHPerceptualColorMath(t *testing.T) {
	// Round-trip sRGB -> OKLCH -> sRGB accuracy.
	orig := matrix.FromSRGB(0.22, 0.54, 0.88, 1.0)
	r, g, b, a := orig.ToSRGB()
	if math.Abs(r-0.22) > 1e-3 || math.Abs(g-0.54) > 1e-3 || math.Abs(b-0.88) > 1e-3 || a != 1.0 {
		t.Fatalf("OKLCH round-trip mismatch: got (%.4f, %.4f, %.4f, %.2f)", r, g, b, a)
	}

	// Out-of-gamut high-chroma OKLCH preserves exact L/C/H coordinates prior to sRGB clipping.
	vivid := matrix.OKLCH(0.50, 0.302, 264.206)
	l, c, h, _ := vivid.ToOKLCH()
	if math.Abs(l-0.50) > 1e-9 || math.Abs(c-0.302) > 1e-9 || math.Abs(h-264.206) > 1e-9 {
		t.Fatalf("expected exact OKLCH preservation, got (%.6f, %.6f, %.6f)", l, c, h)
	}
	if vivid.InGamut() {
		t.Fatalf("expected vivid NeoBlue seed to report out-of-sRGB-gamut before Mix")
	}

	// Unclamped premultiplied sRGB Mix matches CSS color-mix(in srgb, ...).
	mixed := matrix.Mix(matrix.NeoGrey, matrix.NeoWhite, 0.25)
	if mixed.Luminance() <= matrix.NeoGrey.Luminance() {
		t.Fatalf("expected Mix toward white to raise luminance")
	}

	// LerpOKLCH shortest-arc hue wrap across 350 -> 10 degrees passes through 0 degrees.
	mid := matrix.LerpOKLCH(matrix.OKLCH(0.6, 0.15, 350), matrix.OKLCH(0.6, 0.15, 10), 0.5)
	_, _, midH, _ := mid.ToOKLCH()
	if midH > 1e-4 && math.Abs(midH-360) > 1e-4 {
		t.Fatalf("expected shortest-arc hue at 0 deg, got %.4f", midH)
	}

	// Porter-Duff BlendOver alpha compositing.
	overlay := matrix.OKLCHA(0.95, 0.01, 90, 0.5)
	comp := overlay.BlendOver(matrix.NeoBlack)
	if !comp.IsOpaque() || comp.Luminance() <= 0.1 {
		t.Fatalf("expected opaque composited color with positive luminance, got %+v", comp)
	}
}

func TestBuildThemeDirectionalLightingAndScopedIslands(t *testing.T) {
	dark := matrix.DefaultDarkTheme()
	light := matrix.DefaultLightTheme()
	if dark.Mode != matrix.ModeDark || light.Mode != matrix.ModeLight {
		t.Fatalf("unexpected theme polarities: dark=%v light=%v", dark.Mode, light.Mode)
	}
	if dark.BG.Luminance() >= light.BG.Luminance() {
		t.Fatalf("expected dark BG luminance < light BG luminance")
	}
	if dark.ShadowLight.Luminance() <= dark.ShadowDark.Luminance() {
		t.Fatalf("expected ShadowLight luminance > ShadowDark luminance")
	}

	// Verify 4-corner directional lighting rotates lit vs dark edges across TopLeft vs BottomRight
	// in curved directional OKLCH text mode.
	renderCard := func(src matrix.LightSource) *matrix.Buffer {
		th := matrix.BuildTheme(matrix.ThemeOpts{
			Mode:   matrix.ModeDark,
			Light:  src,
			Render: matrix.RenderText,
		})
		h := utils.Render(t,
			matrix.Box(matrix.Props{
				Style: matrix.NewStyle().W(14).H(5).Raised(3).Rounded(matrix.RadiusLG),
			}, matrix.Text("Relief")),
			utils.WithSize(20, 8),
			utils.WithRootOptions(matrix.WithTheme(th)),
		)
		return h.Screen()
	}

	tlScreen := renderCard(matrix.LightTopLeft)
	brScreen := renderCard(matrix.LightBottomRight)
	tlTopEdge := tlScreen.At(5, 0).FG
	brTopEdge := brScreen.At(5, 0).FG
	if tlTopEdge == brTopEdge {
		t.Fatalf("expected TopLeft vs BottomRight light source to invert top bevel color, both were %v", tlTopEdge)
	}
	if tlTopEdge.Luminance() <= brTopEdge.Luminance() {
		t.Fatalf("expected TopLeft lit top edge to be brighter than BottomRight top edge")
	}

	// Verify Native Pixel (Kitty) morphonic surface emits 4 non-overlapping perimeter strips
	// while keeping interior text crisp in terminal cells!
	kittyCaps := matrix.Capabilities{
		ColorProfile:  matrix.ProfileTrueColor,
		SyncOutput:    true,
		KittyGraphics: true,
		CellWidthPx:   10,
		CellHeightPx:  20,
		OSC8:          true,
		MouseSGR:      true,
	}
	sim := utils.NewKittySim(utils.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = 10, 20
	term := utils.NewTerminal(24, 10)
	term.SetCapabilities(kittyCaps)

	hKitty := utils.Render(t,
		matrix.Box(matrix.Props{
			Style: matrix.NewStyle().W(16).H(5).Raised(3).ShadowHalo().Rounded(matrix.RadiusLG),
		}, matrix.Text("PixelMorph")),
		utils.WithTerminal(term),
	)
	hKitty.ExpectText("PixelMorph")
	sim.Feed(term.TakeOutput())
	if err := sim.Err(); err != nil {
		t.Fatalf("KittySim rejected morphonic perimeter strips: %v", err)
	}
	if sim.Stats.Puts != 4 {
		t.Fatalf("expected 4 non-overlapping morphonic perimeter Kitty placements, got %d", sim.Stats.Puts)
	}

	// Scoped ThemeContext island inside a Memo boundary applies the light theme to nested surfaces!
	memoIsland := matrix.Memo(func(_ *matrix.Ctx, _ struct{}) matrix.Node {
		return matrix.Box(matrix.Props{
			Style: matrix.NewStyle().W(12).H(3).Raised(2),
		}, matrix.Text("LightIsland"))
	})
	hScoped := utils.Render(t,
		matrix.Row(matrix.Props{Style: matrix.NewStyle().WPct(100).HPct(100)},
			matrix.Box(matrix.Props{Style: matrix.NewStyle().W(12).H(3).Raised(2)}, matrix.Text("DarkSide")),
			matrix.ThemeContext.Provider(light, memoIsland(struct{}{})),
		),
		utils.WithSize(30, 6),
		utils.WithRootOptions(matrix.WithTheme(dark)),
	)
	darkInteriorBG := hScoped.Screen().At(2, 1).BG
	lightInteriorBG := hScoped.Screen().At(14, 1).BG
	if lightInteriorBG.Luminance() <= darkInteriorBG.Luminance() {
		t.Fatalf("expected scoped light island BG (%v) brighter than dark root BG (%v)", lightInteriorBG, darkInteriorBG)
	}
}
