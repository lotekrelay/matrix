package matrix_test

import (
	"cmp"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestRowWindowNavigation(t *testing.T) {
	items := make([]string, 50)
	for i := range items {
		items[i] = fmt.Sprintf("row-%02d", i)
	}
	for _, kind := range []string{"list", "table"} {
		t.Run(kind, func(t *testing.T) {
			selected, activated := -1, -1
			selectRow := func(i int, _ string) { selected = i }
			activate := func(i int, _ string) { activated = i }
			render := func(rows []string, index int, controlled bool) matrix.Node {
				var selected *int
				if controlled {
					selected = &index
				}
				if kind == "list" {
					return matrix.VirtualList(matrix.VirtualListProps[string]{
						Items: rows, ItemHeight: 2, AutoFocus: true, Selected: selected, DefaultSelected: index,
						OnSelect: selectRow, OnActivate: activate,
					})
				}
				return matrix.Table(matrix.TableProps[string]{
					Rows: rows, AutoFocus: true, Selected: selected, DefaultSelected: index,
					OnSelect: selectRow, OnActivate: activate,
					Columns: []matrix.TableColumn[string]{{Title: "Name", Cell: func(s string, _ bool) matrix.Node { return matrix.Text(s, matrix.NewStyle().Truncate()) }}},
				})
			}
			h := matrixtest.Render(t, render(items, 0, false), matrixtest.WithSize(40, 12))
			h.ExpectText(items[0])
			for y, line := range strings.Split(h.PlainText(), "\n") {
				if x := strings.Index(line, items[0]); x >= 0 {
					h.Wheel(matrix.StringWidth(line[:x]), y, matrix.MouseWheelDown)
					break
				}
			}
			h.ReRender(render(items, 0, false))
			h.ExpectText(items[3])
			if h.Contains(items[0]) || selected != -1 {
				t.Fatalf("wheel should scroll independently of selection\n%s", h.PlainText())
			}
			h.Press("down")
			h.ExpectText(items[1])
			h.Press("enter")
			if selected != 1 || activated != 1 {
				t.Fatalf("observer changed selection behavior: selected=%d activated=%d", selected, activated)
			}
			h.Press("end")
			h.ExpectText(items[49])
			h.ReRender(render(items[:2], 0, false))
			h.ExpectText(items[1])
			h.ReRender(render(items, 10, true))
			h.Press("down")
			h.Press("enter")
			if selected != 11 || activated != 10 {
				t.Fatalf("controlled selection: requested=%d activated=%d", selected, activated)
			}
			h.ReRender(render(nil, 10, true))
			h.Press("enter")
			if activated != 10 {
				t.Fatal("activated an empty row")
			}
		})
	}
}

func TestScrollViewFocusChanges(t *testing.T) {
	view := func(p matrix.ScrollViewProps) matrix.Node {
		return matrix.ScrollView(p, matrix.Text("content"))
	}
	h := matrixtest.Render(t, view(matrix.ScrollViewProps{}))
	h.ReRender(view(matrix.ScrollViewProps{ID: "scroller", Focusable: true, AutoFocus: true}))
	if id := h.Root().ActiveFocusID(); id != "scroller" {
		t.Fatalf("expected scroller to receive focus, got %q", id)
	}
	h.ReRender(view(matrix.ScrollViewProps{}))
	h.ExpectText("content")
}

func TestLongLineEditing(t *testing.T) {
	for _, kind := range []string{"input", "textarea"} {
		t.Run(kind, func(t *testing.T) {
			var field matrix.Node
			if kind == "input" {
				field = matrix.Input(matrix.InputProps{AutoFocus: true})
			} else {
				field = matrix.TextArea(matrix.TextAreaProps{AutoFocus: true, Rows: 3})
			}
			h := matrixtest.Render(t, field, matrixtest.WithSize(28, 8))
			h.Paste("start" + strings.Repeat("界", 5000) + "end")
			h.ExpectText("end")
			h.Press("home")
			h.ExpectText("start")
			h.Press("end")
			h.ExpectText("end")
		})
	}
}

func TestNeoFormInputsThemeProviderAndButtons(t *testing.T) {
	var submitted string
	var switched, checked bool
	var radioVal string
	var sliderVal float64

	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		tc := matrix.UseThemeControls(c)
		txt, setTxt := matrix.UseState(c, "")
		sw, setSw := matrix.UseState(c, false)
		cb, setCb := matrix.UseState(c, false)
		rad, setRad := matrix.UseState(c, "go")
		sl, setSl := matrix.UseState(c, 20.0)
		sel, setSel := matrix.UseState(c, "kitty")
		area, setArea := matrix.UseState(c, "line1")

		switched, checked, radioVal, sliderVal = sw, cb, rad, sl

		bindings := matrix.UseCommands(c,
			matrix.Command("mode", "toggle mode", tc.ToggleMode, "alt+m"),
			matrix.Command("light", "cycle light", tc.CycleLight, "alt+l"),
		)

		return matrix.Card(matrix.CardProps{
			Title:    fmt.Sprintf("Studio-%s-%s-%s", tc.Mode, tc.Light, sel),
			Subtitle: "Neo Tactile Controls",
		},
			matrix.ButtonGroup(matrix.ButtonGroupProps{},
				matrix.Button(matrix.ButtonProps{
					ID:    "btn-mode",
					Label: "FlipMode",
					OnClick: func() {
						tc.ToggleMode()
					},
				}),
				matrix.Badge(matrix.BadgeProps{Count: 120, Max: 99, Filled: true}),
				matrix.Pill(matrix.PillProps{Label: "OKLCH", Tinted: true}),
			),
			matrix.Divider(matrix.DividerProps{Label: "Inputs"}),
			matrix.Input(matrix.InputProps{
				ID:          "inp",
				AutoFocus:   true,
				Value:       &txt,
				Placeholder: "Enter name",
				OnChange:    setTxt,
				OnSubmit:    func(v string) { submitted = v },
			}),
			matrix.Switch(matrix.SwitchProps{
				ID:       "sw",
				Label:    "MorphSwitch",
				Checked:  &sw,
				OnChange: setSw,
			}),
			matrix.Checkbox(matrix.CheckboxProps{
				ID:       "cb",
				Label:    "MorphCheck",
				Checked:  &cb,
				OnChange: setCb,
			}),
			matrix.RadioGroup(matrix.RadioGroupProps[string]{
				ID:         "rad",
				Horizontal: true,
				Value:      &rad,
				Options: []matrix.Choice[string]{
					{Label: "Go", Value: "go"},
					{Label: "Rust", Value: "rust"},
				},
				OnChange: setRad,
			}),
			matrix.Slider(matrix.SliderProps{
				ID:        "sl",
				Label:     "Gain",
				Value:     &sl,
				Min:       0,
				Max:       100,
				Step:      10,
				ShowValue: true,
				OnChange:  setSl,
			}),
			matrix.Select(matrix.SelectProps[string]{
				ID:      "sel",
				Compact: true,
				Value:   &sel,
				Options: []matrix.Choice[string]{
					{Label: "Kitty Graphics", Value: "kitty"},
					{Label: "DEC Sixel", Value: "sixel"},
				},
				OnChange: setSel,
			}),
			matrix.TextArea(matrix.TextAreaProps{
				ID:              "ta",
				Rows:            2,
				ShowLineNumbers: true,
				Value:           &area,
				OnChange:        setArea,
			}),
			matrix.Progress(matrix.ProgressProps{Value: 0.5, ShowPercent: true}),
			matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2)},
				matrix.Spinner(matrix.SpinnerProps{Label: "Syncing"}),
				matrix.LoadingMatrix(matrix.LoadingMatrixProps{Size: 3}),
			),
			matrix.HelpBar(bindings),
		)
	})

	h := matrixtest.Render(t, matrix.ThemeProvider(matrix.ThemeProviderProps{
		DefaultMode: matrix.ModeDark,
	}, app()), matrixtest.WithSize(90, 34))

	h.ExpectText("Studio-dark-top-left-kitty")
	h.ExpectText("99+")

	// Type grapheme text + emoji into auto-focused Input and submit!
	h.Type("Nick🚀\n")
	if submitted != "Nick🚀" {
		t.Fatalf("expected grapheme input submit 'Nick🚀', got %q", submitted)
	}

	// Toggle theme mode & light source via UseCommands bindings.
	h.Press("alt+m")
	h.ExpectText("Studio-light-top-left-kitty")
	h.Press("alt+l")
	h.ExpectText("Studio-light-top-right-kitty")

	// Focus and toggle Switch, Checkbox, RadioGroup, Slider, and Select via keyboard!
	h.Root().SetFocus("sw")
	h.Flush()
	h.Press("space")
	if !switched {
		t.Fatalf("expected Switch toggled on")
	}

	h.Root().SetFocus("cb")
	h.Flush()
	h.Press("space")
	if !checked {
		t.Fatalf("expected Checkbox toggled on")
	}

	h.Root().SetFocus("rad")
	h.Flush()
	h.Press("right")
	if radioVal != "rust" {
		t.Fatalf("expected RadioGroup moved to 'rust', got %q", radioVal)
	}

	h.Root().SetFocus("sl")
	h.Flush()
	h.Press("right")
	if sliderVal != 30 {
		t.Fatalf("expected Slider incremented to 30, got %v", sliderVal)
	}

	h.Root().SetFocus("sel")
	h.Flush()
	h.Press("enter")
	h.ExpectText("DEC Sixel")
	h.Press("down")
	h.Press("enter")
	h.ExpectText("Studio-light-top-right-sixel")
}

