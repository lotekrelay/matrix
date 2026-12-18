package matrix_test

import (
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestComposition(t *testing.T) {
	hits := 0
	render := m.View(func(c *m.Ctx) m.Node {
		cmd := m.Command("sync", "Sync", func() { hits++ }, "s", "f5")
		m.UseCommands(c, cmd)
		return m.VStack(m.HStack(m.Heading("A"), m.Text("B")).Gap(2), cmd.Button(m.ButtonProps{Variant: m.ButtonSolid}),
			m.Responsive(m.NewStyle().WPct(50).H(2), func(r m.Rect) m.Node {
				if r.W < 20 {
					return m.Text("compact")
				}
				return m.Text("wide")
			}))
	})
	h := matrixtest.Render(t, render(), matrixtest.WithSize(36, 10))
	h.ExpectText("A  B")
	h.ExpectText("compact")
	h.Press("s")
	h.Click(2, 2)
	if hits != 2 {
		t.Fatalf("command fired %d times\n%s", hits, h.PlainText())
	}
	h.Resize(48, 10)
	h.ExpectText("wide")
}

func TestAnchoredPanel(t *testing.T) {
	closed := 0
	el := m.Popover(m.PopoverProps{Open: true, Width: 10, Height: 3, Content: m.Text("panel"), Style: m.NewStyle().Absolute().LeftOffset(17).TopOffset(7).W(3).H(1), OnClose: func() { closed++ }}, m.Text("go"))
	h := matrixtest.Render(t, m.Box(m.Props{Style: m.NewStyle().HPct(100).WPct(100)}, el), matrixtest.WithSize(20, 8))
	h.ExpectText("panel")
	if !strings.Contains(strings.Split(h.PlainText(), "\n")[5], "panel") {
		t.Fatal(h.PlainText())
	}
	h.Click(11, 5)
	if closed != 0 {
		t.Fatal("inside click closed popover")
	}
	h.Click(0, 0)
	h.Press("esc")
	if closed != 2 {
		t.Fatalf("dismissals %d", closed)
	}
}

func TestKeyedMotion(t *testing.T) {
	item := func(s string) m.Node {
		return m.Motion(m.MotionProps{Style: m.NewStyle().W(10).H(1)}, m.Text(s)).Key(s)
	}
	h := matrixtest.Render(t, m.HStack(item("x"), item("y")), matrixtest.WithSize(30, 5))
	h.ExpectText("x         y")
	h.ReRender(m.HStack(item("y"), item("x")))
	h.ExpectText("x         y")
	h.Advance(2 * time.Second)
	h.ExpectText("y         x")
}

func TestDelegatedClicks(t *testing.T) {
	selected := -1
	pick := func(i int, _ string) { selected = i }
	data := []string{"a", "b", "c", "d", "e", "f", "g"}
	h := matrixtest.Render(t, m.VirtualList(m.VirtualListProps[string]{Items: data, ItemHeight: 2, OnSelect: pick}), matrixtest.WithSize(20, 6))
	h.Wheel(1, 1, m.MouseWheelDown)
	h.Click(1, 3)
	if selected != 4 {
		t.Fatalf("list selected %d\n%s", selected, h.PlainText())
	}
	h.ReRender(m.Table(m.TableProps[string]{Rows: data, Columns: []m.TableColumn[string]{{Title: "Name", Cell: func(s string, _ bool) m.Node { return m.Text(s, m.NewStyle().Truncate()) }}}, OnSelect: pick}))
	h.Click(3, 4)
	if selected != 1 {
		t.Fatalf("table selected %d\n%s", selected, h.PlainText())
	}
}

func TestVariableRows(t *testing.T) {
	render := func(items ...string) m.Node {
		return m.VirtualViewport(m.VirtualViewportProps[string]{Items: items, ItemKey: func(s string) string { return s }, ItemHeight: func(s string) int { return len(s) }, AutoFocus: true,
			Group:      func(s string) string { return "Group " + s },
			RenderItem: func(s string, i int) m.Node { return m.Text(strings.Join(strings.Split(s, ""), "\n")) }})
	}
	h := matrixtest.Render(t, render("abc", "de", "fgh"), matrixtest.WithSize(18, 4))
	h.ExpectText("Group abc")
	h.Press("down")
	visible := h.PlainText()
	if !strings.HasPrefix(strings.Split(visible, "\n")[1], "b") {
		t.Fatal(visible)
	}
	h.ReRender(render("wx", "abc", "de", "fgh"))
	if h.PlainText()[:15] != visible[:15] || !strings.HasPrefix(strings.Split(h.PlainText(), "\n")[1], "b") {
		t.Fatal(h.PlainText())
	}
	h.Press("end")
	h.ExpectText("Group fgh")
	h.ReRender(render())
	if h.Contains("Group") {
		t.Fatal(h.PlainText())
	}
}

func TestStream(t *testing.T) {
	var copied string
	render := func(lines string) m.Node {
		return m.Stream(m.StreamProps{Lines: strings.Fields(lines), AutoFocus: true, OnCopy: func(s string) { copied = s }})
	}
	h := matrixtest.Render(t, render("a b c d e f g"), matrixtest.WithSize(14, 3))
	h.ExpectText("g")
	h.Wheel(0, 1, m.MouseWheelUp)
	h.ReRender(render("a b c d e f g h"))
	h.ExpectText("b")
	h.Click(1, 0)
	h.PressKey(m.KeyDown, m.ModShift)
	h.Press("y")
	if copied != "b\nc" {
		t.Fatalf("copied %q\n%s", copied, h.PlainText())
	}
	h.Press("end")
	h.ReRender(render("a b c d e f g h i"))
	h.ExpectText("i")
}

func TestWorkspace(t *testing.T) {
	var ratios map[string]float64
	render := func(saved map[string]float64) m.Node {
		return m.Dock(m.DockProps{Ratios: saved, OnChange: func(r map[string]float64) { ratios = r }},
			m.SplitPane(m.SplitPaneProps{ID: "split"},
				m.Inspector(m.InspectorProps{AutoFocus: true, Value: map[string]any{"a": []int{23, 42}, "b": true}}),
				m.Text("side")))
	}
	h := matrixtest.Render(t, render(nil), matrixtest.WithSize(41, 4))
	h.Press("down")
	h.Press("right")
	h.Press("end")
	h.ExpectText("true")
	h.ExpectText("42")
	h.Root().SetFocus("split")
	h.Flush()
	h.Press("right")
	if ratios["split"] != .55 {
		t.Fatalf("%v\n%s", ratios, h.PlainText())
	}
	h.ReRender(m.Text("empty"))
	h.ReRender(render(ratios))
	if strings.Index(strings.Split(h.PlainText(), "\n")[0], "│") < 22 {
		t.Fatal(h.PlainText())
	}
}

func TestGraphicsControls(t *testing.T) {
	for _, mode := range []m.GraphicsMode{m.GraphicsHalfBlock, m.GraphicsASCII, m.GraphicsSixel, m.GraphicsKitty} {
		t.Run(mode.String(), func(t *testing.T) {
			var sampled time.Duration
			var index int
			h := matrixtest.Render(t, m.VStack(
				m.Plot(m.PlotProps{AutoFocus: true, Values: []float64{4, 3, 4, 10, 2}, OnChange: func(i int) { index = i }, Style: m.NewStyle().H(4)}),
				m.Shader(m.ShaderProps{Style: m.NewStyle().H(2), Interval: 40 * time.Millisecond, Sample: func(x, y float64, elapsed time.Duration) m.Color {
					sampled = elapsed
					return m.RGB(uint8(x*200), uint8(y*200), 99)
				}})),
				matrixtest.WithSize(21, 6), matrixtest.WithCapabilities(graphicsCaps(mode)))
			h.Press("right")
			if index != 1 {
				t.Fatalf("keyboard cursor %d", index)
			}
			h.Click(15, 2)
			if index != 3 {
				t.Fatalf("pointer cursor %d", index)
			}
			h.Advance(100 * time.Millisecond)
			if sampled < 40*time.Millisecond {
				t.Fatalf("shader time %s", sampled)
			}
		})
	}
}

func TestControlOwnership(t *testing.T) {
	for _, controlled := range []bool{true, false} {
		var change string
		props := m.InputProps{AutoFocus: true, DefaultValue: "initial", OnChange: func(next string) { change = next }}
		if controlled {
			props.Value = new("initial")
		}
		h := matrixtest.Render(t, m.Input(props))
		h.Type("!")
		if h.Contains("initial!") == controlled || change != "initial!" {
			t.Fatalf("controlled %v received %q\n%s", controlled, change, h.PlainText())
		}
	}
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{Rows: 3, AutoFocus: true, DefaultValue: "first\n2\n3\n4\n5\nlast"}))
	h.Wheel(2, 2, m.MouseWheelUp)
	h.ExpectText("first")
	h.Press("left")
	h.ExpectText("last")
}

