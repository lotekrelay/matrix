package matrix_test

import (
	"fmt"
	"testing"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

// The 16 colors as VGA, xterm and the Linux console draw them. A terminal picks its own shades,
// so a pair has to read on all three.
var ansi16TestPalettes = [3][16][3]uint8{
	{{0, 0, 0}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0}, {0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
		{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255}},
	{{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0}, {0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
		{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255}},
	{{0, 0, 0}, {170, 0, 0}, {0, 170, 0}, {170, 85, 0}, {0, 0, 170}, {170, 0, 170}, {0, 170, 170}, {170, 170, 170},
		{85, 85, 85}, {255, 85, 85}, {85, 255, 85}, {255, 255, 85}, {85, 85, 255}, {255, 85, 255}, {85, 255, 255}, {255, 255, 255}},
}

// paletteContrast is the lowest contrast of palette entry f over entry b on any of the palettes.
func paletteContrast(f, b uint8) float64 {
	worst := 21.0
	for _, pal := range ansi16TestPalettes {
		worst = min(worst, wcagContrast(m.RGB(pal[f][0], pal[f][1], pal[f][2]), m.RGB(pal[b][0], pal[b][1], pal[b][2])))
	}
	return worst
}

func isGrey16(i uint8) bool { return i == 0 || i == 7 || i == 8 || i == 15 }

func isAreaRune(s string) bool {
	r := []rune(s)[0]
	return (r >= 0x2580 && r <= 0x259F) || (r >= 0x1FB00 && r <= 0x1FBFF) || (r >= 0xE0B0 && r <= 0xE0BF)
}

var ansi16Panel = m.View(func(c *m.Ctx) m.Node {
	th := m.UseTheme(c)
	name, setName := m.UseState(c, "Ada")
	on, setOn := m.UseState(c, false)
	row, setRow := m.UseState(c, 1)
	type svc struct{ Name, Region string }
	rows := []svc{{"edge", "us-west"}, {"checkout", "us-east"}, {"ledger", "eu-west"}}
	return m.VStack(
		m.HStack(
			m.Heading("Fleet"),
			m.Badge(m.BadgeProps{Label: "ok", Role: m.RoleSuccess, Filled: true}),
			m.Badge(m.BadgeProps{Label: "warn", Role: m.RoleWarning}),
			m.Badge(m.BadgeProps{Label: "down", Role: m.RoleDanger, Filled: true}),
			m.Text("secondary", m.NewStyle().FGColor(th.FGSecondary)),
			m.Text("primary", m.NewStyle().FGColor(th.Primary)),
			m.Text("success", m.NewStyle().FGColor(th.Success).Bold()),
			m.Text("warning", m.NewStyle().FGColor(th.Warning)),
			m.Text("error", m.NewStyle().FGColor(th.Error)),
		).Gap(1),
		m.Card(m.CardProps{Title: "Controls", Subtitle: "sixteen colors", Elevation: 2, Style: m.NewStyle().WPct(100).GapAll(1)},
			m.HStack(
				m.Button(m.ButtonProps{ID: "solid", Label: "Deploy", Variant: m.ButtonSolid, Compact: true}),
				m.Button(m.ButtonProps{ID: "raised", Label: "Raised", Variant: m.ButtonRaised, Compact: true, Role: m.RolePrimary}),
				m.Button(m.ButtonProps{ID: "flat", Label: "Flat", Variant: m.ButtonFlat, Compact: true}),
				m.Button(m.ButtonProps{ID: "filled", Label: "Filled", Variant: m.ButtonFilled, Compact: true}),
				m.Button(m.ButtonProps{ID: "off", Label: "Disabled", Compact: true, Disabled: true}),
			).Gap(1),
			m.Input(m.InputProps{ID: "name", Value: &name, OnChange: setName, Placeholder: "Name"}),
			m.Switch(m.SwitchProps{ID: "power", Label: "Power", Checked: &on, OnChange: setOn}),
			m.Progress(m.ProgressProps{Value: .4, ShowPercent: true}),
			m.Table(m.TableProps[svc]{
				ID: "table", Rows: rows, Selected: &row, OnSelect: func(i int, _ svc) { setRow(i) },
				Style: m.NewStyle().H(5),
				Columns: []m.TableColumn[svc]{
					{Title: "Service", Cell: func(s svc, _ bool) m.Node { return m.Text(s.Name) }},
					{Title: "Region", Cell: func(s svc, _ bool) m.Node { return m.Text(s.Region, m.NewStyle().FGColor(th.FGSecondary)) }},
				},
			}),
		),
	).Style(m.NewStyle().WPct(100).HPct(100).PadAll(1))
})

func ansi16Stage(t *testing.T, mode m.ThemeMode) *matrixtest.Stage {
	t.Helper()
	vt := matrixtest.NewVT(84, 22)
	stage := matrixtest.NewStage(t, vt, matrixtest.WithCapabilities(m.Capabilities{ColorProfile: m.ProfileANSI16, MouseSGR: true}))
	stage.Element = m.ThemeProvider(m.ThemeProviderProps{DefaultMode: mode, DisableMotion: true}, ansi16Panel())
	stage.Frame()
	return stage
}

// On a 16-color terminal, text that read clearly in full color must still read, whichever of
// the common palettes the terminal uses.
func TestANSI16KeepsTextReadable(t *testing.T) {
	for _, mode := range []m.ThemeMode{m.ModeDark, m.ModeLight} {
		t.Run(mode.String(), func(t *testing.T) {
			stage := ansi16Stage(t, mode)
			check := func(when string) {
				t.Helper()
				screen, text := stage.Harness.Screen(), 0
				for y := range screen.Height {
					for x := range screen.Width {
						src, got := screen.At(x, y), stage.VT.At(x, y)
						if got.Str == "" || got.Str == " " || isAreaRune(got.Str) || got.FG.Kind != 2 || got.BG.Kind != 2 {
							continue
						}
						text++
						was, now := wcagContrast(src.FG, src.BG), paletteContrast(got.FG.Idx, got.BG.Idx)
						where := fmt.Sprintf("%s: %q at (%d,%d), %s on %s (%.1f) sent as %d on %d (%.1f)",
							when, got.Str, x, y, src.FG.HexString(), src.BG.HexString(), was, got.FG.Idx, got.BG.Idx, now)
						if was >= 4.5 && now < 2 {
							t.Errorf("unreadable: %s", where)
						}
						if was >= 7 && isGrey16(got.FG.Idx) && isGrey16(got.BG.Idx) && now < 3.9 {
							t.Errorf("body text lost its contrast: %s", where)
						}
						// Terminals that draw bold in bright colors show entries 0-7 as 8-15.
						if got.Attrs&m.AttrBold != 0 && got.FG.Idx < 8 && was >= 4.5 && paletteContrast(got.FG.Idx|8, got.BG.Idx) < 3 {
							t.Errorf("bold would brighten it into the background: %s", where)
						}
					}
				}
				if text < 150 {
					t.Fatalf("%s: only %d text cells reached the terminal in palette colors", when, text)
				}
			}
			check("first frame")
			for _, key := range []string{"tab", "tab", "enter", "tab", "tab", "tab", "x", "tab", "space", "tab", "down"} {
				stage.Harness.Press(key)
				stage.Sync()
				check("after " + key)
			}
		})
	}
}

// What a frame leaves on screen must not depend on the frames before it: an update draws the
// same palette entries a full repaint would.
func TestANSI16IncrementalMatchesFullRepaint(t *testing.T) {
	look := func(c matrixtest.VTCell) [3]any {
		switch c.Str {
		case " ", "":
			return [3]any{c.BG, c.BG, ""}
		case "▀":
			return [3]any{c.FG, c.BG, ""}
		case "▄":
			return [3]any{c.BG, c.FG, ""}
		}
		return [3]any{c.FG, c.BG, fmt.Sprint(c.Str, c.Attrs)}
	}
	for _, mode := range []m.ThemeMode{m.ModeDark, m.ModeLight} {
		stage := ansi16Stage(t, mode)
		for _, key := range []string{"tab", "tab", "enter", "tab", "tab", "tab", "x", "y", "tab", "space", "tab", "down", "down", "shift+tab", "space"} {
			stage.Harness.Press(key)
			stage.Sync()
			fresh := matrixtest.NewVT(stage.VT.W, stage.VT.H)
			stage.Harness.Terminal().ResetOutput()
			stage.Harness.Resize(stage.VT.W, stage.VT.H)
			fresh.Feed(stage.Harness.Terminal().TakeOutput())
			for i := range fresh.Cells {
				if a, b := look(stage.VT.Cells[i]), look(fresh.Cells[i]); a != b {
					t.Fatalf("%s after %s: cell (%d,%d) shows %v, a full repaint draws %v", mode, key, i%fresh.W, i/fresh.W, a, b)
				}
			}
			// The repaint went to the fresh screen only; carry on from it.
			*stage.VT = *fresh
		}
	}
}

func TestANSI16Mapping(t *testing.T) {
	entry := func(c m.Color) uint8 { return c.Downgrade(m.ProfileANSI16).Index }
	for _, mode := range []m.ThemeMode{m.ModeDark, m.ModeLight} {
		th := m.BuildTheme(m.ThemeOpts{Mode: mode})
		page, ink := uint8(0), uint8(15)
		if mode == m.ModeLight {
			page, ink = 15, 0
		}
		if got := entry(th.BG); got != page {
			t.Errorf("%s background maps to %d, want %d", mode, got, page)
		}
		if got := entry(th.FG); mode == m.ModeDark && got != ink {
			t.Errorf("%s text maps to %d, want %d", mode, got, ink)
		}
		// An accent keeps its hue, in its dim or bright entry.
		for _, tc := range []struct {
			name string
			c    m.Color
			hues []uint8
		}{
			{"success", th.Success, []uint8{2}},
			{"warning", th.Warning, []uint8{3}},
			{"error", th.Error, []uint8{1}},
			{"primary", th.Primary, []uint8{4, 6}},
			{"secondary", th.Secondary, []uint8{5}},
		} {
			got := entry(tc.c)
			ok := false
			for _, h := range tc.hues {
				ok = ok || got&7 == h
			}
			if !ok || isGrey16(got) {
				t.Errorf("%s %s (%s) maps to %d, want hue %v", mode, tc.name, tc.c.HexString(), got, tc.hues)
			}
		}
	}
	// Greys and tinted greys stay grey, however dark: a navy page is black, not blue.
	for hex, want := range map[string]uint8{
		"#000000": 0, "#181C24": 0, "#0b1b2f": 0, "#282828": 0, "#0a1030": 0,
		"#747477": 8, "#4e4e50": 8, "#b8b9be": 7, "#d5dae1": 7, "#eef2f8": 15, "#ffffff": 15,
	} {
		if got := entry(m.Hex(hex)); got != want {
			t.Errorf("%s maps to %d, want %d", hex, got, want)
		}
	}
	// A color keeps its hue where the old RGB distance lost it.
	for hex, want := range map[string]uint8{"#69d062": 2, "#344570": 4, "#c04050": 1, "#0134ff": 4, "#008000": 2} {
		if got := entry(m.Hex(hex)); got&7 != want {
			t.Errorf("%s maps to %d, want hue %d", hex, got, want)
		}
	}
	// An explicit palette color is sent as given.
	if got := m.ANSI16(3).Downgrade(m.ProfileANSI16); got != m.ANSI16(3) {
		t.Errorf("ANSI16(3) became %v", got)
	}
}

// A color must map to the same entry as a surface's background and as the block glyphs that
// draw its edge, or the edge would show as a seam. Text over the same pair may differ.
func TestANSI16SurfaceEdgesMatchTheirFill(t *testing.T) {
	ink, fill := m.Hex("#414141"), m.Hex("#d5dae1")
	stage := matrixtest.NewStage(t, matrixtest.NewVT(6, 1), matrixtest.WithCapabilities(m.Capabilities{ColorProfile: m.ProfileANSI16}))
	stage.Element = m.HStack(
		m.Text("▀", m.NewStyle().FGColor(ink).BGColor(fill)),
		m.Text("█", m.NewStyle().FGColor(ink).BGColor(fill)),
		m.Text(" ", m.NewStyle().BGColor(ink)),
		m.Text("x", m.NewStyle().FGColor(ink).BGColor(fill)),
	)
	stage.Frame()
	edge, block, solid, text := stage.VT.At(0, 0), stage.VT.At(1, 0), stage.VT.At(2, 0), stage.VT.At(3, 0)
	top := edge.FG
	if edge.Str == "▄" {
		top = edge.BG
	}
	if top != solid.BG || block.FG != solid.BG {
		t.Fatalf("edge %+v and block %+v do not match the fill %+v", top, block.FG, solid.BG)
	}
	if text.FG == solid.BG || paletteContrast(text.FG.Idx, text.BG.Idx) < 4.5 {
		t.Fatalf("text over the same pair was sent as %d on %d", text.FG.Idx, text.BG.Idx)
	}
}

// Bridging across an unchanged space that shows its foreground (underlined, reversed, or
// struck through) must keep its text-mapped 16-color palette entry instead of inheriting
// the preceding area glyph's foreground.
func TestANSI16BridgeUnderlinedAndReversedSpacesMatchFullRepaint(t *testing.T) {
	base := m.NewStyle().FGColor(m.Hex("#414141")).BGColor(m.Hex("#d5dae1"))
	caps := m.Capabilities{ColorProfile: m.ProfileANSI16}
	cases := []struct {
		name  string
		style m.Style
	}{
		{"underline", base.Underline()},
		{"reverse", base.Reverse()},
		{"strikethrough", base.Strikethrough()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stage := matrixtest.NewStage(t, matrixtest.NewVT(6, 1), matrixtest.WithCapabilities(caps))
			stage.Element = m.Text("▀ a", tc.style)
			stage.Frame()
			stage.Element = m.Text("█ b", tc.style)
			stage.Frame()

			fresh := matrixtest.NewStage(t, matrixtest.NewVT(6, 1), matrixtest.WithCapabilities(caps))
			fresh.Element = m.Text("█ b", tc.style)
			fresh.Frame()

			got, want := stage.VT.At(1, 0), fresh.VT.At(1, 0)
			if want.FG.Kind != 2 || want.FG.Idx != 0 {
				t.Fatalf("full repaint space at (1,0) has fg %+v, want palette index 0", want.FG)
			}
			if stage.VT.At(0, 0).FG == want.FG {
				t.Fatalf("preceding block at (0,0) has same fg %+v as text space; test precondition failed", stage.VT.At(0, 0).FG)
			}
			if got != want {
				t.Fatalf("incremental space at (1,0) = %+v, want full repaint %+v", got, want)
			}
		})
	}
}
