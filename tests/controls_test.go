package matrix_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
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
			h := matrixtest.Render(b, view(), matrixtest.WithSize(width, 12))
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
			th := m.BuildTheme(m.ThemeOpts{Mode: mode, RenderMode: m.RenderText})
			base := m.Hex("#34576b")
			card := m.Hex("#6a4299")
			h := matrixtest.Render(t, m.Col(m.Props{Style: m.NewStyle().BGColor(base)},
				m.Surface(m.SurfaceProps{Elevation: 2, Style: m.NewStyle().H(5).BGColor(card)},
					m.Surface(m.SurfaceProps{Glass: true, Style: m.NewStyle().H(3)}, m.Text("glass"))),
				m.HStack(m.Surface(m.SurfaceProps{Elevation: -2, Style: m.NewStyle().W(8).H(3)}),
					m.Surface(m.SurfaceProps{Style: m.NewStyle().W(8).H(3)}),
					m.Surface(m.SurfaceProps{Elevation: 2, Style: m.NewStyle().W(8).H(3)}))),
				matrixtest.WithSize(24, 8), matrixtest.WithRootOptions(m.WithTheme(th)))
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
			h := matrixtest.Render(t, m.Button(m.ButtonProps{Variant: m.ButtonSolid, Compact: true, Label: "Act", Role: role}),
				matrixtest.WithRootOptions(m.WithTheme(m.BuildTheme(m.ThemeOpts{Mode: mode}))), matrixtest.WithSize(11, 1))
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
	h := matrixtest.Render(t, view(), matrixtest.WithSize(25, 3))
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
	h := matrixtest.Render(t, m.RadioGroup(m.RadioGroupProps[int]{Horizontal: true, Options: []m.Choice[int]{{Label: "One", Value: 1}, {Label: "Two", Value: 2}, {Label: "Three", Value: 3}}}), matrixtest.WithSize(14, 3))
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
	h := matrixtest.Render(t, m.Select(m.SelectProps[int]{AutoFocus: true, Compact: true, Options: options, OnChange: func(i int) { selected = i }}), matrixtest.WithSize(24, 7))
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
	h := matrixtest.Render(t, m.CommandPalette(m.CommandPaletteProps{Open: true, Commands: commands}), matrixtest.WithSize(44, 15))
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
	sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = caps.CellWidthPx, caps.CellHeightPx
	h := matrixtest.Render(t, view(m.Hex("#382654")), matrixtest.WithSize(20, 2), matrixtest.WithCapabilities(caps))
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
	h := matrixtest.Render(t, m.Plot(m.PlotProps{Values: data, Fill: m.NeoWhite.Alpha(.18), Style: m.NewStyle().BGColor(bg)}), matrixtest.WithSize(25, 6))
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
		vt := matrixtest.NewVT(68, 20)
		stage := matrixtest.NewStage(t, vt)
		panel := m.View(func(c *m.Ctx) m.Node {
			v, set := m.UseState(c, .5)
			return m.Card(m.CardProps{Title: "Levels", Glass: true, Style: m.NewStyle().WPct(100).GapAll(1)},
				m.Slider(m.SliderProps{Max: 1, Value: &v, AutoFocus: true, OnChange: set, ShowValue: true}),
				m.Progress(m.ProgressProps{Value: v, Buffer: .7, ShowPercent: true}),
				m.Switch(m.SwitchProps{Label: "Power"}),
				m.Checkbox(m.CheckboxProps{Label: "Track"}),
				m.Button(m.ButtonProps{Label: "Apply", Variant: m.ButtonSolid}),
				m.HelpBar([]m.CommandItem{m.Command("quit", "Quit", nil, "q")}))
		})
		stage.Element = m.ThemeProvider(m.ThemeProviderProps{DefaultMode: mode, DisableMotion: true}, panel())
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
	h := matrixtest.Render(t, view, matrixtest.WithSize(54, 9))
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
	h := matrixtest.Render(t, view("a"), matrixtest.WithSize(10, 4), matrixtest.WithCapabilities(graphicsCaps(m.GraphicsKitty)))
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
	h := matrixtest.Render(t, view(false, false, false))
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

// inkColumns returns the first and last column of a screen row range holding a drawn glyph.
func inkColumns(b *m.Buffer) (first, last int) {
	first, last = -1, -1
	for y := range b.Height {
		for x := range b.Width {
			if r := b.At(x, y).Rune; r != 0 && r != ' ' {
				if first < 0 || x < first {
					first = x
				}
				last = max(last, x)
			}
		}
	}
	return first, last
}