func TestParentCanRejectEditsAtZero(t *testing.T) {
	name, checked := "", false
	var proposed string
	var toggles []bool
	view := func() m.Node {
		return m.VStack(
			m.Input(m.InputProps{AutoFocus: true, Value: &name, DefaultValue: "fallback", Placeholder: "Empty",
				OnChange: func(next string) { proposed = next }}),
			m.Checkbox(m.CheckboxProps{Checked: &checked, DefaultChecked: true,
				OnChange: func(next bool) { toggles = append(toggles, next) }}),
		)
	}
	h := matrixtest.Render(t, view())
	h.Type("a")
	h.ExpectText("Empty")
	if proposed != "a" {
		t.Fatalf("input proposed %q", proposed)
	}
	h.Press("tab")
	h.Press("space")
	h.Press("space")
	if len(toggles) != 2 || !toggles[0] || !toggles[1] {
		t.Fatalf("checkbox proposals after rejected edits: %v", toggles)
	}
}

func TestTabStateFollowsID(t *testing.T) {
	panel := m.Component(func(c *m.Ctx, id string) m.Node {
		original, _ := m.UseState(c, id)
		return m.Text("Panel " + original)
	})
	tab := func(id string) m.TabItem { return m.TabItem{ID: id, Label: id, Content: panel(id)} }
	show := func(id string, items ...m.TabItem) m.Node {
		return m.Tabs(m.TabsProps{KeepMounted: true, ActiveID: &id, Items: items})
	}
	h := matrixtest.Render(t, show("A", tab("A"), tab("B")))
	h.ExpectText("Panel A")
	h.ReRender(show("A", tab("B"), tab("A")))
	h.ExpectText("Panel A")
	h.ReRender(show("B", tab("B"), tab("A")))
	h.ExpectText("Panel B")
}

