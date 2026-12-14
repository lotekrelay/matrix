package matrix_test

import (
	"math"
	"testing"

	"github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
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
			Mode:       matrix.ModeDark,
			Light:      src,
			RenderMode: matrix.RenderText,
		})
		h := matrixtest.Render(t,
			matrix.Box(matrix.Props{
				Style: matrix.NewStyle().W(14).H(5).Raised(3).Rounded(matrix.RadiusLG),
			}, matrix.Text("Relief")),
			matrixtest.WithSize(20, 8),
			matrixtest.WithRootOptions(matrix.WithTheme(th)),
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
	sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = 10, 20
	term := matrixtest.NewTerminal(24, 10)
	term.SetCapabilities(kittyCaps)

	hKitty := matrixtest.Render(t,
		matrix.Box(matrix.Props{
			Style: matrix.NewStyle().W(16).H(5).Raised(3).ShadowHalo().Rounded(matrix.RadiusLG),
		}, matrix.Text("PixelMorph")),
		matrixtest.WithTerminal(term),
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
	hScoped := matrixtest.Render(t,
		matrix.Row(matrix.Props{Style: matrix.NewStyle().WPct(100).HPct(100)},
			matrix.Box(matrix.Props{Style: matrix.NewStyle().W(12).H(3).Raised(2)}, matrix.Text("DarkSide")),
			matrix.ThemeContext.Provider(light, memoIsland(struct{}{})),
		),
		matrixtest.WithSize(30, 6),
		matrixtest.WithRootOptions(matrix.WithTheme(dark)),
	)
	darkInteriorBG := hScoped.Screen().At(2, 1).BG
	lightInteriorBG := hScoped.Screen().At(14, 1).BG
	if lightInteriorBG.Luminance() <= darkInteriorBG.Luminance() {
		t.Fatalf("expected scoped light island BG (%v) brighter than dark root BG (%v)", lightInteriorBG, darkInteriorBG)
	}
}

func wcagContrast(a, b matrix.Color) float64 {
	la, lb := a.Luminance(), b.Luminance()
	return (max(la, lb) + .05) / (min(la, lb) + .05)
}

// A seed pinned for one mode must give a readable theme in the other.
func TestThemeSeedsFollowMode(t *testing.T) {
	seeds := []matrix.Color{
		matrix.Hex("#181C24"), matrix.Hex("#EEF2F8"),
		matrix.OKLCH(0.22, 0.045, 255), matrix.OKLCH(0.92, 0.025, 255),
		matrix.OKLCH(0.23, 0.048, 355), matrix.OKLCH(0.94, 0.024, 72),
		matrix.Hex("#000000"), matrix.Hex("#FFFFFF"),
	}
	for _, seed := range seeds {
		seedL, _, seedH, _ := seed.ToOKLCH()
		for _, mode := range []matrix.ThemeMode{matrix.ModeDark, matrix.ModeLight} {
			th := matrix.BuildTheme(matrix.ThemeOpts{Mode: mode, Background: seed})
			l, c, h, _ := th.BG.ToOKLCH()
			if dark := l < 0.6; dark != (mode == matrix.ModeDark) || th.Mode != mode {
				t.Errorf("%s in %s: background %s is on the wrong side", seed, mode, th.BG)
			}
			if got := wcagContrast(th.BG, th.FG); got < 7 {
				t.Errorf("%s in %s: text contrast %.2f on %s", seed, mode, got, th.BG.HexString())
			}
			if got := wcagContrast(th.BG, th.Primary); got < 3 {
				t.Errorf("%s in %s: primary contrast %.2f", seed, mode, got)
			}
			if c > 0.004 && math.Abs(h-seedH) > 0.5 {
				t.Errorf("%s in %s: hue moved from %.1f to %.1f", seed, mode, seedH, h)
			}
			if suits := (seedL < 0.6) == (mode == matrix.ModeDark); suits && th.BG.HexString() != seed.HexString() {
				t.Errorf("%s suits %s but became %s", seed.HexString(), mode, th.BG.HexString())
			}
			// Switching back gives the seed back.
			back := matrix.BuildTheme(matrix.ThemeOpts{Mode: mode.Toggle(), Background: th.BG})
			again := matrix.BuildTheme(matrix.ThemeOpts{Mode: mode, Background: back.BG})
			if again.BG.HexString() != th.BG.HexString() {
				t.Errorf("%s in %s: %s did not survive a round trip, got %s", seed, mode, th.BG.HexString(), again.BG.HexString())
			}
		}
	}

	for _, text := range []matrix.Color{matrix.Hex("#ECEFF4"), matrix.Hex("#1D222C")} {
		for _, mode := range []matrix.ThemeMode{matrix.ModeDark, matrix.ModeLight} {
			th := matrix.BuildTheme(matrix.ThemeOpts{Mode: mode, Text: text})
			if got := wcagContrast(th.BG, th.FG); got < 7 {
				t.Errorf("text %s in %s: contrast %.2f", text.HexString(), mode, got)
			}
			light := text.Luminance() > 0.5
			if light == (mode == matrix.ModeDark) && th.FG.HexString() != text.HexString() {
				t.Errorf("text %s suits %s but became %s", text.HexString(), mode, th.FG.HexString())
			}
		}
	}

	// A primary that shows is kept as given; one that would vanish into the background is not.
	brand := matrix.OKLCH(0.56, 0.2, 265)
	pastel := matrix.OKLCH(0.9, 0.06, 150)
	for _, mode := range []matrix.ThemeMode{matrix.ModeDark, matrix.ModeLight} {
		if th := matrix.BuildTheme(matrix.ThemeOpts{Mode: mode, Primary: brand}); th.Primary.HexString() != brand.HexString() {
			t.Errorf("legible primary changed in %s: %s", mode, th.Primary.HexString())
		}
		th := matrix.BuildTheme(matrix.ThemeOpts{Mode: mode, Primary: pastel})
		_, _, h, _ := th.Primary.ToOKLCH()
		if got := wcagContrast(th.BG, th.Primary); got < 3 || math.Abs(h-150) > 0.5 {
			t.Errorf("pastel primary in %s: contrast %.2f, hue %.1f", mode, got, h)
		}
		if mode == matrix.ModeDark && th.Primary.HexString() != pastel.HexString() {
			t.Errorf("pastel primary shows on dark and must be kept, got %s", th.Primary.HexString())
		}
	}
}

// ToggleMode on a provider whose Background and Text are pinned keeps the screen readable.
func TestToggleModeWithPinnedSeeds(t *testing.T) {
	for _, tc := range []struct {
		name  string
		props matrix.ThemeProviderProps
	}{
		{"dark background", matrix.ThemeProviderProps{Background: matrix.Hex("#181C24")}},
		{"light background", matrix.ThemeProviderProps{DefaultMode: matrix.ModeLight, Background: matrix.Hex("#EEF2F8")}},
		{"background and text", matrix.ThemeProviderProps{Background: matrix.Hex("#151820"), Text: matrix.Hex("#ECEFF4")}},
		{"text only", matrix.ThemeProviderProps{Text: matrix.Hex("#ECEFF4")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var toggle func()
			body := matrix.View(func(c *matrix.Ctx) matrix.Node {
				toggle = matrix.UseThemeControls(c).ToggleMode
				return matrix.VStack(matrix.Text("Readable"), matrix.Text("Muted", matrix.NewStyle().FGColor(matrix.UseTheme(c).FGSecondary)))
			})
			h := matrixtest.Render(t, matrix.ThemeProvider(tc.props, body()), matrixtest.WithSize(20, 4))
			check := func(when string) matrix.Cell {
				t.Helper()
				cell := h.Screen().At(0, 0)
				if cell.Rune != 'R' || wcagContrast(cell.FG, cell.BG) < 7 {
					t.Fatalf("%s: text %s on %s, contrast %.2f", when, cell.FG.HexString(), cell.BG.HexString(), wcagContrast(cell.FG, cell.BG))
				}
				if muted := h.Screen().At(0, 1); wcagContrast(muted.FG, muted.BG) < 4.5 {
					t.Fatalf("%s: secondary text %s on %s", when, muted.FG.HexString(), muted.BG.HexString())
				}
				return cell
			}
			first := check("initial")
			h.Root().FlushSync(toggle)
			flipped := check("after ToggleMode")
			if (first.BG.Luminance() < 0.2) == (flipped.BG.Luminance() < 0.2) {
				t.Fatalf("ToggleMode left the background on the same side: %s then %s", first.BG.HexString(), flipped.BG.HexString())
			}
			h.Root().FlushSync(toggle)
			if back := check("after toggling back"); back.BG != first.BG || back.FG != first.FG {
				t.Fatalf("toggling back gave %s on %s, started with %s on %s", back.FG.HexString(), back.BG.HexString(), first.FG.HexString(), first.BG.HexString())
			}
		})
	}
}
