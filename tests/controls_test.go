package matrix_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/tests/utils"
)

func BenchmarkRangeControls(b *testing.B) {
	for _, width := range []int{80, 240} {
		b.Run(fmt.Sprint(width), func(b *testing.B) {
			view := m.View(func(c *m.Ctx) m.Node {
				value, set := m.UseState(c, 0.5)
				return m.Card(m.CardProps{Title: "Range", Style: m.NewStyle().WPct(100)},
					m.Slider(m.SliderProps{Value: &value, Max: 1, Step: .01, AutoFocus: true, OnChange: set}),
					m.Progress(m.ProgressProps{Value: value, ShowPercent: true}))
			})
			h := utils.Render(b, view(), utils.WithSize(width, 12))
			keys := [2]m.Key{m.KeyRight, m.KeyLeft}
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				h.PressKey(keys[i%2])
				h.Terminal().ResetOutput()
				i++
			}
		})
	}
}

func TestSurfaceComposition(t *testing.T) {
	for _, mode := range []m.ThemeMode{m.ModeDark, m.ModeLight} {
		t.Run(mode.String(), func(t *testing.T) {
			th := m.BuildTheme(m.ThemeOpts{Mode: mode, Render: m.RenderText})
			base := m.Hex("#34576b")
			card := m.Hex("#6a4299")
			h := utils.Render(t, m.Col(m.Props{Style: m.NewStyle().BGColor(base)},
				m.Surface(m.SurfaceProps{Elevation: 2, Style: m.NewStyle().H(5).BGColor(card)},
					m.Surface(m.SurfaceProps{Glass: true, Style: m.NewStyle().H(3)}, m.Text("glass"))),
				m.HStack(m.Surface(m.SurfaceProps{Elevation: -2, Style: m.NewStyle().W(8).H(3)}),
					m.Surface(m.SurfaceProps{Style: m.NewStyle().W(8).H(3)}),
					m.Surface(m.SurfaceProps{Elevation: 2, Style: m.NewStyle().W(8).H(3)}))),
				utils.WithSize(24, 8), utils.WithRootOptions(m.WithTheme(th)))
			b := h.Screen()
			if b.At(3, 0).BG.HexString() != base.HexString() || b.At(3, 1).BG.HexString() != card.HexString() {
				t.Fatal("surface edges must retain their local backdrop")
			}
			if got, want := b.At(3, 2).BG.HexString(), th.GlassBG.BlendOver(card).HexString(); got != want {
				t.Fatalf("glass over card = %s, want %s", got, want)
			}
			inset, flat, raised := b.At(2, 6).BG.Luminance(), b.At(10, 6).BG.Luminance(), b.At(18, 6).BG.Luminance()
			if !(inset < flat && flat < raised) {
				t.Fatalf("no elevation separation: %v %v %v", inset, flat, raised)
			}
		})
	}
}

func TestSemanticButtonInk(t *testing.T) {
	for _, mode := range []m.ThemeMode{m.ModeLight, m.ModeDark} {
		for role := m.RoleDefault; role <= m.RoleDanger; role++ {
			h := utils.Render(t, m.Button(m.ButtonProps{Variant: m.ButtonSolid, Compact: true, Label: "Act", Role: role}),
				utils.WithRootOptions(m.WithTheme(m.BuildTheme(m.ThemeOpts{Mode: mode}))), utils.WithSize(11, 1))
			for _, state := range []string{"idle", "hover", "press"} {
				switch state {
				case "hover":
					h.MoveMouse(5, 0)
				case "press":
					h.Click(5, 0)
				}
				cell := h.Screen().At(5, 0)
				a, b := cell.FG.Luminance(), cell.BG.Luminance()
				if cell.Rune != 'c' || (max(a, b)+.05)/(min(a, b)+.05) < 4.5 {
					t.Fatalf("%s %s %s: illegible solid button %+v", mode, role, state, cell)
				}
			}
		}
	}
}