func TestTableReplacesComparator(t *testing.T) {
	render := func(dir int) m.Node {
		return m.Table(m.TableProps[int]{Rows: []int{2, 1}, Columns: []m.TableColumn[int]{{Title: "Rank", Compare: func(a, b int) int { return dir * (a - b) }, Cell: func(n int, _ bool) m.Node { return m.Text([]string{"", "one", "two"}[n], m.NewStyle().Truncate()) }}}})
	}
	h := matrixtest.Render(t, render(1), matrixtest.WithSize(20, 9))
	h.Click(4, 1)
	check := func(expected string) {
		t.Helper()
		if !strings.Contains(strings.Split(h.PlainText(), "\n")[3], expected) {
			t.Fatal(h.PlainText())
		}
	}
	check("one")
	h.ReRender(render(-1))
	check("two")
}

func TestInputDefaultAndIdentity(t *testing.T) {
	input := func(value string) m.Node {
		return m.Input(m.InputProps{DefaultValue: value, AutoFocus: true}).Key(value)
	}
	h := matrixtest.Render(t, input("old"))
	h.Type("!")
	h.ExpectText("old!")
	h.ReRender(m.Input(m.InputProps{DefaultValue: "changed", AutoFocus: true}).Key("old"))
	h.ExpectText("old!")
	h.ReRender(input("new"))
	h.ExpectText("new")
	h.ReRender(input("old"))
	h.ExpectText("old")
	if h.Contains("old!") {
		t.Fatal("restored stale local edits")
	}
}

func TestReducedMotion(t *testing.T) {
	var samples int
	view := m.Component(func(c *m.Ctx, target int) m.Node {
		v := m.UseSpring(c, float64(target))
		return m.VStack(m.Textf("value %.0f", v), m.Shader(m.ShaderProps{Style: m.NewStyle().H(1), Interval: time.Millisecond, Sample: func(x, y float64, _ time.Duration) m.Color { samples++; return m.RGB(30, 60, 90) }}))
	})
	show := func(value int) m.Node { return m.ThemeProvider(m.ThemeProviderProps{DisableMotion: true}, view(value)) }
	h := matrixtest.Render(t, show(5))
	h.ReRender(show(99))
	h.ExpectText("value 99")
	before := samples
	h.Advance(time.Second)
	if samples != before {
		t.Fatal("disabled shader continued sampling")
	}
}