func TestDataViewsTabsOverlaysToastsAndCommandPalette(t *testing.T) {
	type procRow struct {
		Name string
		CPU  int
	}
	rows := []procRow{
		{Name: "worker", CPU: 42},
		{Name: "agent", CPU: 88},
		{Name: "proxy", CPU: 15},
	}
	virtualItems := make([]string, 5000)
	for i := range virtualItems {
		virtualItems[i] = fmt.Sprintf("VRow-%04d", i)
	}

	var activatedRow string
	var paletteExecuted string

	inner := matrix.View(func(c *matrix.Ctx) matrix.Node {
		toast := matrix.UseToast(c)
		showDialog, setShowDialog := matrix.UseState(c, false)
		showDrawer, setShowDrawer := matrix.UseState(c, false)
		showPalette, setShowPalette := matrix.UseState(c, false)

		matrix.UseKey(c, func(ev *matrix.KeyEvent) {
			switch {
			case ev.Matches("ctrl+k"):
				setShowPalette(true)
			case ev.Matches("alt+d"):
				setShowDialog(true)
			case ev.Matches("alt+w"):
				setShowDrawer(true)
			case ev.Matches("alt+t"):
				toast.Success("Deployed", "Build v2.0 live")
			}
		})

		tabView := matrix.Tabs(matrix.TabsProps{
			ID:          "main-tabs",
			KeepMounted: true,
			Items: []matrix.TabItem{
				{
					ID:    "table",
					Label: "Processes",
					Content: matrix.Table(matrix.TableProps[procRow]{
						ID: "proc-table",
						Columns: []matrix.TableColumn[procRow]{
							{Title: "Name", Width: 14, Cell: func(r procRow, _ bool) matrix.Node { return matrix.Text(r.Name, matrix.NewStyle().Truncate()) }},
							{
								Title: "CPU%",
								Width: 8,
								Cell: func(r procRow, _ bool) matrix.Node {
									return matrix.Text(fmt.Sprintf("%d%%", r.CPU), matrix.NewStyle().Truncate())
								},
								Compare: func(a, b procRow) int { return cmp.Compare(a.CPU, b.CPU) },
							},
						},
						Rows: rows,
						OnActivate: func(_ int, r procRow) {
							activatedRow = r.Name
						},
					}),
				},
				{
					ID:    "vlist",
					Label: "Logs",
					Content: matrix.VirtualList(matrix.VirtualListProps[string]{
						ID:    "vlog",
						Items: virtualItems,
						Style: matrix.NewStyle().H(8),
					}),
				},
				{
					ID:    "tree",
					Label: "Explorer",
					Content: matrix.SplitPane(matrix.SplitPaneProps{
						Style: matrix.NewStyle().H(10),
					}, matrix.Tree(matrix.TreeProps{
						ID: "fs-tree",
						Roots: []matrix.TreeNode{
							{
								ID:       "src",
								Label:    "src",
								Expanded: true,
								Children: []matrix.TreeNode{{ID: "main", Label: "main.go"}},
							},
						},
					}),
						matrix.ScrollView(matrix.ScrollViewProps{},
							matrix.Accordion(matrix.AccordionProps{
								Items: []matrix.AccordionItem{
									{ID: "a1", Title: "Details", Expanded: true, Content: matrix.Text("AccordionBody")},
								},
							}),
						),
					),
				},
			},
		})

		return matrix.Col(matrix.Props{Style: matrix.NewStyle().WPct(100).HPct(100)},
			matrix.Tooltip(matrix.TooltipProps{Text: "HoverTip", Delay: 50 * time.Millisecond},
				matrix.Text("BrandHeader"),
			),
			tabView,
			matrix.Dialog(matrix.DialogProps{
				Open:    showDialog,
				Title:   "ConfirmAction",
				OnClose: func() { setShowDialog(false) },
			}, matrix.Text("DialogContent")),
			matrix.Drawer(matrix.DrawerProps{
				Open:    showDrawer,
				Side:    matrix.DrawerRight,
				Title:   "InspectorDrawer",
				OnClose: func() { setShowDrawer(false) },
			}, matrix.Text("DrawerBody")),
			matrix.CommandPalette(matrix.CommandPaletteProps{
				Open:    showPalette,
				OnClose: func() { setShowPalette(false) },
				Commands: []matrix.CommandItem{
					{ID: "fmt", Title: "Format Document", Category: "Editor", Action: func() { paletteExecuted = "fmt" }},
					{ID: "rel", Title: "Release Production", Category: "Deploy", Action: func() { paletteExecuted = "rel" }},
				},
			}),
		)
	})

	h := matrixtest.Render(t, matrix.ToastProvider(matrix.ToastProviderProps{}, inner()), matrixtest.WithSize(90, 28))
	h.ExpectText("Processes")
	h.ExpectText("worker")

	// Activate second row in Table via keyboard!
	h.Root().SetFocus("proc-table")
	h.Flush()
	h.Press("down")
	h.Press("enter")
	if activatedRow != "agent" {
		t.Fatalf("expected Table row activation 'agent', got %q", activatedRow)
	}

	// Switch to 5,000-item VirtualList tab and jump to end!
	h.Root().SetFocus("main-tabs-tab-vlist")
	h.Flush()
	h.Press("enter")
	h.ExpectText("VRow-0000")
	h.Root().SetFocus("vlog")
	h.Flush()
	h.Press("end")
	h.ExpectText("VRow-4999")

	// Switch to Tree + SplitPane + Accordion tab.
	h.Root().SetFocus("main-tabs-tab-tree")
	h.Flush()
	h.Press("enter")
	h.ExpectText("main.go")
	h.ExpectText("AccordionBody")

	// Toast notification pushes and auto-dismisses on virtual clock advance!
	h.Press("alt+t")
	h.ExpectText("Deployed")
	h.Advance(5 * time.Second)
	if h.Contains("Deployed") {
		t.Fatalf("expected Toast to auto-dismiss after 5s")
	}

	// Dialog opens with FocusTrap and closes on Escape.
	h.Press("alt+d")
	h.ExpectText("ConfirmAction")
	h.Press("esc")
	if h.Contains("ConfirmAction") {
		t.Fatalf("expected Dialog to close on Escape")
	}

	// Drawer spring-animates open and closes on Escape.
	h.Press("alt+w")
	h.Advance(500 * time.Millisecond)
	h.ExpectText("InspectorDrawer")
	h.Press("esc")
	h.Advance(500 * time.Millisecond)
	if h.Contains("InspectorDrawer") {
		t.Fatalf("expected Drawer to close on Escape")
	}

	// CommandPalette fuzzy-matches "relp" -> "Release Production" and executes on Enter!
	h.Press("ctrl+k")
	h.ExpectText("Format Document")
	h.Type("relp\n")
	if paletteExecuted != "rel" {
		t.Fatalf("expected CommandPalette fuzzy match to execute 'rel', got %q", paletteExecuted)
	}
}