func TestRangeLayoutAndEvents(t *testing.T) {
	var last float64
	view := m.View(func(c *m.Ctx) m.Node {
		v, set := m.UseState(c, 0.5)
		return m.VStack(
			m.Slider(m.SliderProps{Label: "Load", Max: 1, Step: .3, Ticks: 4, Value: &v, AutoFocus: true, OnChange: func(next float64) { last = next; set(next) }}),
			m.Progress(m.ProgressProps{Value: v, ShowPercent: true}))
	})
	h := utils.Render(t, view(), utils.WithSize(25, 3))
	h.ExpectText("50%")
	h.Click(24, 0)
	if last != 1 {
		t.Fatalf("right edge = %v", last)
	}
	h.ExpectText("100%")
	h.Press("home")
	h.ExpectText("0%")
	h.Resize(50, 8)
	h.Dispatch(m.MouseEvent{X: 5, Y: 0, Action: m.MousePress, Button: m.MouseLeft})
	h.Dispatch(m.MouseEvent{X: 49, Y: 1, Action: m.MouseDrag, Button: m.MouseLeft})
	h.Dispatch(m.MouseEvent{X: 49, Y: 1, Action: m.MouseRelease, Button: m.MouseLeft})
	h.ExpectText("100%")
	h.Press("left")
	h.ExpectText("90%")
	if stats := h.Root().LastFrameStats(); stats.LayoutVisited != 0 || !stats.IncrementalPaint {
		t.Fatalf("range edit triggered layout: %+v", stats)
	}
}

func TestNarrowControls(t *testing.T) {
	h := utils.Render(t, m.RadioGroup(m.RadioGroupProps[int]{Horizontal: true, Options: []m.Choice[int]{{Label: "One", Value: 1}, {Label: "Two", Value: 2}, {Label: "Three", Value: 3}}}), utils.WithSize(14, 3))
	for _, label := range []string{"One", "Two", "Three"} {
		h.ExpectText(label)
	}
	h.ReRender(m.VStack(m.Input(m.InputProps{ID: "field", DefaultValue: "abcdefghij"}), m.Button(m.ButtonProps{ID: "next", Compact: true, Label: "Next"})))
	h.Root().SetFocus("next")
	h.Flush()
	before := h.PlainText()
	h.Press("shift+tab")
	if h.Root().ActiveFocusID() != "field" || !h.Contains("abcdefghij") {
		t.Fatalf("input shifted on focus\n%s\n%s", before, h.PlainText())
	}
	h.Resize(6, 3)
	h.ExpectText("hij")
	h.Resize(14, 3)
	h.ExpectText("abcdefghij")
}

func TestSelectWindow(t *testing.T) {
	options := make([]m.Choice[int], 1000)
	for i := range options {
		options[i] = m.Choice[int]{Value: i, Label: fmt.Sprintf("Entry %03d", i), Disabled: i%2 == 1}
	}
	var selected int
	h := utils.Render(t, m.Select(m.SelectProps[int]{AutoFocus: true, Compact: true, Options: options, OnChange: func(i int) { selected = i }}), utils.WithSize(24, 7))
	h.Press("enter")
	h.Press("end")
	h.ExpectText("Entry 998")
	h.Resize(22, 5)
	h.Press("up")
	h.ExpectText("Entry 996")
	h.Press("enter")
	if selected != 996 || h.Contains("Entry 998") {
		t.Fatal(h.PlainText())
	}
	h.Press("enter")
	h.Press("home")
	h.Press("down")
	h.Press("enter")
	if selected != 2 {
		t.Fatalf("committed %d after disabled row", selected)
	}
}

func TestCompactPalette(t *testing.T) {
	selected := -1
	commands := make([]m.CommandItem, 18)
	for i := range commands {
		commands[i] = m.Command(fmt.Sprint(i), fmt.Sprintf("Action %02d", i), func() { selected = i })
		commands[i].Disabled = i%2 == 0
	}
	h := utils.Render(t, m.CommandPalette(m.CommandPaletteProps{Open: true, Commands: commands}), utils.WithSize(44, 15))
	for range 8 {
		h.Press("down")
	}
	h.ExpectText("Action 17")
	for y, line := range strings.Split(h.PlainText(), "\n") {
		if x := strings.Index(line, "Action"); x >= 0 {
			if y == 0 || y >= 14 || h.Screen().At(x, y).BG == h.Screen().At(0, y).BG {
				t.Fatalf("result outside palette\n%s", h.PlainText())
			}
		}
	}
	h.Press("enter")
	if selected != 17 {
		t.Fatalf("activated %d", selected)
	}
}