func TestDisplayTextAlignment(t *testing.T) {
	const width = 40
	text := func(p m.DisplayTextProps) (first, last int) {
		p.Scale = 3
		p.Style = p.Style.W(width)
		h := matrixtest.Render(t, m.DisplayText("50", p), matrixtest.WithSize(width, 3),
			matrixtest.WithRootOptions(m.WithRenderMode(m.RenderText)))
		return inkColumns(h.Screen())
	}
	cFirst, cLast := text(m.DisplayTextProps{})
	if cFirst <= 0 || cLast >= width-1 || absInt(cFirst-(width-1-cLast)) > 1 {
		t.Fatalf("unset alignment is centered; ink spans %d..%d of %d", cFirst, cLast, width)
	}
	ink := cLast - cFirst
	for _, tc := range []struct {
		name        string
		props       m.DisplayTextProps
		first, last int
	}{
		{"left", m.DisplayTextProps{Align: m.TextLeft}, 0, ink},
		{"right", m.DisplayTextProps{Align: m.TextRight}, width - 1 - ink, width - 1},
		{"center", m.DisplayTextProps{Align: m.TextCenter}, cFirst, cLast},
		{"left from style", m.DisplayTextProps{Style: m.NewStyle().AlignText(m.TextLeft)}, 0, ink},
		{"right from style", m.DisplayTextProps{Style: m.NewStyle().AlignText(m.TextRight)}, width - 1 - ink, width - 1},
		{"prop over style", m.DisplayTextProps{Align: m.TextLeft, Style: m.NewStyle().AlignText(m.TextRight)}, 0, ink},
		// A glyph outside the block font falls back to plain text, which aligns the same way.
		{"fallback left", m.DisplayTextProps{Align: m.TextLeft}, 0, 1},
		{"fallback right", m.DisplayTextProps{Align: m.TextRight}, width - 2, width - 1},
	} {
		first, last := 0, 0
		if strings.HasPrefix(tc.name, "fallback") {
			p := tc.props
			p.Scale, p.Style = 3, m.NewStyle().W(width)
			h := matrixtest.Render(t, m.DisplayText("ok", p), matrixtest.WithSize(width, 3),
				matrixtest.WithRootOptions(m.WithRenderMode(m.RenderText)))
			first, last = inkColumns(h.Screen())
		} else {
			first, last = text(tc.props)
		}
		if first != tc.first || last != tc.last {
			t.Errorf("%s: ink spans %d..%d, want %d..%d", tc.name, first, last, tc.first, tc.last)
		}
	}

	// The pixel renderer places the same text the same way.
	pixels := func(align m.TextAlign) (first, last int) {
		h := matrixtest.Render(t, m.DisplayText("50", m.DisplayTextProps{Scale: 3, Align: align, Style: m.NewStyle().W(width)}),
			matrixtest.WithSize(width, 3), matrixtest.WithRootOptions(m.WithRenderMode(m.RenderText)))
		fb := h.Root().RenderFramebuffer(10, 20)
		bg := fb.Pix[:3]
		first, last = -1, -1
		for y := range fb.Height {
			for x := range fb.Width {
				if p := fb.Pix[(y*fb.Width+x)*4:]; p[0] != bg[0] || p[1] != bg[1] || p[2] != bg[2] {
					if first < 0 || x < first {
						first = x
					}
					last = max(last, x)
				}
			}
		}
		return first, last
	}
	lFirst, lLast := pixels(m.TextLeft)
	rFirst, rLast := pixels(m.TextRight)
	aFirst, aLast := pixels(m.TextAuto)
	// Glyph side bearings leave a few pixels of slack at either edge.
	if w := width * 10; lFirst > 8 || rLast < w-9 || lLast >= rFirst || absInt(aFirst-(w-1-aLast)) > 8 {
		t.Fatalf("pixel ink: left %d..%d, right %d..%d, unset %d..%d of %d", lFirst, lLast, rFirst, rLast, aFirst, aLast, w)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// An explicit left alignment overrides an inherited one when styles merge.
func TestExplicitLeftAlignmentOverrides(t *testing.T) {
	centered := m.NewStyle().AlignText(m.TextCenter)
	if got := centered.Merge(m.NewStyle().AlignText(m.TextLeft)).TextAlign; got != m.TextLeft {
		t.Fatalf("merged alignment = %v, want TextLeft", got)
	}
	if got := centered.Merge(m.NewStyle()).TextAlign; got != m.TextCenter {
		t.Fatalf("an unset alignment replaced the base one: %v", got)
	}
	h := matrixtest.Render(t, m.Text("hi", centered.Merge(m.NewStyle().AlignText(m.TextLeft)).W(10)), matrixtest.WithSize(10, 1))
	if first, _ := inkColumns(h.Screen()); first != 0 {
		t.Fatalf("left-aligned text starts at column %d", first)
	}
}

// locate returns the cell of the first rune of label on screen.
func locate(t *testing.T, h *matrixtest.Harness, label string) (x, y int) {
	t.Helper()
	for y, line := range strings.Split(h.PlainText(), "\n") {
		if i := strings.Index(line, label); i >= 0 {
			return len([]rune(line[:i])), y
		}
	}
	t.Fatalf("%q is not on screen:\n%s", label, h.PlainText())
	return 0, 0
}

// focusProbe reports what [m.UseFocus] hands a control.
func focusProbe(id string, seen map[string]m.FocusHandle) m.Node {
	return m.View(func(c *m.Ctx) m.Node {
		f := m.UseFocus(c, m.FocusOpts{ID: id})
		seen[id] = f
		return m.Box(m.Props{ID: f.ID, Focusable: true, Style: m.NewStyle().H(1),
			OnKeyDown: func(ev *m.KeyEvent) {
				if ev.Key == m.KeySpace {
					ev.StopPropagation()
				}
			}}, m.Text("probe-"+id))
	})()
}

// Focus is indicated unless a pointer press put it there, and comes back with the keyboard.
func TestFocusIndication(t *testing.T) {
	seen := map[string]m.FocusHandle{}
	h := matrixtest.Render(t, m.VStack(focusProbe("a", seen), focusProbe("b", seen), focusProbe("c", seen)), matrixtest.WithSize(20, 4))
	expect := func(when, id string, visible bool) {
		t.Helper()
		h.Flush()
		if got := h.Root().ActiveFocusID(); got != id {
			t.Fatalf("%s: focus on %q, want %q", when, got, id)
		}
		if f := seen[id]; !f.Focused || f.Visible != visible || h.Root().FocusVisible() != visible {
			t.Fatalf("%s: %q focused=%v visible=%v (root %v), want focused and visible=%v", when, id, f.Focused, f.Visible, h.Root().FocusVisible(), visible)
		}
		for other, f := range seen {
			if other != id && (f.Focused || f.Visible) {
				t.Fatalf("%s: %q still reports focus %+v", when, other, f)
			}
		}
	}
	// The control that takes focus at start shows it: Enter must not act on an unmarked one.
	expect("at start", "a", true)

	x, y := locate(t, h, "probe-b")
	h.Click(x, y)
	expect("after a click", "b", false)
	h.Press("q") // a key the control lets through belongs to the application
	expect("after an unrelated key", "b", false)
	h.Press("space") // a key the control acts on is keyboard use of it
	expect("after a key the control handled", "b", true)

	h.Click(x, y)
	expect("after clicking again", "b", false)
	h.Press("tab")
	expect("after Tab", "c", true)
	h.Click(x, y)
	h.Press("shift+tab")
	expect("after Shift+Tab", "a", true)

	h.Click(x, y)
	h.Root().SetFocus("c")
	expect("after SetFocus", "c", true)
	h.Click(x, y)
	h.Root().SetFocus("b")
	expect("after SetFocus on the clicked control", "b", true)
}

// Focus the runtime moves on its own keeps the state the user was in.
func TestFocusIndicationSurvivesAutomaticMoves(t *testing.T) {
	type state struct{ dialog, dropB bool }
	var set func(state)
	view := m.View(func(c *m.Ctx) m.Node {
		st, setState := m.UseState(c, state{})
		set = setState
		var b m.Node
		if !st.dropB {
			b = m.Button(m.ButtonProps{ID: "b", Label: "Beta", Compact: true})
		}
		return m.VStack(
			m.Button(m.ButtonProps{ID: "open", Label: "Open", Compact: true, OnClick: func() { setState(state{dialog: true}) }}),
			b,
			m.Button(m.ButtonProps{ID: "c", Label: "Gamma", Compact: true}),
			m.Dialog(m.DialogProps{Open: st.dialog, Title: "Confirm", HideClose: true},
				m.Button(m.ButtonProps{ID: "ok", Label: "Okay", Compact: true, AutoFocus: true, OnClick: func() { setState(state{}) }})),
		)
	})
	h := matrixtest.Render(t, view(), matrixtest.WithSize(40, 12))
	expect := func(when, id string, visible bool) {
		t.Helper()
		h.Flush()
		if got, vis := h.Root().ActiveFocusID(), h.Root().FocusVisible(); got != id || vis != visible {
			t.Fatalf("%s: focus on %q visible=%v, want %q visible=%v", when, got, vis, id, visible)
		}
	}
	click := func(label string) {
		t.Helper()
		x, y := locate(t, h, label)
		h.Click(x, y)
	}

	// With the mouse: the dialog's default button is marked, the opener is not when focus returns.
	click("Open")
	expect("dialog opened by a click", "ok", true)
	click("Okay")
	expect("dialog closed by a click", "open", false)

	// With the keyboard: focus returns marked.
	h.Press("enter")
	expect("dialog opened by Enter", "ok", true)
	h.Press("enter")
	expect("dialog closed by Enter", "open", true)

	// A focused control that unmounts passes focus on in the same state.
	passedOn := func(when string, visible bool) {
		t.Helper()
		h.Flush()
		if got, vis := h.Root().ActiveFocusID(), h.Root().FocusVisible(); got == "" || got == "b" || vis != visible {
			t.Fatalf("%s: focus on %q visible=%v, want another control with visible=%v", when, got, vis, visible)
		}
	}
	click("Beta")
	expect("clicked", "b", false)
	h.Root().FlushSync(func() { set(state{dropB: true}) })
	passedOn("clicked control removed", false)
	h.Root().FlushSync(func() { set(state{}) })
	h.Root().SetFocus("b")
	expect("focused by the application", "b", true)
	h.Root().FlushSync(func() { set(state{dropB: true}) })
	passedOn("marked control removed", true)
}

// Every control draws its focus indicator by the same rule: after a click it looks as it does
// without focus, under the keyboard it is marked. A text field shows where typing goes either way.
func TestControlsShareFocusIndication(t *testing.T) {
	th := m.BuildTheme(m.ThemeOpts{RenderMode: m.RenderText, DisableMotion: true})
	for _, tc := range []struct {
		name    string
		control m.Node
		label   string
		field   bool
	}{
		{"button", m.Button(m.ButtonProps{ID: "ctl", Label: "Target", Compact: true}), "Target", false},
		{"text button", m.Button(m.ButtonProps{ID: "ctl", Label: "Target", Variant: m.ButtonText}), "Target", false},
		{"icon button", m.HStack(m.Button(m.ButtonProps{ID: "ctl", VectorIcon: m.IconSearch}), m.Text("Target")), "Target", false},
		{"switch", m.Switch(m.SwitchProps{ID: "ctl", Label: "Target"}), "Target", false},
		{"checkbox", m.Checkbox(m.CheckboxProps{ID: "ctl", Label: "Target"}), "Target", false},
		{"radio", m.RadioGroup(m.RadioGroupProps[int]{ID: "ctl", Options: []m.Choice[int]{{Label: "Target", Value: 0}, {Label: "Second", Value: 1}}}), "Target", false},
		{"slider", m.Slider(m.SliderProps{ID: "ctl", Label: "Target", Max: 1, DefaultValue: .5}), "Target", false},
		{"input", m.Input(m.InputProps{ID: "ctl", DefaultValue: "Target"}), "Target", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := matrixtest.Render(t, m.VStack(
				m.Button(m.ButtonProps{ID: "other", Label: "Other", Compact: true}),
				m.Box(m.Props{Style: m.NewStyle().H(1)}),
				tc.control,
				m.Box(m.Props{Style: m.NewStyle().H(3)}, m.Text("rest")),
			).Style(m.NewStyle().PadAll(1)), matrixtest.WithSize(40, 12), matrixtest.WithRootOptions(m.WithTheme(th)))
			restX, restY := locate(t, h, "rest")
			snap := func() string {
				h.MoveMouse(restX+8, restY+1) // off every control, so hover does not count
				h.Advance(time.Second)        // let a press flash end
				var sb strings.Builder
				for y := range h.Screen().Height {
					for x := range h.Screen().Width {
						c := h.Screen().At(x, y)
						fmt.Fprintf(&sb, "%c%s%s%d|", c.Rune, c.FG.HexString(), c.BG.HexString(), c.Attrs)
					}
				}
				return sb.String()
			}
			x, y := locate(t, h, tc.label)
			if tc.name == "icon button" {
				x -= 3
			}
			h.Click(x, y)
			if got := h.Root().ActiveFocusID(); got != "ctl" || h.Root().FocusVisible() {
				t.Fatalf("after a click: focus on %q, visible=%v", got, h.Root().FocusVisible())
			}
			clicked := snap()
			h.Press("shift+tab")
			h.Press("tab")
			if got := h.Root().ActiveFocusID(); got != "ctl" || !h.Root().FocusVisible() {
				t.Fatalf("after Tab: focus on %q, visible=%v", got, h.Root().FocusVisible())
			}
			keyboard := snap()
			h.Root().Blur()
			h.Flush()
			unfocused := snap()
			if keyboard == unfocused {
				t.Fatal("keyboard focus is not marked")
			}
			if tc.field {
				if clicked == unfocused {
					t.Fatal("a clicked text field does not show it has focus")
				}
			} else if clicked != unfocused {
				t.Fatal("a click left a focus indicator behind")
			}
		})
	}
}
