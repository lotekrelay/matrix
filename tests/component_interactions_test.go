package matrix_test

import (
	"cmp"
	"strconv"
	"strings"
	"testing"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestPlotInspection(t *testing.T) {
	for _, mode := range []m.GraphicsMode{m.GraphicsBraille, m.GraphicsKitty, m.GraphicsSixel} {
		t.Run(mode.String(), func(t *testing.T) {
			selected := -1
			h := matrixtest.Render(t, m.Plot(m.PlotProps{
				Values: []float64{15, 24, 33, 42, 51}, Fill: m.DefaultDarkTheme().Primary.Alpha(.18),
				OnChange: func(i int) { selected = i },
			}), matrixtest.WithSize(72, 12), matrixtest.WithCapabilities(graphicsCaps(mode)))
			h.ExpectText("51")
			h.ExpectText("15")
			sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
			sim.CellWidthPx, sim.CellHeightPx = 8, 16
			consume := func() {
				t.Helper()
				out := h.Terminal().TakeOutput()
				if mode == m.GraphicsKitty {
					sim.Consume(t, "plot", out)
					if len(sim.Placements()) == 0 {
						t.Fatal("chart disappeared")
					}
				}
			}
			consume()
			uploads := sim.Stats.Uploads
			h.MoveMouse(37, 5)
			h.ExpectText(" 33 ")
			consume()
			if selected != -1 {
				t.Fatal("hover committed a sample")
			}
			h.Click(71, 5)
			if selected != 4 {
				t.Fatalf("right edge selected %d", selected)
			}
			consume()
			h.Press("left")
			if selected != 3 {
				t.Fatalf("keyboard selected %d", selected)
			}
			h.ExpectText(" 42 ")
			consume()
			if sim.Stats.Uploads != uploads {
				t.Fatalf("cursor caused %d extra uploads", sim.Stats.Uploads-uploads)
			}
			h.Resize(35, 4)
			h.Click(0, 1)
			if selected != 0 {
				t.Fatalf("left edge selected %d", selected)
			}
			h.ExpectText(" 15 ")
			consume()
		})
	}
}

func TestHelpBarFitsAndActivates(t *testing.T) {
	hits := 0
	keys := []m.CommandItem{
		m.Command("add", "Add", nil, "a"),
		m.Command("dis", "Disabled", nil, "d").WithDisabled(true),
		m.Command("exit", "Exit", func() { hits++ }, "x"),
	}
	view := func(w int) m.Node {
		return m.Box(m.Props{Style: m.NewStyle().W(w).PadXY(1, 0)}, m.HelpBar(keys))
	}
	h := matrixtest.Render(t, view(14))
	h.ExpectText("Exit")
	if h.Contains("Disabled") {
		t.Fatal("disabled key shown")
	}
	h.Click(8, 0)
	h.Click(6, 0)
	h.ReRender(view(32))
	h.Click(12, 0)
	if hits != 2 {
		t.Fatalf("clicks %d\n%s", hits, h.PlainText())
	}
	h.ReRender(view(11))
	if h.Contains("Ex") || h.Contains("…") {
		t.Fatalf("partial shortcut\n%s", h.PlainText())
	}
	h.ExpectText("+1")
	h.Click(9, 0)
	h.ExpectText("Exit")
	h.Click(2, 0)
	if hits != 3 {
		t.Fatalf("overflow command did not run")
	}
	h.Click(9, 0)
	h.ExpectText("Add")
}

func TestTableTracksAfterResize(t *testing.T) {
	h := matrixtest.Render(t, m.Table(m.TableProps[string]{
		Rows: []string{"beta", "alpha"},
		Columns: []m.TableColumn[string]{
			{Title: "Name", Compare: cmp.Compare[string], Cell: func(s string, _ bool) m.Node { return m.Text(s, m.NewStyle().Truncate()) }},
			{Title: "Value", Width: 9, Align: m.TextRight, Cell: func(s string, _ bool) m.Node { return m.Text("界", m.NewStyle().Truncate()) }},
			{Title: "State", Width: 9, Cell: func(s string, _ bool) m.Node { return m.Text("Ready") }},
		},
	}), matrixtest.WithSize(50, 10))
	for _, w := range []int{50, 28, 36, 80} {
		h.Resize(w, 10)
		lines := strings.Split(h.PlainText(), "\n")
		for _, pair := range [][2]string{{"State", "Ready"}, {"Value", "界"}} {
			left, _, ok := strings.Cut(lines[1], pair[0])
			start, _, found := strings.Cut(lines[3], pair[1])
			if pair[0] == "Value" {
				left += pair[0]
				start += pair[1]
			}
			if !ok || !found || m.StringWidth(left) != m.StringWidth(start) {
				t.Fatalf("misaligned at %d\n%s", w, h.PlainText())
			}
		}
		h.MoveMouse(4, 4)
	}
	h.Click(4, 1)
	if !strings.Contains(strings.Split(h.PlainText(), "\n")[3], "alpha") {
		t.Fatalf("sort failed\n%s", h.PlainText())
	}
}

func TestPalettePaging(t *testing.T) {
	commands := make([]m.CommandItem, 30)
	chosen := -1
	for i := range commands {
		id := string(rune('A' + i))
		commands[i] = m.Command(id, "Option "+id, func() { chosen = i })
		commands[i].Disabled = i%2 != 0
	}
	h := matrixtest.Render(t, m.CommandPalette(m.CommandPaletteProps{Open: true, Commands: commands}), matrixtest.WithSize(44, 16))
	h.Press("pgdown")
	h.Press("pgdown")
	h.Press("up")
	h.Press("enter")
	if chosen < 10 || chosen%2 != 0 {
		t.Fatalf("page navigation selected %d\n%s", chosen, h.PlainText())
	}
}

func TestSelectInsideDialog(t *testing.T) {
	selected := 0
	h := matrixtest.Render(t, m.Dialog(m.DialogProps{Open: true, Title: "Settings"},
		m.Select(m.SelectProps[int]{AutoFocus: true, Options: []m.Choice[int]{
			{Value: 0, Label: "First"}, {Value: 1, Label: "Second"}, {Value: 2, Label: "Third"},
		}, OnChange: func(i int) { selected = i }})), matrixtest.WithSize(64, 22))
	h.Press("enter")
	h.ExpectText("Second")
	for y, row := range strings.Split(h.PlainText(), "\n") {
		if left, _, ok := strings.Cut(row, "Second"); ok {
			h.Click(m.StringWidth(left), y)
			break
		}
	}
	if selected != 1 || h.Contains("Third") {
		t.Fatalf("nested menu did not commit click\n%s", h.PlainText())
	}
}

func TestScrollbarDragAndWheel(t *testing.T) {
	rows := make([]string, 120)
	for i := range rows {
		rows[i] = "row " + strconv.Itoa(i)
	}
	selected := false
	pick := func(int, string) { selected = true }
	for _, kind := range []string{"list", "table", "viewport", "scroll", "tree"} {
		t.Run(kind, func(t *testing.T) {
			var node m.Node
			x, start, end := 29, 0, 11
			switch kind {
			case "list":
				node = m.VirtualList(m.VirtualListProps[string]{Items: rows, ItemHeight: 2, OnSelect: pick})
			case "table":
				node = m.Table(m.TableProps[string]{Rows: rows, Style: m.NewStyle().H(12), Columns: []m.TableColumn[string]{{Title: "Name", Cell: func(s string, _ bool) m.Node { return m.Text(s, m.NewStyle().Truncate()) }}}, OnSelect: pick})
				x, start, end = 27, 3, 10
			case "viewport":
				node = m.VirtualViewport(m.VirtualViewportProps[string]{Items: rows, ItemHeight: func(string) int { return 2 }})
			case "scroll":
				children := make([]m.Node, len(rows))
				for i, s := range rows {
					children[i] = m.Text(s, m.NewStyle().H(1).Fixed())
				}
				node = m.ScrollView(m.ScrollViewProps{}, children...)
			case "tree":
				nodes := make([]m.TreeNode, len(rows))
				for i, s := range rows {
					nodes[i] = m.TreeNode{ID: s, Label: s}
				}
				node = m.Tree(m.TreeProps{Roots: nodes})
			}
			h := matrixtest.Render(t, node, matrixtest.WithSize(30, 12))
			h.ExpectText("row 0")
			h.Dispatch(m.MouseEvent{X: x, Y: start, Button: m.MouseLeft, Action: m.MousePress})
			h.Dispatch(m.MouseEvent{X: 2, Y: end, Button: m.MouseLeft, Action: m.MouseDrag})
			h.Dispatch(m.MouseEvent{X: 2, Y: end, Button: m.MouseLeft, Action: m.MouseRelease})
			h.ExpectText("row 119")
			h.Wheel(x, end, m.MouseWheelUp)
			if selected || h.Contains("row 119") {
				t.Fatalf("scrolling selected data or failed to move\n%s", h.PlainText())
			}
			h.Click(x, start)
			h.ExpectText("row 0")
		})
	}
}

func TestEditorRecoversAfterResize(t *testing.T) {
	var changed string
	h := matrixtest.Render(t, m.TextArea(m.TextAreaProps{Rows: 3, DefaultValue: "first\nsecond\nthird", ShowLineNumbers: true, AutoFocus: true, OnChange: func(s string) { changed = s }}), matrixtest.WithSize(24, 3))
	h.ExpectText("third")
	h.Resize(24, 8)
	h.ExpectText("first")
	h.ExpectText("second")
	h.ExpectText("third")
	h.Click(5, 2)
	h.Type("!")
	if changed != "first\n!second\nthird" {
		t.Fatalf("click landed at wrong position %q", changed)
	}
}