func TestNativeControlBackdrop(t *testing.T) {
	caps := graphicsCaps(m.GraphicsKitty)
	view := func(bg m.Color) m.Node {
		return m.Box(m.Props{Style: m.NewStyle().W(20).H(1).BGColor(bg)}, m.Progress(m.ProgressProps{Value: .5}))
	}
	sim := utils.NewKittySim(utils.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = caps.CellWidthPx, caps.CellHeightPx
	h := utils.Render(t, view(m.Hex("#382654")), utils.WithSize(20, 2), utils.WithCapabilities(caps))
	for _, hex := range []string{"#382654", "#beddfa"} {
		h.ReRender(view(m.Hex(hex)))
		sim.Consume(t, "progress", h.Terminal().TakeOutput())
		ps := sim.Placements()
		if len(ps) != 1 {
			t.Fatalf("expected one progress track, got %d", len(ps))
		}
		if bg := ps[0].Pixels().Pixel(0, 0).HexString(); bg != hex {
			t.Fatalf("track backdrop %s, want %s", bg, hex)
		}
	}
}

func TestPlotStrokeAndGaps(t *testing.T) {
	bg := m.Hex("#171717")
	data := []float64{-math.MaxFloat64, 0, math.NaN(), 0, math.MaxFloat64}
	h := utils.Render(t, m.Plot(m.PlotProps{Values: data, Fill: m.NeoWhite.Alpha(.18), Style: m.NewStyle().BGColor(bg)}), utils.WithSize(25, 6))
	stroke, fill := false, false
	for y := range 6 {
		if cell := h.Screen().At(12, y); cell.Rune != ' ' || cell.BG.HexString() != bg.HexString() {
			t.Fatalf("painted through missing sample: %+v", cell)
		}
		for x := range 25 {
			cell := h.Screen().At(x, y)
			if cell.Rune >= 0x2801 && cell.Rune <= 0x28ff {
				stroke = true
			}
			if cell.Rune == ' ' && cell.BG.HexString() != bg.HexString() {
				fill = true
			}
		}
	}
	if !stroke || !fill {
		t.Fatal(h.PlainText())
	}
	h.Click(24, 0)
	if h.Screen().At(24, 0).Rune != '●' {
		t.Fatalf("cursor did not mark last sample\n%s", h.PlainText())
	}
}

func TestIncrementalControlsVT(t *testing.T) {
	for _, mode := range []m.ThemeMode{m.ModeLight, m.ModeDark} {
		vt := utils.NewVT(68, 20)
		stage := utils.NewStage(t, vt)
		panel := m.View(func(c *m.Ctx) m.Node {
			v, set := m.UseState(c, .5)
			return m.Card(m.CardProps{Title: "Levels", Glass: true, Style: m.NewStyle().WPct(100).GapAll(1)},
				m.Slider(m.SliderProps{Max: 1, Value: &v, AutoFocus: true, OnChange: set, ShowValue: true}),
				m.Progress(m.ProgressProps{Value: v, Buffer: .7, ShowPercent: true}),
				m.Switch(m.SwitchProps{Label: "Power"}),
				m.Checkbox(m.CheckboxProps{Label: "Track"}),
				m.Button(m.ButtonProps{Label: "Apply", Variant: m.ButtonSolid}),
				m.HelpBar([]m.KeyBinding{m.NewBinding("q").WithHelp("q", "Quit")}))
		})
		stage.Element = m.ThemeProvider(m.ThemeProviderProps{InitialMode: mode, DisableMotion: true}, panel())
		stage.Frame()
		for _, key := range []string{"right", "left", "end", "home", "tab", "space", "tab", "space", "tab", "enter"} {
			stage.Harness.Press(key)
			stage.Sync()
			if diff := stage.Mismatch(0); diff != "" {
				t.Fatalf("%s after %s: %s", mode, key, diff)
			}
		}
	}
}

func TestTabNavigation(t *testing.T) {
	view := m.Tabs(m.TabsProps{ID: "nav", KeepMounted: true, Items: []m.TabItem{
		{ID: "one", Label: "First", Badge: "3", Content: m.Text("Panel One")},
		{ID: "two", Label: "Second", Disabled: true, Content: m.Text("Panel Two")},
		{ID: "three", Label: "Third", Content: m.Text("Panel Three")},
	}})
	h := utils.Render(t, view, utils.WithSize(54, 9))
	h.Root().SetFocus("nav-tab-one")
	h.Flush()
	h.ExpectText("Panel One")
	column := func() int {
		h.ExpectText("Third")
		prefix, _, _ := strings.Cut(strings.Split(h.PlainText(), "\n")[1], "Third")
		return m.StringWidth(prefix)
	}
	pos := column()
	h.Press("right")
	h.ExpectText("Panel Three")
	if h.Root().ActiveFocusID() != "nav-tab-three" || pos != column() {
		t.Fatalf("tab moved or failed to receive focus\n%s", h.PlainText())
	}
	h.Press("home")
	h.ExpectText("Panel One")
}

func TestStyledRowBoundsAndRepaint(t *testing.T) {
	bg := m.Hex("#337799")
	view := func(glyph string) m.Node {
		return m.Box(m.Props{Style: m.NewStyle().PadXY(2, 1)},
			m.RichText(m.Props{Style: m.NewStyle().WPct(100).H(1).NoWrapText().Bold()},
				m.S(strings.Repeat(glyph, 3)),
				m.S(strings.Repeat(glyph, 12), m.NewStyle().BGColor(bg))))
	}
	h := utils.Render(t, view("a"), utils.WithSize(10, 4), utils.WithCapabilities(graphicsCaps(m.GraphicsKitty)))
	h.ExpectText("  aaaaaa  ")
	h.ReRender(view("b"))
	h.ExpectText("  bbbbbb  ")
	if cell := h.Screen().At(7, 1); cell.BG != bg || !cell.Attrs.Has(m.AttrBold) {
		t.Fatalf("lost span background or inherited bold at right edge: %+v", cell)
	}
	h.Resize(15, 4)
	if got := strings.Count(h.PlainText(), "b"); got != 11 {
		t.Fatalf("expected 11 painted cells after resize, got %d", got)
	}
}

func TestRestoreModalFocus(t *testing.T) {
	view := func(outer, inner, remove bool) m.Node {
		var opener m.Node
		if !remove {
			opener = m.Button(m.ButtonProps{ID: "opener", Label: "Open"})
		}
		return m.VStack(
			m.Button(m.ButtonProps{ID: "first", Label: "First"}),
			opener,
			m.Dialog(m.DialogProps{Open: outer, Title: "Outer"}, m.Button(m.ButtonProps{ID: "outer", Label: "Next", AutoFocus: true})),
			m.Dialog(m.DialogProps{Open: inner, Title: "Inner"}, m.Button(m.ButtonProps{ID: "inner", Label: "Finish", AutoFocus: true})),
		)
	}
	h := utils.Render(t, view(false, false, false))
	h.Press("tab")
	check := func(want string) {
		t.Helper()
		if got := h.Root().ActiveFocusID(); got != want {
			t.Fatalf("focus = %q, want %q", got, want)
		}
	}
	check("opener")
	h.ReRender(view(true, false, false))
	check("outer")
	h.ReRender(view(true, true, false))
	check("inner")
	h.ReRender(view(true, false, false))
	check("outer")
	h.ReRender(view(false, false, false))
	check("opener")
	h.ReRender(view(true, false, false))
	h.ReRender(view(false, true, false))
	h.ReRender(view(false, false, false))
	check("opener")
	h.ReRender(view(true, false, false))
	h.ReRender(view(false, false, true))
	check("first")
}