func TestFocusRepairRejectsNonFocusableAndDisabledTargets(t *testing.T) {
	var setEnabled func(bool)
	view := m.View(func(c *m.Ctx) m.Node {
		enabled, set := m.UseState(c, true)
		setEnabled = set
		return m.VStack(
			m.Box(m.Props{ID: "a", Focusable: enabled, AutoFocus: true, Style: m.NewStyle().H(1)}, m.Text("A")),
			m.Box(m.Props{ID: "b", Focusable: true, Style: m.NewStyle().H(1)}, m.Text("B")),
		)
	})
	h := matrixtest.Render(t, view(), matrixtest.WithSize(20, 6))
	if got := h.Root().ActiveFocusID(); got != "a" {
		t.Fatalf("initial focus = %q, want a", got)
	}
	h.Root().FlushSync(func() { setEnabled(false) })
	if got := h.Root().ActiveFocusID(); got != "b" {
		t.Fatalf("after Focusable=false, focus = %q, want b", got)
	}

	hDis := matrixtest.Render(t, m.VStack(
		m.Button(m.ButtonProps{ID: "dis", Label: "Disabled", Disabled: true, Compact: true}),
		m.Button(m.ButtonProps{ID: "ok", Label: "OK", Compact: true}),
	), matrixtest.WithSize(20, 6))
	hDis.Root().SetFocus("dis")
	hDis.Flush()
	if got := hDis.Root().ActiveFocusID(); got != "ok" {
		t.Fatalf("SetFocus on disabled Button = %q, want ok", got)
	}

	hProg := matrixtest.Render(t, m.VStack(
		m.Button(m.ButtonProps{ID: "ok", Label: "OK", Compact: true}),
		m.Box(m.Props{ID: "prog", Focusable: true, TabIndex: -1, Style: m.NewStyle().H(1)}, m.Text("Prog")),
	), matrixtest.WithSize(20, 6))
	hProg.Root().SetFocus("prog")
	hProg.Flush()
	if got := hProg.Root().ActiveFocusID(); got != "prog" {
		t.Fatalf("SetFocus on programmatic target = %q, want prog", got)
	}
}

func TestFocusUnregisterModalCloseDoesNotLeakBackgroundFocusEvents(t *testing.T) {
	var bgFocus, bgBlur int
	view := func(open, showDlg2 bool) m.Node {
		var dlg2 m.Node
		if showDlg2 {
			dlg2 = m.Button(m.ButtonProps{ID: "dlg-2", Label: "Second", AutoFocus: true, Compact: true})
		}
		return m.VStack(
			m.Box(m.Props{
				OnFocusCapture: func(*m.FocusEvent) { bgFocus++ },
				OnBlurCapture:  func(*m.FocusEvent) { bgBlur++ },
			}, m.Button(m.ButtonProps{ID: "bg-1", Label: "Background", Compact: true})),
			m.Button(m.ButtonProps{ID: "opener", Label: "Open", Compact: true}),
			m.Dialog(m.DialogProps{Open: open, Title: "Modal", HideClose: true},
				m.VStack(
					m.Button(m.ButtonProps{ID: "dlg-1", Label: "First", Compact: true}),
					dlg2,
				),
			),
		)
	}

	h := matrixtest.Render(t, view(false, true), matrixtest.WithSize(40, 12))
	h.Root().SetFocus("opener")
	h.Flush()
	if got := h.Root().ActiveFocusID(); got != "opener" {
		t.Fatalf("pre-open focus = %q, want opener", got)
	}
	if bgFocus == 0 || bgBlur == 0 {
		t.Fatalf("expected bg-1 focus/blur capture counters to be active, got focus=%d blur=%d", bgFocus, bgBlur)
	}

	h.ReRender(view(true, true))
	if got := h.Root().ActiveFocusID(); got != "dlg-2" {
		t.Fatalf("dialog open focus = %q, want dlg-2", got)
	}
	bgFocus, bgBlur = 0, 0

	// Unmounting the focused dialog control while the Dialog stays open must keep
	// focus inside the trap without leaking focus/blur events to background controls.
	h.ReRender(view(true, false))
	h.Flush()
	if got := h.Root().ActiveFocusID(); got != "dlg-1" {
		t.Fatalf("after unmounting dlg-2, focus = %q, want dlg-1", got)
	}
	if bgFocus != 0 || bgBlur != 0 {
		t.Fatalf("unmounting dlg-2 leaked bg-1 focus events: focus=%d blur=%d", bgFocus, bgBlur)
	}

	// Closing the Dialog must restore focus directly to opener without touching bg-1.
	h.ReRender(view(false, false))
	h.Flush()
	if got := h.Root().ActiveFocusID(); got != "opener" {
		t.Fatalf("after closing dialog, focus = %q, want opener", got)
	}
	if bgFocus != 0 || bgBlur != 0 {
		t.Fatalf("closing dialog leaked bg-1 focus events: focus=%d blur=%d", bgFocus, bgBlur)
	}
}
