package matrix_test

import (
	"cmp"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lotekrelay/matrix"
	"github.com/lotekrelay/matrix/matrixtest"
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

func TestToastProviderRealClockNoRace(t *testing.T) {
	term := matrixtest.NewTerminal(80, 24)
	root, err := matrix.CreateRoot(
		matrix.WithTerminal(term),
		matrix.WithoutProbe(),
		matrix.WithoutSignals(),
	)
	if err != nil {
		t.Fatalf("CreateRoot failed: %v", err)
	}
	defer root.Unmount()

	var toast matrix.ToastHandle
	var captureOnce sync.Once
	inner := matrix.View(func(c *matrix.Ctx) matrix.Node {
		h := matrix.UseToast(c)
		captureOnce.Do(func() { toast = h })
		return matrix.Text("body")
	})

	root.FlushSync(func() {
		root.Render(matrix.ToastProvider(matrix.ToastProviderProps{}, inner()))
	})

	// Seed a short-lived expiring toast so ToastProvider arms its 200ms real-clock interval.
	toast.Push(matrix.ToastItem{
		Title:    "ShortToast",
		Message:  "expires quickly",
		Duration: 50 * time.Millisecond,
	})
	root.FlushSync(nil)
	if !strings.Contains(root.Screen().PlainText(), "ShortToast") {
		t.Fatalf("expected ShortToast to render:\n%s", root.Screen().PlainText())
	}

	// Concurrently push toasts from a background goroutine while driving renders across >250ms
	// so worker pushes and the 200ms real-clock UseInterval overlap ToastProvider renders.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for i := 0; ; i++ {
			if i%2 == 0 {
				toast.Info("Worker", fmt.Sprintf("msg-%d", i))
			} else {
				toast.Push(matrix.ToastItem{
					Title:    "Ephemeral",
					Message:  fmt.Sprintf("short-%d", i),
					Duration: 50 * time.Millisecond,
				})
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()

	deadline := time.Now().Add(280 * time.Millisecond)
	for time.Now().Before(deadline) {
		root.FlushSync(nil)
		time.Sleep(5 * time.Millisecond)
	}

	close(stop)
	wg.Wait()
	root.FlushSync(nil)
	if !strings.Contains(root.Screen().PlainText(), "Worker") {
		t.Fatalf("expected worker toasts to render:\n%s", root.Screen().PlainText())
	}
	root.Unmount()
}

func TestToastProviderHoverDismissDoesNotBreakFutureAutoDismiss(t *testing.T) {
	var toast matrix.ToastHandle
	inner := matrix.View(func(c *matrix.Ctx) matrix.Node {
		toast = matrix.UseToast(c)
		return matrix.Text("Workspace")
	})

	h := matrixtest.Render(t, matrix.ToastProvider(matrix.ToastProviderProps{}, inner()), matrixtest.WithSize(80, 24))
	h.Root().FlushSync(func() {
		toast.Push(matrix.ToastItem{
			Title:    "FirstToast",
			Message:  "Dismiss while hovered",
			Level:    matrix.ToastInfo,
			Duration: time.Second,
		})
	})
	h.ExpectText("FirstToast")

	closeX, closeY := -1, -1
	for y, line := range strings.Split(h.PlainText(), "\n") {
		if idx := strings.Index(line, "✕"); idx >= 0 {
			closeX = matrix.StringWidth(line[:idx])
			closeY = y
			break
		}
	}
	if closeX < 0 {
		t.Fatalf("could not locate toast close button:\n%s", h.PlainText())
	}

	// Hovering pauses auto-dismiss; confirm hover engaged before dismissing via ✕.
	h.MoveMouse(closeX, closeY)
	h.Advance(1500 * time.Millisecond)
	h.ExpectText("FirstToast")

	// Clicking ✕ unmounts the last toast while hovered, then moving away leaves no toast portal.
	h.Click(closeX, closeY)
	if h.Contains("FirstToast") {
		t.Fatalf("expected clicking close button to dismiss FirstToast:\n%s", h.PlainText())
	}
	h.MoveMouse(0, 0)

	// A future expiring toast must still auto-dismiss after its duration.
	h.Root().FlushSync(func() {
		toast.Push(matrix.ToastItem{
			Title:    "SecondToast",
			Message:  "Should auto-dismiss",
			Level:    matrix.ToastInfo,
			Duration: time.Second,
		})
	})
	h.ExpectText("SecondToast")
	h.Advance(2 * time.Second)
	if h.Contains("SecondToast") {
		t.Fatalf("expected SecondToast to auto-dismiss after hover-dismissing prior toast:\n%s", h.PlainText())
	}
}

func TestSiblingOverlaysReverseOpenOrderUnifiesPaintFocusAndEscape(t *testing.T) {
	t.Run("Dialog", func(t *testing.T) {
		var setOpenA, setOpenB func(bool)
		var openAState, openBState bool
		app := matrix.View(func(c *matrix.Ctx) matrix.Node {
			openA, setA := matrix.UseState(c, false)
			openB, setB := matrix.UseState(c, false)
			setOpenA, setOpenB = setA, setB
			openAState, openBState = openA, openB
			return matrix.Fragment(
				matrix.Text("MainView"),
				matrix.Dialog(matrix.DialogProps{
					Open:    openA,
					Title:   "DialogA",
					Width:   40,
					OnClose: func() { setA(false) },
				}, matrix.Button(matrix.ButtonProps{ID: "dlg-btn-a", Label: "ActionA", AutoFocus: true})),
				matrix.Dialog(matrix.DialogProps{
					Open:    openB,
					Title:   "DialogB",
					Width:   40,
					OnClose: func() { setB(false) },
				}, matrix.Button(matrix.ButtonProps{ID: "dlg-btn-b", Label: "ActionB", AutoFocus: true})),
			)
		})

		h := matrixtest.Render(t, app(), matrixtest.WithSize(80, 24))
		// Open B first, then A (reverse of sibling tree order [DialogA, DialogB]).
		h.Root().FlushSync(func() { setOpenB(true) })
		h.ExpectText("DialogB")
		if got := h.Root().ActiveFocusID(); got != "dlg-btn-b" {
			t.Fatalf("expected focus inside DialogB (dlg-btn-b), got %q", got)
		}

		h.Root().FlushSync(func() { setOpenA(true) })
		h.ExpectText("DialogA")
		h.ExpectText("ActionA")
		if h.Contains("DialogB") {
			t.Fatalf("expected newly opened DialogA to paint above DialogB:\n%s", h.PlainText())
		}
		if got := h.Root().ActiveFocusID(); got != "dlg-btn-a" {
			t.Fatalf("expected focus trapped inside topmost DialogA (dlg-btn-a), got %q", got)
		}

		// First Escape closes DialogA while DialogB remains open and regains top position.
		h.Press("esc")
		if openAState || !openBState {
			t.Fatalf("after first Escape: openA=%v openB=%v, want false/true", openAState, openBState)
		}
		h.ExpectText("DialogB")
		if h.Contains("DialogA") {
			t.Fatalf("expected DialogA to close on first Escape:\n%s", h.PlainText())
		}
		if got := h.Root().ActiveFocusID(); got != "dlg-btn-b" {
			t.Fatalf("expected focus to return to DialogB (dlg-btn-b), got %q", got)
		}

		// Second Escape closes DialogB.
		h.Press("esc")
		if openAState || openBState {
			t.Fatalf("after second Escape: openA=%v openB=%v, want false/false", openAState, openBState)
		}
		if h.Contains("DialogB") {
			t.Fatalf("expected DialogB to close on second Escape:\n%s", h.PlainText())
		}
	})

	t.Run("CommandPalette", func(t *testing.T) {
		var setOpenA, setOpenB func(bool)
		var openAState, openBState bool
		var pickedA, pickedB string
		app := matrix.View(func(c *matrix.Ctx) matrix.Node {
			openA, setA := matrix.UseState(c, false)
			openB, setB := matrix.UseState(c, false)
			setOpenA, setOpenB = setA, setB
			openAState, openBState = openA, openB
			return matrix.Fragment(
				matrix.Text("MainView"),
				matrix.CommandPalette(matrix.CommandPaletteProps{
					ID:      "pal-a",
					Open:    openA,
					Width:   40,
					OnClose: func() { setA(false) },
					Commands: []matrix.CommandItem{
						matrix.Command("a1", "AlphaOne", func() { pickedA = "a1" }),
						matrix.Command("a2", "AlphaTwo", func() { pickedA = "a2" }),
					},
				}),
				matrix.CommandPalette(matrix.CommandPaletteProps{
					ID:      "pal-b",
					Open:    openB,
					Width:   40,
					OnClose: func() { setB(false) },
					Commands: []matrix.CommandItem{
						matrix.Command("b1", "BetaOne", func() { pickedB = "b1" }),
						matrix.Command("b2", "BetaTwo", func() { pickedB = "b2" }),
					},
				}),
			)
		})

		h := matrixtest.Render(t, app(), matrixtest.WithSize(80, 24))
		// Open PaletteB first, then PaletteA (reverse of sibling tree order [PaletteA, PaletteB]).
		h.Root().FlushSync(func() { setOpenB(true) })
		h.ExpectText("BetaOne")
		if got := h.Root().ActiveFocusID(); got != "pal-b-search" {
			t.Fatalf("expected focus inside PaletteB (pal-b-search), got %q", got)
		}

		h.Root().FlushSync(func() { setOpenA(true) })
		h.ExpectText("AlphaOne")
		if h.Contains("BetaOne") {
			t.Fatalf("expected newly opened PaletteA to paint above PaletteB:\n%s", h.PlainText())
		}
		if got := h.Root().ActiveFocusID(); got != "pal-a-search" {
			t.Fatalf("expected focus trapped inside topmost PaletteA (pal-a-search), got %q", got)
		}

		// Down + Enter moves and executes PaletteA's second command while PaletteB stays untouched.
		h.Press("down")
		h.Press("enter")
		if pickedA != "a2" {
			t.Fatalf("expected topmost PaletteA to execute %q, got %q", "a2", pickedA)
		}
		if pickedB != "" {
			t.Fatalf("expected covered PaletteB not to execute, got %q", pickedB)
		}
		if openAState || !openBState {
			t.Fatalf("after PaletteA execution: openA=%v openB=%v, want false/true", openAState, openBState)
		}

		// PaletteB is now on top with its initial selection ("b1") intact.
		h.ExpectText("BetaOne")
		if got := h.Root().ActiveFocusID(); got != "pal-b-search" {
			t.Fatalf("expected focus to return to PaletteB (pal-b-search), got %q", got)
		}
		h.Press("enter")
		if pickedB != "b1" {
			t.Fatalf("expected untouched PaletteB to execute %q, got %q", "b1", pickedB)
		}
		if openBState {
			t.Fatalf("expected PaletteB to close after execution")
		}
	})
}

func TestToastProviderStickyOnlyDoesNotTickInterval(t *testing.T) {
	var toast matrix.ToastHandle
	renders := 0
	inner := matrix.View(func(c *matrix.Ctx) matrix.Node {
		renders++
		toast = matrix.UseToast(c)
		return matrix.Text("Workspace")
	})

	h := matrixtest.Render(t, matrix.ToastProvider(matrix.ToastProviderProps{}, inner()), matrixtest.WithSize(80, 24))

	h.Root().FlushSync(func() {
		toast.Push(matrix.ToastItem{
			Title:    "StickyNotice",
			Message:  "Stays until dismissed",
			Level:    matrix.ToastWarning,
			Duration: -1,
		})
	})
	h.ExpectText("StickyNotice")
	if pending := h.Clock().PendingCount(); pending != 0 {
		t.Fatalf("expected no interval timer scheduled for sticky-only toasts, got %d pending", pending)
	}

	rendersAfterSticky := renders
	for range 50 {
		h.Advance(200 * time.Millisecond)
	}
	if renders != rendersAfterSticky {
		t.Fatalf("expected zero extra renders while only sticky toasts exist: got %d extra renders (before=%d after=%d)",
			renders-rendersAfterSticky, rendersAfterSticky, renders)
	}
	if pending := h.Clock().PendingCount(); pending != 0 {
		t.Fatalf("expected zero pending timers after advancing 10s, got %d", pending)
	}
	h.ExpectText("StickyNotice")

	// Mixing in an expiring toast arms the interval only until it expires;
	// once only the sticky toast remains, ticking stops again.
	h.Root().FlushSync(func() {
		toast.Push(matrix.ToastItem{
			Title:    "TransientNotice",
			Message:  "Auto-dismisses",
			Level:    matrix.ToastInfo,
			Duration: 400 * time.Millisecond,
		})
	})
	h.ExpectText("TransientNotice")
	h.ExpectText("StickyNotice")
	if pending := h.Clock().PendingCount(); pending == 0 {
		t.Fatalf("expected interval timer armed while an expiring toast is active")
	}

	h.Advance(time.Second)
	if h.Contains("TransientNotice") {
		t.Fatalf("expected TransientNotice to auto-dismiss:\n%s", h.PlainText())
	}
	h.ExpectText("StickyNotice")
	if pending := h.Clock().PendingCount(); pending != 0 {
		t.Fatalf("expected interval timer canceled once only sticky toast remains, got %d pending", pending)
	}

	rendersAfterExpiry := renders
	for range 10 {
		h.Advance(200 * time.Millisecond)
	}
	if renders != rendersAfterExpiry {
		t.Fatalf("expected zero extra renders after expiring toast cleared: got %d extra renders", renders-rendersAfterExpiry)
	}
	h.ExpectText("StickyNotice")
}

func TestTooltipClearedTextResetsActiveAndVisibleState(t *testing.T) {
	render := func(tip string) matrix.Node {
		return matrix.Col(matrix.Props{
			Style: matrix.NewStyle().WPct(100).HPct(100).PadXY(4, 4).Align(matrix.AlignStart),
		},
			matrix.Tooltip(matrix.TooltipProps{
				Text:  tip,
				Delay: 50 * time.Millisecond,
			}, matrix.Text("HoverTarget")),
		)
	}

	h := matrixtest.Render(t, render("FirstHint"), matrixtest.WithSize(80, 24))
	h.ExpectText("HoverTarget")

	targetX, targetY := -1, -1
	for y, line := range strings.Split(h.PlainText(), "\n") {
		if idx := strings.Index(line, "HoverTarget"); idx >= 0 {
			targetX = matrix.StringWidth(line[:idx])
			targetY = y
			break
		}
	}
	if targetX < 0 {
		t.Fatalf("could not locate HoverTarget:\n%s", h.PlainText())
	}

	// Hover until the tooltip opens.
	h.MoveMouse(targetX+1, targetY)
	h.Advance(100 * time.Millisecond)
	h.ExpectText("FirstHint")

	// Clear Text while still hovered (unmounting the wrapper Box holding OnMouseLeave),
	// move the pointer away, then restore non-empty Text and advance past Delay.
	h.ReRender(render(""))
	if h.Contains("FirstHint") {
		t.Fatalf("expected tooltip to close when Text is cleared:\n%s", h.PlainText())
	}
	h.MoveMouse(0, 0)
	h.ReRender(render("Again"))
	h.Advance(200 * time.Millisecond)
	if h.Contains("Again") {
		t.Fatalf("expected tooltip to stay hidden after Text cleared and pointer moved away:\n%s", h.PlainText())
	}

	// Hovering again after the reset still shows the tooltip normally.
	h.MoveMouse(targetX+1, targetY)
	h.Advance(100 * time.Millisecond)
	h.ExpectText("Again")

	// Clearing Text during the hover delay (active=true, visible=false) also resets active state.
	h.MoveMouse(0, 0)
	if h.Contains("Again") {
		t.Fatalf("expected tooltip to hide on mouse leave:\n%s", h.PlainText())
	}
	h.MoveMouse(targetX+1, targetY)
	h.ReRender(render(""))
	h.MoveMouse(0, 0)
	h.ReRender(render("DelayedAgain"))
	h.Advance(200 * time.Millisecond)
	if h.Contains("DelayedAgain") {
		t.Fatalf("expected tooltip active state to reset when Text cleared before delay elapsed:\n%s", h.PlainText())
	}
}

func TestSplitPaneDoesNotSwallowAltArrowSpatialNav(t *testing.T) {
	t.Run("Horizontal", func(t *testing.T) {
		changes := 0
		lastRatio := 0.5
		h := matrixtest.Render(t, matrix.SplitPane(matrix.SplitPaneProps{
			ID:           "split-h",
			DefaultRatio: 0.5,
			OnChange: func(r float64) {
				changes++
				lastRatio = r
			},
		},
			matrix.Button(matrix.ButtonProps{ID: "left-btn", Label: "Left", Compact: true}),
			matrix.Button(matrix.ButtonProps{ID: "right-btn", Label: "Right", Compact: true}),
		), matrixtest.WithSize(60, 10), matrixtest.WithRootOptions(matrix.WithSpatialNavigation()))

		h.Root().SetFocus("split-h")
		h.Flush()
		if got := h.Root().ActiveFocusID(); got != "split-h" {
			t.Fatalf("initial focus = %q, want %q", got, "split-h")
		}

		// Alt+Right moves focus to the right pane without changing the split ratio.
		h.Press("alt+right")
		if got := h.Root().ActiveFocusID(); got != "right-btn" {
			t.Fatalf("SplitPane swallowed alt+right spatial nav: focus = %q, want %q", got, "right-btn")
		}
		if changes != 0 || lastRatio != 0.5 {
			t.Fatalf("alt+right resized SplitPane: changes=%d ratio=%v, want 0 / 0.5", changes, lastRatio)
		}

		// Alt+Left moves focus to the left pane without changing the split ratio.
		h.Root().SetFocus("split-h")
		h.Flush()
		h.Press("alt+left")
		if got := h.Root().ActiveFocusID(); got != "left-btn" {
			t.Fatalf("SplitPane swallowed alt+left spatial nav: focus = %q, want %q", got, "left-btn")
		}
		if changes != 0 || lastRatio != 0.5 {
			t.Fatalf("alt+left resized SplitPane: changes=%d ratio=%v, want 0 / 0.5", changes, lastRatio)
		}

		// Unmodified Right still resizes the SplitPane and keeps focus on the divider.
		h.Root().SetFocus("split-h")
		h.Flush()
		h.Press("right")
		if got := h.Root().ActiveFocusID(); got != "split-h" {
			t.Fatalf("plain right moved focus off divider: got %q, want %q", got, "split-h")
		}
		if changes != 1 || lastRatio <= 0.5 {
			t.Fatalf("plain right failed to resize SplitPane: changes=%d ratio=%v", changes, lastRatio)
		}
	})

	t.Run("Vertical", func(t *testing.T) {
		changes := 0
		lastRatio := 0.5
		h := matrixtest.Render(t, matrix.SplitPane(matrix.SplitPaneProps{
			ID:           "split-v",
			Vertical:     true,
			DefaultRatio: 0.5,
			OnChange: func(r float64) {
				changes++
				lastRatio = r
			},
		},
			matrix.Button(matrix.ButtonProps{ID: "top-btn", Label: "Top", Compact: true}),
			matrix.Button(matrix.ButtonProps{ID: "bottom-btn", Label: "Bottom", Compact: true}),
		), matrixtest.WithSize(60, 14), matrixtest.WithRootOptions(matrix.WithSpatialNavigation()))

		h.Root().SetFocus("split-v")
		h.Flush()
		if got := h.Root().ActiveFocusID(); got != "split-v" {
			t.Fatalf("initial focus = %q, want %q", got, "split-v")
		}

		h.Press("alt+down")
		if got := h.Root().ActiveFocusID(); got != "bottom-btn" {
			t.Fatalf("vertical SplitPane swallowed alt+down spatial nav: focus = %q, want %q", got, "bottom-btn")
		}
		if changes != 0 || lastRatio != 0.5 {
			t.Fatalf("alt+down resized vertical SplitPane: changes=%d ratio=%v, want 0 / 0.5", changes, lastRatio)
		}

		h.Root().SetFocus("split-v")
		h.Flush()
		h.Press("alt+up")
		if got := h.Root().ActiveFocusID(); got != "top-btn" {
			t.Fatalf("vertical SplitPane swallowed alt+up spatial nav: focus = %q, want %q", got, "top-btn")
		}
		if changes != 0 || lastRatio != 0.5 {
			t.Fatalf("alt+up resized vertical SplitPane: changes=%d ratio=%v, want 0 / 0.5", changes, lastRatio)
		}

		h.Root().SetFocus("split-v")
		h.Flush()
		h.Press("down")
		if got := h.Root().ActiveFocusID(); got != "split-v" {
			t.Fatalf("plain down moved focus off vertical divider: got %q, want %q", got, "split-v")
		}
		if changes != 1 || lastRatio <= 0.5 {
			t.Fatalf("plain down failed to resize vertical SplitPane: changes=%d ratio=%v", changes, lastRatio)
		}
	})
}

func TestToastStandaloneHistoryWrappingAndKittyOcclusion(t *testing.T) {
	t.Run("StandaloneWrappedAndExpandableDetail", func(t *testing.T) {
		closed := 0
		h := matrixtest.Render(t, matrix.VStack(
			matrix.Toast(matrix.ToastProps{
				ID:       "short",
				Title:    "Saved",
				Message:  "ok",
				Level:    matrix.ToastSuccess,
				Width:    36,
				Closable: true,
				OnClose:  func() { closed++ },
			}),
			matrix.Toast(matrix.ToastProps{
				ID:       "long-err",
				Title:    "Sync Failed",
				Message:  "Could not reach upstream registry after retries: dial tcp 10.0.4.18:8443: connection refused",
				Detail:   "attempt 1: timeout\nattempt 2: connection refused",
				Level:    matrix.ToastError,
				Width:    36,
				MaxLines: 2,
				Closable: true,
				OnClose:  func() {},
			}),
		).Gap(1), matrixtest.WithSize(60, 20))

		lines := strings.Split(h.PlainText(), "\n")
		// First toast is a clean 3-row rounded card: top border, single content row, bottom border.
		if !strings.Contains(lines[0], "╭") || !strings.Contains(lines[1], "✓") || !strings.Contains(lines[1], "Saved") || !strings.Contains(lines[1], "ok") || !strings.Contains(lines[2], "╰") {
			t.Fatalf("expected 3-row rounded compact toast at lines 0..2, got:\n%s", h.PlainText())
		}
		// Second toast wraps cleanly and shows overflow/details affordance before expansion.
		h.ExpectText("Sync Failed")
		h.ExpectText("Details ▸")
		if h.Contains("attempt 1: timeout") {
			t.Fatalf("expected Detail to stay collapsed before click:\n%s", h.PlainText())
		}

		// Clicking ✕ on the first toast invokes OnClose.
		closeX := matrix.StringWidth(lines[1][:strings.Index(lines[1], "✕")])
		h.Click(closeX, 1)
		if closed != 1 {
			t.Fatalf("expected OnClose count 1, got %d", closed)
		}

		// Clicking the second toast expands full wrapped message + Detail inline.
		detailX, detailY := -1, -1
		for y, ln := range strings.Split(h.PlainText(), "\n") {
			if before, _, ok := strings.Cut(ln, "Details ▸"); ok {
				detailX = matrix.StringWidth(before)
				detailY = y
				break
			}
		}
		if detailX < 0 {
			t.Fatalf("could not locate Details hint:\n%s", h.PlainText())
		}
		h.Click(detailX, detailY)
		h.ExpectText("10.0.4.18:8443: connection")
		h.ExpectText("refused")
		h.ExpectText("attempt 1: timeout")
		h.ExpectText("Show less ▴")
	})

	t.Run("CoalesceInPlaceHistoryReviewAndCustomRender", func(t *testing.T) {
		var toast matrix.ToastHandle
		inner := matrix.View(func(c *matrix.Ctx) matrix.Node {
			toast = matrix.UseToast(c)
			return matrix.HStack(
				matrix.Text("Workspace"),
				matrix.Spacer(),
				matrix.ToastTrigger(matrix.ToastTriggerProps{ID: "trig", Compact: true}),
			).Style(matrix.NewStyle().WPct(100))
		})
		h := matrixtest.Render(t, matrix.ToastProvider(matrix.ToastProviderProps{
			Position: matrix.ToastTopLeft,
		}, inner()), matrixtest.WithSize(96, 26))

		// Duplicate pushes coalesce with (2) instead of spamming identical stacked cards.
		var lastID string
		h.Root().FlushSync(func() {
			toast.Show("Saved")
			lastID = toast.Show("Saved")
		})
		h.ExpectText("Saved")
		h.ExpectText("(2)")
		if got := strings.Count(h.PlainText(), "Saved"); got != 1 {
			t.Fatalf("expected coalesced duplicate toast to appear once, got %d:\n%s", got, h.PlainText())
		}
		// ToastTopLeft anchors near top-left (top border at y=1, x<=4).
		lines := strings.Split(h.PlainText(), "\n")
		if !strings.Contains(lines[1], "╭") || matrix.StringWidth(lines[1][:strings.Index(lines[1], "╭")]) > 4 {
			t.Fatalf("expected ToastTopLeft at top-left, got:\n%s", h.PlainText())
		}
		h.Root().FlushSync(func() { toast.Dismiss(lastID) })
		if h.Contains("Saved") {
			t.Fatalf("expected Dismiss(lastID) to dismiss floating coalesced toast:\n%s", h.PlainText())
		}

		// Explicit ID updates in place without duplicating.
		h.Root().FlushSync(func() {
			toast.Push(matrix.ToastItem{ID: "job", Title: "Deploy", Message: "1/4"})
		})
		h.ExpectText("1/4")
		h.Root().FlushSync(func() {
			toast.Push(matrix.ToastItem{
				ID:      "job",
				Title:   "Deploy Failed",
				Message: "Replica 3 crashed during startup healthcheck",
				Detail:  "panic: nil pointer dereference at server.go:88",
				Level:   matrix.ToastError,
			})
		})
		h.ExpectText("Deploy Failed")
		if h.Contains("1/4") {
			t.Fatalf("expected explicit-ID update to replace previous message:\n%s", h.PlainText())
		}

		// Let the error toast auto-dismiss after its 8s error duration — then review it in Notification Center!
		h.Advance(9 * time.Second)
		if h.Contains("Deploy Failed") {
			t.Fatalf("expected Deploy Failed floating toast to auto-dismiss after 9s:\n%s", h.PlainText())
		}

		// Open Notification Center after toasts disappeared: full message, Detail, Copy, and Issues filter are available.
		h.Root().FlushSync(func() { toast.OpenCenter() })
		h.Advance(600 * time.Millisecond)
		h.ExpectText("Notifications (2)")
		h.ExpectText("Deploy Failed")
		h.ExpectText("panic: nil pointer dereference")
		h.ExpectText("at server.go:88")
		h.ExpectText("Saved")
		h.ExpectText("Issues (1)")

		// Clicking between All and Issues filter tabs must never shift either tab's position.
		locate := func(needle string) (int, int) {
			for y, ln := range strings.Split(h.PlainText(), "\n") {
				if idx := strings.Index(ln, needle); idx >= 0 {
					return matrix.StringWidth(ln[:idx]), y
				}
			}
			t.Fatalf("could not locate %q:\n%s", needle, h.PlainText())
			return -1, -1
		}
		allX0, allY0 := locate("All (2)")
		issX0, issY0 := locate("Issues (1)")
		h.Click(issX0, issY0)
		allX1, allY1 := locate("All (2)")
		issX1, issY1 := locate("Issues (1)")
		if allX1 != allX0 || allY1 != allY0 || issX1 != issX0 || issY1 != issY0 {
			t.Fatalf("switching filter tab shifted layout: All (%d,%d)->(%d,%d), Issues (%d,%d)->(%d,%d)\n%s",
				allX0, allY0, allX1, allY1, issX0, issY0, issX1, issY1, h.PlainText())
		}
		if h.Contains("Saved") {
			t.Fatalf("expected Issues filter to hide non-issue Saved notification:\n%s", h.PlainText())
		}
		h.Click(allX1, allY1)
		h.ExpectText("Saved")

		// Clear all history cleanly empties Notification Center.
		h.Root().FlushSync(func() { toast.ClearHistory() })
		h.ExpectText("No notifications")
		h.Press("esc")
		h.Advance(600 * time.Millisecond)
		if h.Contains("No notifications") {
			t.Fatalf("expected Escape to close Notification Center:\n%s", h.PlainText())
		}

		// Custom Render callback overrides floating toast presentation.
		var customToast matrix.ToastHandle
		customInner := matrix.View(func(c *matrix.Ctx) matrix.Node {
			customToast = matrix.UseToast(c)
			return matrix.Text("Main")
		})
		hc := matrixtest.Render(t, matrix.ToastProvider(matrix.ToastProviderProps{
			Render: func(it matrix.ToastItem, _ func()) matrix.Node {
				return matrix.Text("CUSTOM:" + it.Message)
			},
		}, customInner()), matrixtest.WithSize(50, 8))
		hc.Root().FlushSync(func() { customToast.Show("Hello") })
		hc.ExpectText("CUSTOM:Hello")
	})

	t.Run("KittyZeroOverlapOcclusion", func(t *testing.T) {
		kittyCaps := matrix.Capabilities{
			ColorProfile:  matrix.ProfileTrueColor,
			SyncOutput:    true,
			KittyGraphics: true,
			CellWidthPx:   10,
			CellHeightPx:  20,
			MouseSGR:      true,
		}
		sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
		sim.CellWidthPx, sim.CellHeightPx = 10, 20
		term := matrixtest.NewTerminal(60, 12)
		term.SetCapabilities(kittyCaps)

		var toast matrix.ToastHandle
		body := matrix.View(func(c *matrix.Ctx) matrix.Node {
			toast = matrix.UseToast(c)
			// Fill the viewport bottom-right with a Morph Solid button so the toast sits right on top of its Kitty strips.
			return matrix.Box(
				matrix.Props{Style: matrix.NewStyle().WPct(100).HPct(100).Justify(matrix.JustifyEnd).Align(matrix.AlignEnd).PadXY(1, 1)},
				matrix.Button(matrix.ButtonProps{
					ID:      "bg-solid",
					Label:   "Background Solid Button",
					Variant: matrix.ButtonSolid,
					Rounded: matrix.RadiusSM,
					Role:    matrix.RolePrimary,
					Style:   matrix.NewStyle().W(44),
				}),
			)
		})

		h := matrixtest.Render(t, matrix.ToastProvider(matrix.ToastProviderProps{}, body()),
			matrixtest.WithTerminal(term),
			matrixtest.WithRootOptions(matrix.WithTheme(matrix.DefaultDarkTheme())),
		)
		h.Root().FlushSync(func() {
			toast.Info("Solid", "Pulse on")
		})
		h.ExpectText("Pulse on")

		sim.Feed(term.TakeOutput())
		if err := sim.Err(); err != nil {
			t.Fatalf("KittySim error: %v", err)
		}

		// Locate exact rounded-card toast cell rectangle from top '╭'..'╮' to bottom '╰'..'╯'.
		var toastRect matrix.Rect
		screenLines := strings.Split(h.PlainText(), "\n")
		for y, line := range screenLines {
			if tl := strings.Index(line, "╭"); tl >= 0 {
				if tr := strings.Index(line, "╮"); tr > tl {
					x0 := matrix.StringWidth(line[:tl])
					x1 := matrix.StringWidth(line[:tr]) + 1
					y1 := y + 1
					for yy := y + 1; yy < len(screenLines); yy++ {
						if strings.Contains(screenLines[yy], "╰") {
							y1 = yy + 1
							break
						}
					}
					toastRect = matrix.Rect{X: x0, Y: y, W: x1 - x0, H: y1 - y}
					break
				}
			}
		}
		if toastRect.Empty() {
			t.Fatalf("could not locate toast bounds:\n%s", h.PlainText())
		}
		if overlapping := sim.PlacementsAt(toastRect); len(overlapping) != 0 {
			t.Fatalf("expected 0 Kitty placements overlapping opaque toast rect %+v, got %d: %+v", toastRect, len(overlapping), overlapping)
		}
	})
}

func TestDrawerSteadyBackdropAndEraseToEOLAlongsideKitty(t *testing.T) {
	caps := matrix.Capabilities{
		ColorProfile:  matrix.ProfileTrueColor,
		SyncOutput:    true,
		KittyGraphics: true,
		CellWidthPx:   10,
		CellHeightPx:  20,
		MouseSGR:      true,
	}
	sim := matrixtest.NewKittySim(matrixtest.KittyDialectKitty)
	sim.CellWidthPx, sim.CellHeightPx = 10, 20
	term := matrixtest.NewTerminal(80, 20)
	term.SetCapabilities(caps)

	var toast matrix.ToastHandle
	var setBgColor func(matrix.Color)
	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		toast = matrix.UseToast(c)
		bg, setBG := matrix.UseState(c, matrix.Hex("#EFF3F9"))
		setBgColor = setBG
		return matrix.Col(matrix.Props{Style: matrix.NewStyle().WPct(100).HPct(100).BGColor(bg)},
			matrix.Button(matrix.ButtonProps{ID: "top-btn", Label: "KittyButton", Variant: matrix.ButtonSolid, Rounded: matrix.RadiusSM, AutoFocus: true}),
			matrix.Text("PlainRowBelowGraphics"),
		)
	})

	h := matrixtest.Render(t, matrix.ToastProvider(matrix.ToastProviderProps{}, app()),
		matrixtest.WithTerminal(term),
		matrixtest.WithRootOptions(matrix.WithTheme(matrix.DefaultLightTheme())),
	)
	sim.Consume(t, "initial", term.TakeOutput())

	// Changing full-screen BG must still emit ESC[K (Erase to EOL) on graphics-free rows below row 0's Kitty button.
	h.Root().FlushSync(func() { setBgColor(matrix.Hex("#DCE4F2")) })
	bgDiffOut := term.TakeOutput()
	sim.Consume(t, "bg change", bgDiffOut)
	if !strings.Contains(bgDiffOut, "\x1b[K") {
		t.Fatalf("expected ESC[K on graphics-free rows despite Kitty button on top row")
	}

	// Open Notification Center drawer and verify slide-in frames do not re-upload tinted Kitty images per tick,
	// and closing keeps notification body mounted while sliding out.
	uploadsBeforeFirst := sim.Stats.Uploads
	h.Root().FlushSync(func() {
		toast.Error("AlertItem", "Persists during close slide")
		toast.OpenCenter()
	})
	sim.Consume(t, "open drawer frame 0", term.TakeOutput())
	uploadsFrame0 := sim.Stats.Uploads
	for range 20 {
		h.Advance(16 * time.Millisecond)
		sim.Consume(t, "drawer open slide", term.TakeOutput())
	}
	// First slide-in uploads the Drawer's own morph/button strips once as they enter the viewport.
	if extra := sim.Stats.Uploads - uploadsFrame0; extra > 12 {
		t.Fatalf("expected steady backdrop without per-frame Kitty uploads (before=%d frame0=%d), got %d extra uploads",
			uploadsBeforeFirst, uploadsFrame0, extra)
	}
	h.ExpectText("AlertItem")

	h.Press("esc")
	h.Advance(32 * time.Millisecond)
	sim.Consume(t, "drawer close mid-slide", term.TakeOutput())
	h.ExpectText("AlertItem")

	for range 12 {
		h.Advance(50 * time.Millisecond)
		sim.Consume(t, "drawer close settle", term.TakeOutput())
	}
	if h.Contains("Notifications (1)") || h.Contains("Clear all") {
		t.Fatalf("expected drawer content to unmount once closed:\n%s", h.PlainText())
	}

	// Open -> close -> open cycle warms both drawer strips and focus-transition tweens;
	// verify reopen does not teleport on frame 0 and a subsequent open does 0 Kitty uploads.
	for cycle := range 2 {
		uploadsBefore := sim.Stats.Uploads
		h.Root().FlushSync(func() { toast.OpenCenter() })
		sim.Consume(t, "reopen drawer frame 0", term.TakeOutput())
		// Frame 0 of reopen must start slid off-screen (not teleported to final position).
		if h.Contains("Clear all") {
			t.Fatalf("cycle %d: expected drawer to start off-screen on frame 0 before spring steps", cycle)
		}
		for range 20 {
			h.Advance(16 * time.Millisecond)
			sim.Consume(t, "drawer reopen slide", term.TakeOutput())
		}
		h.ExpectText("AlertItem")
		if cycle == 1 {
			if reopenUploads := sim.Stats.Uploads - uploadsBefore; reopenUploads != 0 {
				t.Fatalf("expected 0 Kitty uploads on cached drawer reopen, got %d", reopenUploads)
			}
		}
		h.Press("esc")
		for range 14 {
			h.Advance(50 * time.Millisecond)
			sim.Consume(t, "drawer reopen close settle", term.TakeOutput())
		}
	}
}
