package matrix_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/tests/utils"
)

func TestVirtualListFilterAndGlobalIndices(t *testing.T) {
	items := []string{"banana", "apple", "cherry", "apricot", "grape"}
	selectedIdx, activatedIdx := -1, -1
	var selectedItem, activatedItem string
	var lastFilter string

	h := utils.Render(t, m.VirtualList(m.VirtualListProps[string]{
		Items:      items,
		Filterable: true,
		AutoFocus:  true,
		OnFilterChange: func(q string) {
			lastFilter = q
		},
		OnSelect: func(i int, it string) {
			selectedIdx, selectedItem = i, it
		},
		OnActivate: func(i int, it string) {
			activatedIdx, activatedItem = i, it
		},
	}), utils.WithSize(40, 8))

	h.ExpectText("banana")
	h.ExpectText("cherry")

	// Open inline filter bar with '/' and type "ap" -> matches apple(1), apricot(3), grape(4).
	h.Press("/")
	h.Type("ap")
	if lastFilter != "ap" {
		t.Fatalf("expected OnFilterChange 'ap', got %q", lastFilter)
	}
	h.ExpectText("/ ap")
	h.ExpectText("3/5")
	h.ExpectText("apple")
	h.ExpectText("apricot")
	h.ExpectText("grape")
	if h.Contains("banana") || h.Contains("cherry") {
		t.Fatalf("non-matching items still shown:\n%s", h.PlainText())
	}

	// Verify matched runes are styled with underline.
	lines := strings.Split(h.PlainText(), "\n")
	foundUnderline := false
	for y, ln := range lines {
		if x := strings.Index(ln, "apple"); x >= 0 {
			c0 := h.Screen().At(x, y)
			c1 := h.Screen().At(x+1, y)
			c2 := h.Screen().At(x+2, y)
			if c0.Attrs.Has(m.AttrUnderline) && c1.Attrs.Has(m.AttrUnderline) && !c2.Attrs.Has(m.AttrUnderline) {
				foundUnderline = true
			}
			break
		}
	}
	if !foundUnderline {
		t.Fatalf("expected underline highlight on matched runes 'ap' of 'apple'\n%s", h.PlainText())
	}

	// Backspace edits query ("ap" -> "a"), bringing back "banana".
	h.Press("backspace")
	if lastFilter != "a" {
		t.Fatalf("expected filter 'a' after backspace, got %q", lastFilter)
	}
	h.ExpectText("banana")

	// Retype "p" and press Enter to confirm filter and focus list (does NOT activate yet).
	h.Type("p")
	h.Press("enter")
	if activatedIdx != -1 {
		t.Fatalf("confirming filter with Enter should not activate item, got %d", activatedIdx)
	}

	// Navigate filtered list with 'j' (apple->apricot, orig index 3) and activate with Enter.
	h.Press("j")
	if selectedIdx != 3 || selectedItem != "apricot" {
		t.Fatalf("expected global index 3 ('apricot'), got (%d, %q)", selectedIdx, selectedItem)
	}
	h.Press("enter")
	if activatedIdx != 3 || activatedItem != "apricot" {
		t.Fatalf("expected activated global index 3 ('apricot'), got (%d, %q)", activatedIdx, activatedItem)
	}

	// Escape clears and closes filter bar, restoring unfiltered items.
	h.Press("esc")
	if lastFilter != "" {
		t.Fatalf("expected empty filter after Esc, got %q", lastFilter)
	}
	h.ExpectText("cherry")
	if h.Contains("3/5") {
		t.Fatalf("expected filter bar closed after Esc:\n%s", h.PlainText())
	}

	// Custom FilterKey + controlled FilterText + custom RenderItem receiving original indices.
	type entry struct {
		ID   string
		Tags string
	}
	entries := []entry{
		{ID: "svc-0", Tags: "auth"},
		{ID: "svc-1", Tags: "billing"},
		{ID: "svc-2", Tags: "cache"},
	}
	query := "bill"
	var renderedIndices []int
	gotOrig := -1
	h2 := utils.Render(t, m.VirtualList(m.VirtualListProps[entry]{
		Items:      entries,
		Filterable: true,
		FilterText: &query,
		FilterKey:  func(e entry) string { return e.Tags },
		AutoFocus:  true,
		RenderItem: func(e entry, idx int, _, _ bool) m.Node {
			renderedIndices = append(renderedIndices, idx)
			return m.Text(fmt.Sprintf("%d:%s", idx, e.ID))
		},
		OnActivate: func(idx int, _ entry) { gotOrig = idx },
	}), utils.WithSize(30, 6))
	h2.ExpectText("1:svc-1")
	if h2.Contains("svc-0") || h2.Contains("svc-2") {
		t.Fatalf("unexpected entries in filtered VirtualList:\n%s", h2.PlainText())
	}
	h2.Press("enter")
	if gotOrig != 1 {
		t.Fatalf("expected controlled filtered OnActivate original index 1, got %d", gotOrig)
	}
	if len(renderedIndices) == 0 || renderedIndices[len(renderedIndices)-1] != 1 {
		t.Fatalf("expected RenderItem to receive original index 1, got %v", renderedIndices)
	}
}

func TestVirtualListInPlaceSliceMutationInvalidatesFilter(t *testing.T) {
	items := []string{"banana", "apple", "cherry"}
	query := "ap"
	makeList := func() m.Node {
		return m.VirtualList(m.VirtualListProps[string]{
			Items:      items,
			Filterable: true,
			FilterText: &query,
			AutoFocus:  true,
		})
	}

	h := utils.Render(t, makeList(), utils.WithSize(32, 6))
	h.ExpectText("apple")
	h.ExpectText("1/3")
	if h.Contains("apricot") {
		t.Fatalf("unexpected apricot before mutation:\n%s", h.PlainText())
	}

	// Mutate backing slice IN PLACE (same backing pointer and length) -> must invalidate filter cache!
	items[0] = "apricot"
	h.ReRender(makeList())
	h.ExpectText("apricot")
	h.ExpectText("apple")
	h.ExpectText("2/3")

	// Mutate previously matching item out of the filter IN PLACE -> must disappear!
	items[1] = "zebra"
	h.ReRender(makeList())
	h.ExpectText("apricot")
	h.ExpectText("1/3")
	if h.Contains("apple") {
		t.Fatalf("stale cached item 'apple' still shown after in-place slice mutation:\n%s", h.PlainText())
	}
}

func TestControlledSelectedFilteredOutDoesNotActivateRowZero(t *testing.T) {
	// 1. VirtualList: controlled Selected=0 ("apple") filtered out by query "ban" ->
	// "banana" must NOT be highlighted and pressing Enter must NOT activate row 0!
	items := []string{"apple", "banana", "cherry"}
	sel := 0
	query := "ban"
	vlActivated := -1
	vlHighlighted := false
	hVL := utils.Render(t, m.VirtualList(m.VirtualListProps[string]{
		Items:      items,
		Selected:   &sel,
		Filterable: true,
		FilterText: &query,
		AutoFocus:  true,
		RenderItem: func(it string, idx int, selected, _ bool) m.Node {
			if selected {
				vlHighlighted = true
			}
			return m.Text(fmt.Sprintf("%d:%s", idx, it))
		},
		OnActivate: func(idx int, _ string) { vlActivated = idx },
	}), utils.WithSize(32, 6))

	hVL.ExpectText("1:banana")
	if vlHighlighted {
		t.Fatal("VirtualList highlighted row 0 when controlled Selected was filtered out")
	}
	hVL.Press("enter")
	if vlActivated != -1 {
		t.Fatalf("VirtualList activated index %d on Enter when controlled Selected was filtered out", vlActivated)
	}

	// 2. Table: controlled Selected=0 ("apple") filtered out by query "ban" ->
	// "banana" must NOT be highlighted and pressing Enter must NOT activate row 0!
	type row struct{ Name string }
	rows := []row{{Name: "apple"}, {Name: "banana"}, {Name: "cherry"}}
	tblSel := 0
	tblActivated := -1
	tblHighlighted := false
	hTbl := utils.Render(t, m.Table(m.TableProps[row]{
		Rows:       rows,
		Selected:   &tblSel,
		Filterable: true,
		FilterText: &query,
		FilterKey:  func(r row) string { return r.Name },
		AutoFocus:  true,
		Columns: []m.TableColumn[row]{
			{
				Title: "Name",
				Cell: func(r row, selected bool) m.Node {
					if selected {
						tblHighlighted = true
					}
					return m.Text(r.Name)
				},
			},
		},
		OnActivate: func(idx int, _ row) { tblActivated = idx },
	}), utils.WithSize(32, 8))

	hTbl.ExpectText("banana")
	if tblHighlighted {
		t.Fatal("Table highlighted row 0 when controlled Selected was filtered out")
	}
	hTbl.Press("enter")
	if tblActivated != -1 {
		t.Fatalf("Table activated index %d on Enter when controlled Selected was filtered out", tblActivated)
	}
}

func TestTableFilterSortAndGlobalIndices(t *testing.T) {
	type item struct {
		Name  string
		Score int
	}
	rows := []item{
		{Name: "zeta", Score: 30},   // 0
		{Name: "alpha", Score: 90},  // 1
		{Name: "alpine", Score: 10}, // 2
		{Name: "beta", Score: 50},   // 3
	}
	selIdx, actIdx := -1, -1
	var actName string

	h := utils.Render(t, m.Table(m.TableProps[item]{
		Rows:       rows,
		Filterable: true,
		FilterKey:  func(r item) string { return r.Name },
		AutoFocus:  true,
		Columns: []m.TableColumn[item]{
			{Title: "Name", Width: 12, Cell: func(r item, _ bool) m.Node { return m.Text(r.Name) }},
			{
				Title:   "Score",
				Width:   10,
				Compare: m.CompareOrdered(func(r item) int { return r.Score }),
				Cell:    func(r item, _ bool) m.Node { return m.Text(fmt.Sprintf("%d", r.Score)) },
			},
		},
		OnSelect:   func(i int, _ item) { selIdx = i },
		OnActivate: func(i int, r item) { actIdx, actName = i, r.Name },
	}), utils.WithSize(40, 10))

	// Sort by Score ascending via header click.
	for y, ln := range strings.Split(h.PlainText(), "\n") {
		if x := strings.Index(ln, "Score"); x >= 0 {
			h.Click(m.StringWidth(ln[:x]), y)
			break
		}
	}

	// Filter with '/' -> "alp" -> matches alpine(Score 10, orig 2) then alpha(Score 90, orig 1).
	h.Press("/")
	h.Type("alp")
	h.Press("enter")
	h.ExpectText("2/4")
	h.ExpectText("alpine")
	h.ExpectText("alpha")
	if h.Contains("zeta") || h.Contains("beta") {
		t.Fatalf("unexpected rows visible while filtered:\n%s", h.PlainText())
	}

	// Row 0 in filtered+sorted view is alpine (original index 2).
	h.Press("enter")
	if actIdx != 2 || actName != "alpine" {
		t.Fatalf("expected original index 2 ('alpine'), got (%d, %q)\n%s", actIdx, actName, h.PlainText())
	}

	// Move down to row 1 (alpha, original index 1) and activate.
	h.Press("down")
	h.Press("enter")
	if selIdx != 1 || actIdx != 1 || actName != "alpha" {
		t.Fatalf("expected original index 1 ('alpha'), got sel=%d act=(%d, %q)", selIdx, actIdx, actName)
	}

	// Escape clears filter and restores all rows.
	h.Press("esc")
	h.ExpectText("zeta")
	h.ExpectText("beta")
}

func TestTableBorderedInteractiveAndStatic(t *testing.T) {
	type svc struct {
		Name  string
		State string
	}
	rows := []svc{
		{Name: "api", State: "healthy"},
		{Name: "web", State: "ready"},
	}
	makeTable := func(onActivate func(int, svc)) m.Node {
		return m.Table(m.TableProps[svc]{
			Rows:       rows,
			Bordered:   true,
			Filterable: true,
			FilterKey:  func(s svc) string { return s.Name },
			AutoFocus:  true,
			Columns: []m.TableColumn[svc]{
				{Title: "Service", Width: 10, Cell: func(s svc, _ bool) m.Node { return m.Text(s.Name) }},
				{Title: "State", Cell: func(s svc, _ bool) m.Node { return m.Text(s.State) }},
			},
			OnActivate: onActivate,
		})
	}

	// 1. Static one-shot RenderString (Plain + TrueColor).
	plain := m.RenderString(makeTable(nil), m.WithWindowSize(34, 0), m.WithColorProfile(m.ProfilePlain))
	if strings.Contains(plain, "\x1b[") {
		t.Fatalf("ProfilePlain should emit no ANSI escapes:\n%q", plain)
	}
	for _, want := range []string{"┌", "┬", "┐", "├", "┼", "┤", "└", "┴", "┘", "│", "Service", "State", "api", "healthy", "web", "ready"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("bordered RenderString missing %q:\n%s", want, plain)
		}
	}
	// Verify vertical divider alignment across top, header, mid, body, bottom rules.
	plainLines := strings.Split(strings.TrimRight(plain, "\n"), "\n")
	if len(plainLines) < 6 {
		t.Fatalf("expected at least 6 lines in bordered table, got %d:\n%s", len(plainLines), plain)
	}
	topJoinCol := m.StringWidth(strings.Split(plainLines[0], "┬")[0])
	midJoinCol := m.StringWidth(strings.Split(plainLines[2], "┼")[0])
	botJoinCol := m.StringWidth(strings.Split(plainLines[len(plainLines)-1], "┴")[0])
	if topJoinCol != midJoinCol || topJoinCol != botJoinCol {
		t.Fatalf("misaligned bordered table dividers top=%d mid=%d bot=%d:\n%s", topJoinCol, midJoinCol, botJoinCol, plain)
	}

	colored := m.RenderString(makeTable(nil), m.WithWindowSize(34, 0), m.WithColorProfile(m.ProfileTrueColor))
	if !strings.Contains(colored, "\x1b[") || !strings.Contains(colored, "┌") {
		t.Fatalf("expected ANSI-styled bordered table:\n%q", colored)
	}

	// 2. Interactive navigation + filtering on bordered Table.
	activated := -1
	h := utils.Render(t, makeTable(func(i int, _ svc) { activated = i }), utils.WithSize(36, 10))
	h.ExpectText("┌")
	h.ExpectText("└")
	h.Press("down")
	h.Press("enter")
	if activated != 1 {
		t.Fatalf("expected bordered table activation at index 1, got %d", activated)
	}
	h.Press("/")
	h.Type("web")
	h.Press("enter")
	h.ExpectText("1/2")
	h.Press("enter")
	if activated != 1 {
		t.Fatalf("expected filtered bordered table activation at original index 1, got %d", activated)
	}
}

func TestTableBorderedNarrowContainerAndResize(t *testing.T) {
	type rec struct{ A, B, C, D string }
	rows := []rec{
		{A: "A1", B: "B2", C: "C3", D: "D4"},
		{A: "X9", B: "Y8", C: "Z7", D: "W6"},
	}
	makeNarrow := func(containerW int) m.Node {
		return m.Box(m.Props{Style: m.NewStyle().W(containerW).H(8)},
			m.Table(m.TableProps[rec]{
				Rows:     rows,
				Bordered: true,
				Columns: []m.TableColumn[rec]{
					{Title: "C1", Cell: func(r rec, _ bool) m.Node { return m.Text(r.A) }},
					{Title: "C2", Cell: func(r rec, _ bool) m.Node { return m.Text(r.B) }},
					{Title: "C3", Cell: func(r rec, _ bool) m.Node { return m.Text(r.C) }},
					{Title: "C4", Cell: func(r rec, _ bool) m.Node { return m.Text(r.D) }},
				},
			}),
		)
	}

	// 20 cols with 4 columns inside a wider 60-col viewport: column content must NOT collapse/vanish.
	h := utils.Render(t, makeNarrow(20), utils.WithSize(60, 10))
	for _, want := range []string{"A1", "B2", "C3", "D4", "X9", "Y8", "Z7", "W6"} {
		h.ExpectText(want)
	}
	lines := strings.Split(h.PlainText(), "\n")
	if len(lines) < 6 {
		t.Fatalf("expected bordered table rows:\n%s", h.PlainText())
	}
	if w := m.StringWidth(strings.TrimRight(lines[0], " ")); w > 20 {
		t.Fatalf("narrow bordered table overflowed 20-col container (width=%d):\n%s", w, h.PlainText())
	}

	// Resizing container wider after Frame 1 recalculates column widths cleanly.
	h.ReRender(makeNarrow(44))
	h.Flush()
	wideLines := strings.Split(h.PlainText(), "\n")
	wideTop := strings.TrimRight(wideLines[0], " ")
	if w := m.StringWidth(wideTop); w < 40 || w > 44 {
		t.Fatalf("expected resized bordered table top rule ~44 cols, got %d:\n%s", w, h.PlainText())
	}
	if strings.Count(wideTop, "┬") != 3 || !strings.HasSuffix(wideTop, "┐") {
		t.Fatalf("malformed resized top border rule %q:\n%s", wideTop, h.PlainText())
	}
}

func TestTreeConnectorsIconsScrollOffAndRenderNode(t *testing.T) {
	roots := []m.TreeNode{
		{
			ID: "src", Label: "src", Expanded: true,
			Children: []m.TreeNode{
				{
					ID: "pkg", Label: "pkg", Expanded: true,
					Children: []m.TreeNode{
						{ID: "a", Label: "a.go"},
						{ID: "b", Label: "b.go"},
					},
				},
				{ID: "main", Label: "main.go"},
			},
		},
	}

	// Single connectors (├── / └── / │) + custom OpenIcon / ClosedIcon.
	hDef := utils.Render(t, m.Tree(m.TreeProps{
		Roots:      roots,
		Connectors: m.BorderSingle,
		OpenIcon:   "[-]",
		ClosedIcon: "[+]",
		AutoFocus:  true,
	}), utils.WithSize(32, 8))
	hDef.ExpectText("[-] src")
	hDef.ExpectText("├── [-] pkg")
	hDef.ExpectText("│   ├── a.go")
	hDef.ExpectText("│   └── b.go")
	hDef.ExpectText("└── main.go")
	// Collapse root with Left arrow -> should display ClosedIcon.
	hDef.Press("left")
	hDef.ExpectText("[+] src")

	// Rounded connectors (├── / ╰── / │) + custom RenderNode.
	hRnd := utils.Render(t, m.Tree(m.TreeProps{
		Roots:      roots,
		Connectors: m.BorderRounded,
		AutoFocus:  true,
		RenderNode: func(n m.TreeNode, selected, focused bool) m.Node {
			tag := ""
			if selected && focused {
				tag = " *"
			}
			return m.Text(n.Label + tag)
		},
	}), utils.WithSize(32, 8))
	hRnd.ExpectText("src *")
	hRnd.ExpectText("├── ▾ pkg")
	hRnd.ExpectText("│   ╰── b.go")
	hRnd.ExpectText("╰── main.go")

	// ScrollOff keeps vertical context rows around selection.
	many := make([]m.TreeNode, 20)
	for i := range many {
		many[i] = m.TreeNode{ID: fmt.Sprintf("n%02d", i), Label: fmt.Sprintf("node-%02d", i)}
	}
	hOff := utils.Render(t, m.Tree(m.TreeProps{
		Roots:     many,
		ScrollOff: 2,
		AutoFocus: true,
	}), utils.WithSize(24, 7))
	// Viewport height is 7 (initially nodes 00..06). Move down 5 times to node-05:
	// with ScrollOff=2, node-07 MUST already be revealed below node-05!
	for range 5 {
		hOff.Press("down")
	}
	hOff.ExpectText("node-05")
	hOff.ExpectText("node-07")
	if hOff.Contains("node-00") {
		t.Fatalf("expected viewport to scroll down with ScrollOff=2:\n%s", hOff.PlainText())
	}
	// Jump to end (node-19), then move up 5 times to node-14:
	// with ScrollOff=2, node-12 MUST be revealed above node-14!
	hOff.Press("end")
	for range 5 {
		hOff.Press("up")
	}
	hOff.ExpectText("node-14")
	hOff.ExpectText("node-12")
}

func TestHelpBarExpandable(t *testing.T) {
	hits := map[string]int{}
	cmds := []m.CommandItem{
		m.Command("up", "Move Up", func() { hits["up"]++ }, "k").WithCategory("Navigation"),
		m.Command("down", "Move Down", func() { hits["down"]++ }, "j").WithCategory("Navigation"),
		m.Command("save", "Save File", func() { hits["save"]++ }, "ctrl+s").WithCategory("Actions"),
		m.Command("quit", "Quit App", func() { hits["quit"]++ }, "q"), // uncategorized -> "General"
	}

	var expandedStates []bool
	h := utils.Render(t, m.Col(m.Props{Style: m.NewStyle().WPct(100)},
		m.HelpBar(cmds, m.HelpBarProps{
			Expandable: true,
			OnExpandedChange: func(open bool) {
				expandedStates = append(expandedStates, open)
			},
		}),
	), utils.WithSize(72, 10))

	// Initially collapsed: '?' toggle chip visible, category headings NOT visible.
	h.ExpectText("?")
	if h.Contains("Navigation") || h.Contains("General") {
		t.Fatalf("expected collapsed HelpBar initially:\n%s", h.PlainText())
	}

	// Click '?' chip to expand multi-column categorized full-help panel.
	firstLine := strings.Split(h.PlainText(), "\n")[0]
	qx := strings.LastIndex(firstLine, "?")
	if qx < 0 {
		t.Fatalf("could not locate '?' chip:\n%s", h.PlainText())
	}
	h.Click(m.StringWidth(firstLine[:qx]), 0)
	h.ExpectText("Navigation")
	h.ExpectText("Actions")
	h.ExpectText("General")
	h.ExpectText("Quit App")
	if len(expandedStates) != 1 || !expandedStates[0] {
		t.Fatalf("expected OnExpandedChange(true), got %v", expandedStates)
	}

	// Clicking a shortcut inside the expanded panel invokes its action!
	clicked := false
	for y, ln := range strings.Split(h.PlainText(), "\n") {
		if y == 0 {
			continue
		}
		if x := strings.Index(ln, "Save File"); x >= 0 {
			h.Click(m.StringWidth(ln[:x]), y)
			clicked = true
			break
		}
	}
	if !clicked || hits["save"] != 1 {
		t.Fatalf("expected clicking 'Save File' in expanded help panel to invoke action, hits=%v\n%s", hits, h.PlainText())
	}

	// Pressing '?' key collapses it back.
	h.Press("?")
	if h.Contains("Navigation") || h.Contains("General") {
		t.Fatalf("expected HelpBar collapsed after '?' key:\n%s", h.PlainText())
	}
	if len(expandedStates) != 2 || expandedStates[1] {
		t.Fatalf("expected OnExpandedChange(false), got %v", expandedStates)
	}
}

func TestScrollViewHorizontalScroll(t *testing.T) {
	wideLine := "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var lastOff m.ScrollOffset

	h := utils.Render(t, m.ScrollView(m.ScrollViewProps{
		ID:             "hscroll",
		Focusable:      true,
		AutoFocus:      true,
		HorizontalStep: 5,
		HideScrollbar:  true,
		OnScroll:       func(off m.ScrollOffset) { lastOff = off },
	}, m.Text(wideLine, m.NewStyle().W(len(wideLine)).NoWrapText().Fixed())), utils.WithSize(16, 4))

	h.ExpectText("0123456789abcdef")

	// Right arrow scrolls horizontally by HorizontalStep (5).
	h.Press("right")
	if lastOff.X != 5 {
		t.Fatalf("expected ScrollOffset.X=5 after Right, got %+v", lastOff)
	}
	h.ExpectText("56789abcdefghijk")

	// Shift+WheelDown scrolls right by 5 more (X=10).
	h.Dispatch(m.MouseEvent{X: 4, Y: 1, Action: m.MouseWheelDown, Mod: m.ModShift})
	if lastOff.X != 10 {
		t.Fatalf("expected ScrollOffset.X=10 after Shift+WheelDown, got %+v", lastOff)
	}
	h.ExpectText("abcdefghijklmnop")

	// Shift+WheelUp scrolls left by 5 (X=5).
	h.Dispatch(m.MouseEvent{X: 4, Y: 1, Action: m.MouseWheelUp, Mod: m.ModShift})
	if lastOff.X != 5 {
		t.Fatalf("expected ScrollOffset.X=5 after Shift+WheelUp, got %+v", lastOff)
	}

	// Left arrow returns to X=0.
	h.Press("left")
	if lastOff.X != 0 {
		t.Fatalf("expected ScrollOffset.X=0 after Left, got %+v", lastOff)
	}
	h.ExpectText("0123456789abcdef")

	// Default HorizontalStep (0 -> 4).
	var defOff m.ScrollOffset
	hDef := utils.Render(t, m.ScrollView(m.ScrollViewProps{
		Focusable:     true,
		AutoFocus:     true,
		HideScrollbar: true,
		OnScroll:      func(off m.ScrollOffset) { defOff = off },
	}, m.Text(wideLine, m.NewStyle().W(len(wideLine)).NoWrapText().Fixed())), utils.WithSize(16, 4))
	hDef.Press("right")
	if defOff.X != 4 {
		t.Fatalf("expected default HorizontalStep=4, got %+v", defOff)
	}

	// Content fitting within width does not scroll horizontally.
	var fitOff m.ScrollOffset
	hFit := utils.Render(t, m.ScrollView(m.ScrollViewProps{
		Focusable:     true,
		AutoFocus:     true,
		HideScrollbar: true,
		OnScroll:      func(off m.ScrollOffset) { fitOff = off },
	}, m.Text("short")), utils.WithSize(16, 4))
	hFit.Press("right")
	if fitOff.X != 0 {
		t.Fatalf("expected no horizontal scroll when content fits, got %+v", fitOff)
	}
}

func TestStreamANSISoftWrapGutterSearchAndHighlights(t *testing.T) {
	// 1. ANSI parsing + custom Highlights + LeftGutter.
	ansiLines := []string{
		"\x1b[1;38;2;220;40;60mERROR\x1b[0m disk full on /var",
		"\x1b[38;2;40;200;120mINFO\x1b[0m  service healthy",
		"WARN  retry attempt 3",
	}
	hANSI := utils.Render(t, m.Stream(m.StreamProps{
		Lines:     ansiLines,
		ANSI:      true,
		AutoFocus: true,
		LeftGutter: func(line int) m.Node {
			return m.Text(fmt.Sprintf("%2d│ ", line+1), m.NewStyle().Fixed())
		},
		Highlights: func(line int, text string) []m.StyleRange {
			if idx := strings.Index(text, "/var"); idx >= 0 {
				return []m.StyleRange{{Start: idx, End: idx + 4, Style: m.NewStyle().Underline()}}
			}
			return nil
		},
	}), utils.WithSize(40, 5))

	if strings.Contains(hANSI.PlainText(), "\x1b") || strings.Contains(hANSI.PlainText(), "38;2") {
		t.Fatalf("ANSI escapes leaked literally:\n%s", hANSI.PlainText())
	}
	hANSI.ExpectText(" 1│ ERROR disk full on /var")
	hANSI.ExpectText(" 2│ INFO  service healthy")
	hANSI.ExpectText(" 3│ WARN  retry attempt 3")

	// Verify ANSI RGB color & bold on "ERROR" and custom underline highlight on "/var".
	row0 := strings.Split(hANSI.PlainText(), "\n")[0]
	errX := m.StringWidth(row0[:strings.Index(row0, "ERROR")])
	errCell := hANSI.Screen().At(errX, 0)
	if !errCell.Attrs.Has(m.AttrBold) || errCell.FG != m.RGB(220, 40, 60) {
		t.Fatalf("expected bold RGB(220,40,60) on ANSI ERROR, got FG=%v Attrs=%v", errCell.FG, errCell.Attrs)
	}
	varX := m.StringWidth(row0[:strings.Index(row0, "/var")])
	if !hANSI.Screen().At(varX, 0).Attrs.Has(m.AttrUnderline) {
		t.Fatalf("expected custom Highlights underline on '/var'")
	}

	// 2. SoftWrap wraps long lines across multiple visual rows with clean gutter continuation.
	hWrap := utils.Render(t, m.Stream(m.StreamProps{
		Lines:    []string{"alpha bravo charlie delta echo foxtrot"},
		SoftWrap: true,
		LeftGutter: func(line int) m.Node {
			return m.Text(fmt.Sprintf("%d ", line+1), m.NewStyle().Fixed())
		},
	}), utils.WithSize(18, 5))
	hWrap.ExpectText("1 alpha")
	hWrap.ExpectText("foxtrot")
	wrapLines := strings.Split(hWrap.PlainText(), "\n")
	if strings.Contains(wrapLines[0], "foxtrot") {
		t.Fatalf("expected line to wrap across multiple rows:\n%s", hWrap.PlainText())
	}
	if strings.HasPrefix(wrapLines[1], "1 ") {
		t.Fatalf("expected blank continuation gutter on wrapped row 1:\n%s", hWrap.PlainText())
	}

	// 3. Searchable: '/' search bar, StyleRanges match highlight, n/N next/prev jump + wrap-around, Esc clear.
	logLines := []string{
		"00 start",
		"01 err: disk io",
		"02 ok",
		"03 ok",
		"04 ok",
		"05 err: timeout",
		"06 ok",
		"07 ok",
		"08 err: closed",
		"09 done",
	}
	var selFirst, selLast int
	hSearch := utils.Render(t, m.Stream(m.StreamProps{
		Lines:      logLines,
		Searchable: true,
		AutoFocus:  true,
		OnSelect:   func(first, last int) { selFirst, selLast = first, last },
	}), utils.WithSize(32, 5))

	// FollowEnd initially shows bottom lines ("09 done").
	hSearch.ExpectText("09 done")

	// Open search bar, search "err", press Enter -> jumps to first match (line 1).
	hSearch.Press("/")
	hSearch.Type("err")
	hSearch.Press("enter")
	hSearch.ExpectText("01 err: disk io")
	hSearch.ExpectText("1/3")
	if selFirst != 1 || selLast != 1 {
		t.Fatalf("expected jump to match line 1, got [%d,%d]", selFirst, selLast)
	}
	// Verify match highlighting via StyleRanges (bold + distinct BG on "err").
	for y, ln := range strings.Split(hSearch.PlainText(), "\n") {
		if y == 0 {
			continue // search bar
		}
		if idx := strings.Index(ln, "err"); idx >= 0 {
			cell := hSearch.Screen().At(m.StringWidth(ln[:idx]), y)
			if !cell.Attrs.Has(m.AttrBold) || !cell.BG.IsSet() {
				t.Fatalf("expected highlighted match cell on 'err', got %+v", cell)
			}
			break
		}
	}

	// 'n' jumps to line 5 (2/3), 'n' -> line 8 (3/3), 'n' -> wraps to line 1 (1/3).
	hSearch.Press("n")
	hSearch.ExpectText("05 err: timeout")
	hSearch.ExpectText("2/3")
	if selFirst != 5 {
		t.Fatalf("expected line 5 on 'n', got %d", selFirst)
	}
	hSearch.Press("n")
	hSearch.ExpectText("08 err: closed")
	hSearch.ExpectText("3/3")
	if selFirst != 8 {
		t.Fatalf("expected line 8 on second 'n', got %d", selFirst)
	}
	hSearch.Press("n")
	hSearch.ExpectText("01 err: disk io")
	hSearch.ExpectText("1/3")
	if selFirst != 1 {
		t.Fatalf("expected wrap to line 1 on third 'n', got %d", selFirst)
	}

	// 'N' jumps backwards (wraps to line 8, then line 5).
	hSearch.Press("N")
	hSearch.ExpectText("08 err: closed")
	hSearch.ExpectText("3/3")
	if selFirst != 8 {
		t.Fatalf("expected wrap backward to line 8 on 'N', got %d", selFirst)
	}
	hSearch.Press("N")
	hSearch.ExpectText("05 err: timeout")
	hSearch.ExpectText("2/3")

	// Esc clears search query and hides search bar.
	hSearch.Press("esc")
	if hSearch.Contains("2/3") || hSearch.Contains("/ err") {
		t.Fatalf("expected search bar closed after Esc:\n%s", hSearch.PlainText())
	}

	// 4. DefaultSearchQuery + ANSI combined.
	hCombo := utils.Render(t, m.Stream(m.StreamProps{
		Lines:              []string{"\x1b[32mREADY\x1b[0m port 8080", "idle"},
		ANSI:               true,
		DefaultSearchQuery: "8080",
	}), utils.WithSize(30, 4))
	hCombo.ExpectText("READY port 8080")
	hCombo.ExpectText("1 matches")
}

func TestStreamRegressionsSoftWrapANSICopyBlurAndPlainLines(t *testing.T) {
	// 1. SoftWrap + ANSI + Highlights renders exact wrapped rows without divergence and preserves RGB colors.
	var copied string
	h := utils.Render(t, m.Stream(m.StreamProps{
		Lines: []string{
			"\x1b[38;2;220;60;60malpha bravo\x1b[0m \x1b[38;2;40;200;120mcharlie delta\x1b[0m",
			"\x1b[1;38;2;100;160;255msecond\x1b[0m line",
		},
		ANSI:      true,
		SoftWrap:  true,
		AutoFocus: true,
		Highlights: func(_ int, text string) []m.StyleRange {
			if idx := strings.Index(text, "charlie"); idx >= 0 {
				return []m.StyleRange{{Start: idx, End: idx + len("charlie"), Style: m.NewStyle().Underline()}}
			}
			return nil
		},
		OnCopy: func(s string) { copied = s },
	}), utils.WithSize(16, 6))

	h.ExpectText("alpha bravo")
	h.ExpectText("charlie delta")
	h.ExpectText("second line")
	if strings.Contains(h.PlainText(), "\x1b") {
		t.Fatalf("ANSI escapes leaked in SoftWrap+ANSI stream:\n%s", h.PlainText())
	}
	// Verify wrapped row keeps ANSI green color AND Highlights underline on "charlie".
	for y, ln := range strings.Split(h.PlainText(), "\n") {
		if x := strings.Index(ln, "charlie"); x >= 0 {
			c := h.Screen().At(m.StringWidth(ln[:x]), y)
			if c.FG != m.RGB(40, 200, 120) || !c.Attrs.Has(m.AttrUnderline) {
				t.Fatalf("expected green+underline on wrapped 'charlie', got FG=%v Attrs=%v", c.FG, c.Attrs)
			}
			break
		}
	}

	// 2. 'y' copy strips ANSI escapes when ANSI: true.
	h.Press("home")
	h.Press("y")
	if copied != "alpha bravo charlie delta" {
		t.Fatalf("'y' copy on ANSI stream = %q, want plain %q", copied, "alpha bravo charlie delta")
	}
	if strings.Contains(copied, "\x1b") {
		t.Fatalf("'y' copy leaked ANSI escape codes: %q", copied)
	}

	// 3. Search bar closes cleanly on blur via Tab and explicit Blur().
	hBlur := utils.Render(t, m.VStack(
		m.Stream(m.StreamProps{
			ID:         "log-stream",
			Lines:      []string{"line one", "line two"},
			Searchable: true,
			AutoFocus:  true,
			Style:      m.NewStyle().H(4),
		}),
		m.Button(m.ButtonProps{ID: "after-stream", Label: "Next", Compact: true}),
	), utils.WithSize(36, 8))

	hBlur.Press("/")
	hBlur.ExpectText("Search…")
	hBlur.Press("tab")
	if got := hBlur.Root().ActiveFocusID(); got != "after-stream" {
		t.Fatalf("Tab from Stream search bar focused %q, want after-stream", got)
	}
	if hBlur.Contains("Search…") {
		t.Fatalf("empty Stream search bar remained open after Tab blur:\n%s", hBlur.PlainText())
	}

	// Re-focus stream, open search bar, then Blur() -> must exit editing & close empty bar.
	hBlur.Root().SetFocus("log-stream")
	hBlur.Flush()
	hBlur.Press("/")
	hBlur.ExpectText("Search…")
	hBlur.Root().Blur()
	hBlur.Flush()
	if hBlur.Contains("Search…") {
		t.Fatalf("empty Stream search bar remained open after Root.Blur():\n%s", hBlur.PlainText())
	}

	// 4. Plain Stream without legacy "  " splitter renders two-space lines verbatim with uniform FG.
	th := m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, RenderMode: m.RenderText, DisableMotion: true})
	hPlain := utils.Render(t, m.Stream(m.StreamProps{
		Lines: []string{"prefix  middle  suffix", "tail"},
	}), utils.WithSize(36, 4), utils.WithRootOptions(m.WithTheme(th)))
	hPlain.ExpectText("prefix  middle  suffix")
	row0 := strings.Split(hPlain.PlainText(), "\n")[0]
	pX := strings.Index(row0, "prefix")
	mX := strings.Index(row0, "middle")
	if pX < 0 || mX < 0 {
		t.Fatalf("expected plain line intact:\n%s", hPlain.PlainText())
	}
	if hPlain.Screen().At(pX, 0).FG != hPlain.Screen().At(mX, 0).FG {
		t.Fatalf("plain Stream split/recolored around '  ': prefix FG=%v middle FG=%v",
			hPlain.Screen().At(pX, 0).FG, hPlain.Screen().At(mX, 0).FG)
	}
}

func TestDataWidgetsDoNotSwallowAltArrowSpatialNav(t *testing.T) {
	type row struct{ Name string }

	cases := []struct {
		name      string
		focusID   string
		direction string
		layout    func(neighbor m.Node) m.Node
	}{
		{
			name:      "VirtualList",
			focusID:   "vl",
			direction: "alt+right",
			layout: func(neighbor m.Node) m.Node {
				return m.HStack(
					m.VirtualList(m.VirtualListProps[string]{
						ID:        "vl",
						Items:     []string{"one", "two", "three"},
						AutoFocus: true,
						Style:     m.NewStyle().W(24).H(6),
					}),
					neighbor,
				).Gap(2)
			},
		},
		{
			name:      "Table",
			focusID:   "tbl",
			direction: "alt+right",
			layout: func(neighbor m.Node) m.Node {
				return m.HStack(
					m.Table(m.TableProps[row]{
						ID:        "tbl",
						Rows:      []row{{Name: "alpha"}, {Name: "beta"}},
						AutoFocus: true,
						Style:     m.NewStyle().W(24).H(8),
						Columns: []m.TableColumn[row]{
							{Title: "Name", Cell: func(r row, _ bool) m.Node { return m.Text(r.Name) }},
						},
					}),
					neighbor,
				).Gap(2)
			},
		},
		{
			name:      "Tree",
			focusID:   "tr",
			direction: "alt+right",
			layout: func(neighbor m.Node) m.Node {
				return m.HStack(
					m.Tree(m.TreeProps{
						ID:        "tr",
						AutoFocus: true,
						Style:     m.NewStyle().W(24).H(6),
						Roots: []m.TreeNode{
							{ID: "r", Label: "root", Expanded: true, Children: []m.TreeNode{{ID: "c", Label: "child"}}},
						},
					}),
					neighbor,
				).Gap(2)
			},
		},
		{
			name:      "Stream",
			focusID:   "st",
			direction: "alt+right",
			layout: func(neighbor m.Node) m.Node {
				return m.HStack(
					m.Stream(m.StreamProps{
						ID:        "st",
						Lines:     []string{"log a", "log b"},
						AutoFocus: true,
						Style:     m.NewStyle().W(24).H(6),
					}),
					neighbor,
				).Gap(2)
			},
		},
		{
			name:      "Tabs",
			focusID:   "tabs-tab-a",
			direction: "alt+down",
			layout: func(neighbor m.Node) m.Node {
				return m.VStack(
					m.Tabs(m.TabsProps{
						ID: "tabs",
						Items: []m.TabItem{
							{ID: "a", Label: "TabA", Content: m.Text("BodyA")},
							{ID: "b", Label: "TabB", Content: m.Text("BodyB")},
						},
					}),
					neighbor,
				).Gap(1)
			},
		},
		{
			name:      "ScrollView",
			focusID:   "sv",
			direction: "alt+right",
			layout: func(neighbor m.Node) m.Node {
				return m.HStack(
					m.ScrollView(m.ScrollViewProps{
						ID:        "sv",
						Focusable: true,
						AutoFocus: true,
						Style:     m.NewStyle().W(20).H(5),
					}, m.Text(strings.Repeat("0123456789", 6), m.NewStyle().W(60).NoWrapText().Fixed())),
					neighbor,
				).Gap(2)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			neighbor := m.Button(m.ButtonProps{ID: "neighbor", Label: "Target", Compact: true})
			h := utils.Render(t, tc.layout(neighbor), utils.WithSize(60, 14), utils.WithRootOptions(m.WithSpatialNavigation()))
			if tc.name == "Tabs" {
				h.Root().SetFocus(tc.focusID)
				h.Flush()
			}
			if got := h.Root().ActiveFocusID(); got != tc.focusID {
				t.Fatalf("%s initial focus = %q, want %q", tc.name, got, tc.focusID)
			}
			h.Press(tc.direction)
			if got := h.Root().ActiveFocusID(); got != "neighbor" {
				t.Fatalf("%s swallowed %s spatial navigation: focus stayed %q, want neighbor", tc.name, tc.direction, got)
			}
		})
	}
}

func TestSpinnerPresetsAndCustomFrames(t *testing.T) {
	presets := []struct {
		name   string
		kind   m.SpinnerKind
		frame0 string
		frame1 string
	}{
		{"Dot", m.SpinnerDot, "⠋", "⠙"},
		{"Line", m.SpinnerLine, "|", "/"},
		{"MiniDot", m.SpinnerMiniDot, "⠋", "⠙"},
		{"Pulse", m.SpinnerPulse, "█", "▓"},
		{"Points", m.SpinnerPoints, "∙∙∙", "●∙∙"},
		{"Meter", m.SpinnerMeter, "▱▱▱", "▰▱▱"},
		{"Ellipsis", m.SpinnerEllipsis, "", "."},
		{"Globe", m.SpinnerGlobe, "🌍", "🌎"},
		{"Moon", m.SpinnerMoon, "🌑", "🌒"},
		{"Jump", m.SpinnerJump, "⢄", "⢂"},
	}
	for _, p := range presets {
		t.Run(p.name, func(t *testing.T) {
			h := utils.Render(t, m.Spinner(m.SpinnerProps{
				Label:    p.name,
				Kind:     p.kind,
				Interval: 50 * time.Millisecond,
			}), utils.WithSize(24, 2))
			h.ExpectText(p.name)
			if p.frame0 != "" {
				h.ExpectText(p.frame0)
			}
			h.Advance(50 * time.Millisecond)
			h.ExpectText(p.frame1)
		})
	}

	// Custom Frames override Kind.
	hCustom := utils.Render(t, m.Spinner(m.SpinnerProps{
		Label:    "Custom",
		Kind:     m.SpinnerLine,
		Frames:   []string{"[1]", "[2]"},
		Interval: 50 * time.Millisecond,
	}), utils.WithSize(24, 2))
	hCustom.ExpectText("[1] Custom")
	hCustom.Advance(50 * time.Millisecond)
	hCustom.ExpectText("[2] Custom")
}

func TestCountdownAndStopwatchHooks(t *testing.T) {
	// 1. UseCountdown hook: ticking, pause/resume, timeout, and reset.
	var (
		gotRem     time.Duration
		gotTimeout bool
		resetCD    func()
		setRunCD   func(bool)
	)
	cdView := m.View(func(c *m.Ctx) m.Node {
		run, setRun := m.UseState(c, true)
		setRunCD = setRun
		rem, timedOut, reset := m.UseCountdown(c, 500*time.Millisecond, run, 100*time.Millisecond)
		gotRem, gotTimeout, resetCD = rem, timedOut, reset
		return m.Text(fmt.Sprintf("%v:%v", rem, timedOut))
	})
	hCD := utils.Render(t, cdView(), utils.WithSize(30, 2))
	if gotRem != 500*time.Millisecond || gotTimeout {
		t.Fatalf("initial countdown = (%v, %v)", gotRem, gotTimeout)
	}
	hCD.Advance(200 * time.Millisecond)
	if gotRem != 300*time.Millisecond || gotTimeout {
		t.Fatalf("after 200ms countdown = (%v, %v)", gotRem, gotTimeout)
	}
	// Pause for 1s: remaining must NOT decrease.
	setRunCD(false)
	hCD.Flush()
	hCD.Advance(time.Second)
	if gotRem != 300*time.Millisecond || gotTimeout {
		t.Fatalf("while paused countdown changed: (%v, %v)", gotRem, gotTimeout)
	}
	// Resume and finish countdown.
	setRunCD(true)
	hCD.Flush()
	hCD.Advance(300 * time.Millisecond)
	if gotRem != 0 || !gotTimeout {
		t.Fatalf("expected timed out countdown (0, true), got (%v, %v)", gotRem, gotTimeout)
	}
	// Reset restores duration and clears timedOut.
	resetCD()
	hCD.Flush()
	if gotRem != 500*time.Millisecond || gotTimeout {
		t.Fatalf("expected reset countdown (500ms, false), got (%v, %v)", gotRem, gotTimeout)
	}

	// 2. UseStopwatch hook: ticking, pause/resume, and reset.
	var (
		gotElapsed time.Duration
		resetSW    func()
		setRunSW   func(bool)
	)
	swView := m.View(func(c *m.Ctx) m.Node {
		run, setRun := m.UseState(c, true)
		setRunSW = setRun
		el, reset := m.UseStopwatch(c, run, 100*time.Millisecond)
		gotElapsed, resetSW = el, reset
		return m.Text(el.String())
	})
	hSW := utils.Render(t, swView(), utils.WithSize(24, 2))
	hSW.Advance(300 * time.Millisecond)
	if gotElapsed != 300*time.Millisecond {
		t.Fatalf("expected elapsed 300ms, got %v", gotElapsed)
	}
	setRunSW(false)
	hSW.Flush()
	hSW.Advance(time.Second)
	if gotElapsed != 300*time.Millisecond {
		t.Fatalf("paused stopwatch should stay at 300ms, got %v", gotElapsed)
	}
	setRunSW(true)
	hSW.Flush()
	hSW.Advance(200 * time.Millisecond)
	if gotElapsed != 500*time.Millisecond {
		t.Fatalf("resumed stopwatch should be 500ms, got %v", gotElapsed)
	}
	resetSW()
	hSW.Flush()
	if gotElapsed != 0 {
		t.Fatalf("reset stopwatch should be 0, got %v", gotElapsed)
	}
}

func TestTableBorderedOversizedFixedColsAndHeaderPaddingClick(t *testing.T) {
	type rec struct {
		Name  string
		Score int
		Note  string
	}
	rows := []rec{
		{Name: "mid", Score: 20, Note: "OK-B"},
		{Name: "low", Score: 10, Note: "OK-A"},
		{Name: "top", Score: 30, Note: "OK-C"},
	}

	// 1. Fixed column widths >= inner width must still preserve non-zero flex column width.
	hFlex := utils.Render(t, m.Box(m.Props{Style: m.NewStyle().W(30).H(9)},
		m.Table(m.TableProps[rec]{
			Rows:     rows,
			Bordered: true,
			Columns: []m.TableColumn[rec]{
				{Title: "Name", Width: 20, Cell: func(r rec, _ bool) m.Node { return m.Text(r.Name) }},
				{Title: "Score", Width: 20, Cell: func(r rec, _ bool) m.Node { return m.Text(fmt.Sprintf("%d", r.Score)) }},
				{Title: "Note", Cell: func(r rec, _ bool) m.Node { return m.Text(r.Note) }},
			},
		}),
	), utils.WithSize(40, 10))
	hFlex.ExpectText("Note")
	hFlex.ExpectText("OK-A")
	hFlex.ExpectText("OK-B")
	hFlex.ExpectText("OK-C")
	flexTop := strings.TrimRight(strings.Split(hFlex.PlainText(), "\n")[0], " ")
	if w := m.StringWidth(flexTop); w > 30 {
		t.Fatalf("bordered table with oversized fixed cols overflowed 30 cols (got %d):\n%s", w, hFlex.PlainText())
	}
	if strings.Count(flexTop, "┬") != 2 {
		t.Fatalf("expected 3 bordered columns (2 top junctions), got %q", flexTop)
	}

	// 2. Clicking the 1-cell left or right padding inside a sortable bordered header sorts the column.
	hSort := utils.Render(t, m.Table(m.TableProps[rec]{
		Rows:      rows,
		Bordered:  true,
		AutoFocus: true,
		Columns: []m.TableColumn[rec]{
			{Title: "Name", Width: 10, Cell: func(r rec, _ bool) m.Node { return m.Text(r.Name) }},
			{
				Title:   "Score",
				Width:   10,
				Compare: m.CompareOrdered(func(r rec) int { return r.Score }),
				Cell:    func(r rec, _ bool) m.Node { return m.Text(fmt.Sprintf("%d", r.Score)) },
			},
		},
	}), utils.WithSize(36, 10))

	findHeaderBounds := func() (y, leftPadX, rightPadX int) {
		t.Helper()
		for rowY, ln := range strings.Split(hSort.PlainText(), "\n") {
			idx := strings.Index(ln, "Score")
			if idx < 0 {
				continue
			}
			colX := m.StringWidth(ln[:idx])
			leftPad := colX - 1
			// Find the closing vertical border '│' of the Score column cell.
			after := ln[idx:]
			barOff := strings.Index(after, "│")
			if barOff < 0 {
				t.Fatalf("missing closing border in header row %q", ln)
			}
			rightPad := colX + m.StringWidth(after[:barOff]) - 1
			return rowY, leftPad, rightPad
		}
		t.Fatalf("Score header not found:\n%s", hSort.PlainText())
		return 0, 0, 0
	}

	headerY, leftPadX, rightPadX := findHeaderBounds()
	if r := hSort.Screen().At(leftPadX, headerY).Rune; r != ' ' {
		t.Fatalf("expected space at left header padding (%d,%d), got %q", leftPadX, headerY, r)
	}
	if r := hSort.Screen().At(rightPadX, headerY).Rune; r != ' ' {
		t.Fatalf("expected space at right header padding (%d,%d), got %q", rightPadX, headerY, r)
	}

	// Click 1-cell left padding -> sorts ascending (low=10 before top=30).
	hSort.Click(leftPadX, headerY)
	hSort.ExpectText("Score ↑")
	ascScreen := hSort.PlainText()
	if strings.Index(ascScreen, "low") > strings.Index(ascScreen, "top") {
		t.Fatalf("clicking left header padding did not sort ascending:\n%s", ascScreen)
	}

	// Click 1-cell right padding -> toggles to descending (top=30 before low=10).
	hSort.Click(rightPadX, headerY)
	hSort.ExpectText("Score ↓")
	descScreen := hSort.PlainText()
	if strings.Index(descScreen, "top") > strings.Index(descScreen, "low") {
		t.Fatalf("clicking right header padding did not toggle descending:\n%s", descScreen)
	}
}

type mutableListItem struct {
	Name string
}

func (it *mutableListItem) String() string { return it.Name }

func TestVirtualListPointerMutationFilterCacheAndControlledDefaultSelected(t *testing.T) {
	// 1. VirtualList with FilterKey: nil on pointer items ([]*item) invalidates filter cache on in-place field mutation.
	ptrs := []*mutableListItem{
		{Name: "banana"},
		{Name: "apple"},
		{Name: "cherry"},
	}
	q := "ap"
	makePtrList := func() m.Node {
		return m.VirtualList(m.VirtualListProps[*mutableListItem]{
			Items:      ptrs,
			Filterable: true,
			FilterText: &q,
			AutoFocus:  true,
		})
	}
	hPtr := utils.Render(t, makePtrList(), utils.WithSize(32, 6))
	hPtr.ExpectText("apple")
	hPtr.ExpectText("1/3")
	if hPtr.Contains("apricot") {
		t.Fatalf("unexpected apricot before mutation:\n%s", hPtr.PlainText())
	}

	// Mutate struct field behind existing pointer IN PLACE (slice pointers unchanged!).
	ptrs[0].Name = "apricot"
	hPtr.ReRender(makePtrList())
	hPtr.ExpectText("apricot")
	hPtr.ExpectText("apple")
	hPtr.ExpectText("2/3")

	// Mutate matching pointer item out of filter IN PLACE -> must disappear.
	ptrs[1].Name = "zebra"
	hPtr.ReRender(makePtrList())
	hPtr.ExpectText("apricot")
	hPtr.ExpectText("1/3")
	if hPtr.Contains("apple") {
		t.Fatalf("stale cached pointer item still shown after in-place field mutation:\n%s", hPtr.PlainText())
	}

	// 2. VirtualList mounted with controlled FilterText (&q where *q != "") and DefaultSelected: 1
	// preserves DefaultSelected on mount instead of resetting selection to 0.
	ctrlQuery := "ap"
	activatedIdx := -1
	var activatedItem string
	selectedOnRender := -1
	hDef := utils.Render(t, m.VirtualList(m.VirtualListProps[string]{
		Items:           []string{"apple", "apricot", "cherry"},
		Filterable:      true,
		FilterText:      &ctrlQuery,
		DefaultSelected: 1,
		AutoFocus:       true,
		RenderItem: func(it string, origIdx int, selected, _ bool) m.Node {
			if selected {
				selectedOnRender = origIdx
			}
			return m.Text(fmt.Sprintf("%d:%s", origIdx, it))
		},
		OnActivate: func(origIdx int, it string) {
			activatedIdx, activatedItem = origIdx, it
		},
	}), utils.WithSize(32, 6))
	hDef.ExpectText("0:apple")
	hDef.ExpectText("1:apricot")
	if selectedOnRender != 1 {
		t.Fatalf("VirtualList mounted with controlled FilterText reset DefaultSelected: rendered selected=%d, want 1", selectedOnRender)
	}
	hDef.Press("enter")
	if activatedIdx != 1 || activatedItem != "apricot" {
		t.Fatalf("Enter on mounted filtered VirtualList activated (%d, %q), want (1, %q)", activatedIdx, activatedItem, "apricot")
	}
}

func TestStreamRegressionsCRHighlightWrappedSearchTabsAndCopy(t *testing.T) {
	th := m.BuildTheme(m.ThemeOpts{Mode: m.ModeDark, RenderMode: m.RenderText, DisableMotion: true})

	// 1. ANSI: true + leading '\r' byte highlights exact "hello" with zero 1-byte shift.
	hCR := utils.Render(t, m.Stream(m.StreamProps{
		Lines: []string{"\r\x1b[32mhello world\x1b[0m"},
		ANSI:  true,
		Highlights: func(_ int, text string) []m.StyleRange {
			if idx := strings.Index(text, "hello"); idx >= 0 {
				return []m.StyleRange{{Start: idx, End: idx + len("hello"), Style: m.NewStyle().Underline()}}
			}
			return nil
		},
	}), utils.WithSize(30, 3), utils.WithRootOptions(m.WithTheme(th)))
	hCR.ExpectText("hello world")
	row0 := strings.Split(hCR.PlainText(), "\n")[0]
	helloX := strings.Index(row0, "hello")
	if helloX < 0 {
		t.Fatalf("missing 'hello' in rendered CR+ANSI stream:\n%s", hCR.PlainText())
	}
	for i := range len("hello") {
		c := hCR.Screen().At(helloX+i, 0)
		if !c.Attrs.Has(m.AttrUnderline) {
			t.Fatalf("cell %d (%q) of 'hello' missing underline (1-byte CR shift?): %+v", i, c.Rune, c)
		}
	}
	if after := hCR.Screen().At(helloX+len("hello"), 0); after.Attrs.Has(m.AttrUnderline) {
		t.Fatalf("cell immediately after 'hello' (%q) unexpectedly underlined (1-byte CR shift): %+v", after.Rune, after)
	}

	// 2. SoftWrap: true + Searchable: true distinguishes selected vs unselected wrapped sub-row match color.
	q := "hit"
	hWrapSearch := utils.Render(t, m.Stream(m.StreamProps{
		Lines:       []string{"hit alpha beta hit"},
		SoftWrap:    true,
		Searchable:  true,
		SearchQuery: &q,
		AutoFocus:   true,
	}), utils.WithSize(14, 5), utils.WithRootOptions(m.WithTheme(th)))

	// Focus row 0 (sub-row 0) via Home; sub-row 0 is selected (th.Primary), sub-row 1 is unselected (th.Warning).
	hWrapSearch.Press("home")
	findHitCells := func() []m.Cell {
		t.Helper()
		var cells []m.Cell
		for y, ln := range strings.Split(hWrapSearch.PlainText(), "\n") {
			if y == 0 {
				continue // search bar
			}
			if x := strings.Index(ln, "hit"); x >= 0 {
				cells = append(cells, hWrapSearch.Screen().At(m.StringWidth(ln[:x]), y))
			}
		}
		if len(cells) != 2 {
			t.Fatalf("expected 2 wrapped sub-rows each containing 'hit', got %d:\n%s", len(cells), hWrapSearch.PlainText())
		}
		return cells
	}
	c0 := findHitCells()
	if c0[0].BG.HexString() != th.Primary.HexString() || c0[1].BG.HexString() != th.Warning.HexString() {
		t.Fatalf("sub-row 0 selected highlight mismatch: sub0=%s (want %s) sub1=%s (want %s)",
			c0[0].BG.HexString(), th.Primary.HexString(), c0[1].BG.HexString(), th.Warning.HexString())
	}

	// Move down to sub-row 1 -> sub-row 0 flips to th.Warning, sub-row 1 flips to th.Primary!
	hWrapSearch.Press("down")
	c1 := findHitCells()
	if c1[0].BG.HexString() != th.Warning.HexString() || c1[1].BG.HexString() != th.Primary.HexString() {
		t.Fatalf("sub-row 1 selected highlight mismatch: sub0=%s (want %s) sub1=%s (want %s)",
			c1[0].BG.HexString(), th.Warning.HexString(), c1[1].BG.HexString(), th.Primary.HexString())
	}

	// 3. SoftWrap: true with '\t' expands and wraps at 4-cell tab width (plain and ANSI).
	for _, useANSI := range []bool{false, true} {
		line := "\tabcdefgh"
		if useANSI {
			line = "\x1b[36m\tabcdefgh\x1b[0m"
		}
		hTab := utils.Render(t, m.Stream(m.StreamProps{
			Lines:    []string{line},
			SoftWrap: true,
			ANSI:     useANSI,
		}), utils.WithSize(10, 4))
		tabLines := strings.Split(hTab.PlainText(), "\n")
		if len(tabLines) < 2 {
			t.Fatalf("ANSI=%v expected tab line to wrap into 2 rows:\n%s", useANSI, hTab.PlainText())
		}
		if tabLines[0] != "    abcdef" || strings.TrimRight(tabLines[1], " ") != "gh" {
			t.Fatalf("ANSI=%v SoftWrap tab width mismatch: row0=%q row1=%q (want '    abcdef' / 'gh')",
				useANSI, tabLines[0], tabLines[1])
		}
	}

	// 4. 'y' copy invokes BOTH clipboard copy AND OnCopy.
	var onCopyGot string
	hCopy := utils.Render(t, m.Stream(m.StreamProps{
		Lines:     []string{"first log line", "second log line"},
		AutoFocus: true,
		OnCopy:    func(s string) { onCopyGot = s },
	}), utils.WithSize(30, 4))
	hCopy.Press("home")
	hCopy.Press("y")
	if onCopyGot != "first log line" {
		t.Fatalf("Stream 'y' OnCopy = %q, want %q", onCopyGot, "first log line")
	}
	if clip := hCopy.Terminal().Clipboard(); clip != "first log line" {
		t.Fatalf("Stream 'y' clipboard = %q, want %q", clip, "first log line")
	}
}

func TestStreamSoftWrapHighlightSplitBeforeTabPreservesAllText(t *testing.T) {
	h := utils.Render(t, m.Stream(m.StreamProps{
		Lines:    []string{"abc\tXY"},
		SoftWrap: true,
		Highlights: func(_ int, text string) []m.StyleRange {
			if idx := strings.Index(text, "abc"); idx >= 0 {
				return []m.StyleRange{{Start: idx, End: idx + 3, Style: m.NewStyle().Underline()}}
			}
			return nil
		},
	}), utils.WithSize(6, 3))
	rows := strings.Split(h.PlainText(), "\n")
	if len(rows) < 1 || rows[0] != "abc XY" {
		t.Fatalf("Stream SoftWrap highlight split before tab lost text or shifted tab stop: rows=%q", rows)
	}
	if len(rows) > 1 && strings.TrimSpace(rows[1]) != "" {
		t.Fatalf("expected 'abc\\tXY' to fit on 1 visual row at width 6, got extra row %q", rows[1])
	}
	if !h.Screen().At(0, 0).Attrs.Has(m.AttrUnderline) || !h.Screen().At(2, 0).Attrs.Has(m.AttrUnderline) {
		t.Fatalf("expected 'abc' cells to have Underline highlight")
	}
	if h.Screen().At(4, 0).Attrs.Has(m.AttrUnderline) {
		t.Fatalf("expected 'XY' cell not to have Underline highlight")
	}
}

func TestStreamLeftGutterShrinkSameWidthThenScrollHomeDoesNotRewrap(t *testing.T) {
	makeLines := func(n int) []string {
		lines := make([]string, n)
		for i := range lines {
			lines[i] = fmt.Sprintf("item-%d", i)
		}
		if n > 0 {
			// 16 chars: wraps at wrapW=15 (availW=19, gutterW=4), fits on 1 row if gutterW spuriously shrinks to 2 (wrapW=17).
			lines[0] = "alpha bravo xxxx"
		}
		return lines
	}
	renderStream := func(lines []string) m.Node {
		return m.Stream(m.StreamProps{
			Lines:     lines,
			SoftWrap:  true,
			AutoFocus: true,
			LeftGutter: func(line int) m.Node {
				return m.Text(fmt.Sprintf("%d ", line), m.NewStyle().Fixed())
			},
		})
	}

	// Start at 1000 lines ("999 " -> gutterW=4) under StrictMode to verify pure render.
	h := utils.Render(t, renderStream(makeLines(1000)), utils.WithSize(20, 6), utils.WithRootOptions(m.WithStrictMode()))
	h.ExpectText("999 item-999")

	// Shrink >50% to 400 lines ("399 " -> still 3 digits, gutterW=4).
	h.ReRender(renderStream(makeLines(400)))
	h.ExpectText("399 item-399")

	// Press Home to scroll to line 0 ("0 " -> 2 cells). gutterW must remain 4 so line 0 stays wrapped at wrapW=15.
	h.Press("home")
	h.ExpectText("alpha bravo")
	rows := strings.Split(h.PlainText(), "\n")
	if len(rows) < 2 {
		t.Fatalf("expected wrapped line 0 rows, got:\n%s", h.PlainText())
	}
	alphaX := strings.Index(rows[0], "alpha")
	if alphaX != 4 {
		t.Fatalf("scrolling Home after 1000->400 shrink changed gutterW: 'alpha' at X=%d (want 4)\n%s", alphaX, h.PlainText())
	}
	if strings.Contains(rows[0], "xxxx") {
		t.Fatalf("scrolling Home after 1000->400 shrink spuriously unwrapped line 0:\n%s", h.PlainText())
	}
	if xxxxX := strings.Index(rows[1], "xxxx"); xxxxX != 4 {
		t.Fatalf("expected wrapped continuation 'xxxx' at row 1 X=4, got X=%d\n%s", xxxxX, h.PlainText())
	}

	// Verify genuine shrink to narrower gutter (400 -> 50 lines, "49 " -> gutterW=3) still adopts width 3.
	h.Press("end")
	h.ExpectText("399 item-399")
	h.ReRender(renderStream(makeLines(50)))
	h.ExpectText("49 item-49")
	var lastRow string
	for _, r := range strings.Split(h.PlainText(), "\n") {
		if strings.Contains(r, "item-49") {
			lastRow = r
			break
		}
	}
	if itemX := strings.Index(lastRow, "item-49"); itemX != 3 {
		t.Fatalf("400->50 shrink did not narrow gutterW to 3: 'item-49' at X=%d (want 3)\n%s", itemX, h.PlainText())
	}
}

func TestStreamLeftGutterWrappedTailShrinkAndNilGutterNoPhantom(t *testing.T) {
	// 1. 1000 -> 400 shrink where the tail line wraps across the entire viewport (lastGutterRow == -1)
	//    must NOT leave adoptNextWidth armed across a later Home scroll.
	makeWrappedLines := func(n int, longTail bool) []string {
		lines := make([]string, n)
		for i := range lines {
			lines[i] = fmt.Sprintf("item-%d", i)
		}
		if n > 0 {
			lines[0] = "alpha bravo xxxx"
		}
		if longTail && n > 0 {
			lines[n-1] = strings.Repeat("tailword ", 20)
		}
		return lines
	}
	renderNumGutter := func(lines []string) m.Node {
		return m.Stream(m.StreamProps{
			Lines:     lines,
			SoftWrap:  true,
			AutoFocus: true,
			LeftGutter: func(line int) m.Node {
				return m.Text(fmt.Sprintf("%d ", line), m.NewStyle().Fixed())
			},
		})
	}

	hTail := utils.Render(t, renderNumGutter(makeWrappedLines(1000, false)), utils.WithSize(20, 6), utils.WithRootOptions(m.WithStrictMode()))
	hTail.ExpectText("999 item-999")

	// Shrink 1000 -> 400 onto a long wrapped tail line filling all 6 rows (no subRow==0 visible).
	hTail.ReRender(renderNumGutter(makeWrappedLines(400, true)))
	hTail.ExpectText("tailword")
	if hTail.Contains("399 ") {
		t.Fatalf("expected wrapped tail line continuations to fill viewport (lastGutterRow == -1):\n%s", hTail.PlainText())
	}

	// Pressing Home must keep gutterW=4 (NOT spuriously shrink to 2 for "0 ").
	hTail.Press("home")
	hTail.ExpectText("alpha bravo")
	tailRows := strings.Split(hTail.PlainText(), "\n")
	if len(tailRows) < 2 {
		t.Fatalf("expected wrapped line 0 rows, got:\n%s", hTail.PlainText())
	}
	if alphaX := strings.Index(tailRows[0], "alpha"); alphaX != 4 {
		t.Fatalf("Home after wrapped-tail 1000->400 shrink changed gutterW: 'alpha' at X=%d (want 4)\n%s", alphaX, hTail.PlainText())
	}
	if strings.Contains(tailRows[0], "xxxx") {
		t.Fatalf("Home after wrapped-tail 1000->400 shrink spuriously unwrapped line 0:\n%s", hTail.PlainText())
	}
	if xxxxX := strings.Index(tailRows[1], "xxxx"); xxxxX != 4 {
		t.Fatalf("expected continuation 'xxxx' at row 1 X=4, got X=%d\n%s", xxxxX, hTail.PlainText())
	}

	// 2. Lines transitioning 1000 -> 0 -> 1 where LeftGutter(0) == nil must NOT resurrect
	//    a phantom 4-cell blank gutter (neither via 0 nor on a direct 1000 -> 1 shrink).
	renderMaybeNilGutter := func(lines []string, nilGutter bool) m.Node {
		return m.Stream(m.StreamProps{
			Lines:     lines,
			SoftWrap:  true,
			AutoFocus: true,
			LeftGutter: func(line int) m.Node {
				if nilGutter {
					return nil
				}
				return m.Text(fmt.Sprintf("%d ", line), m.NewStyle().Fixed())
			},
		})
	}

	hNil := utils.Render(t, renderMaybeNilGutter(makeWrappedLines(1000, false), false), utils.WithSize(24, 5), utils.WithRootOptions(m.WithStrictMode()))
	hNil.ExpectText("999 item-999")

	// 1000 -> 0 -> 1 with LeftGutter(0) == nil.
	hNil.ReRender(renderMaybeNilGutter(nil, true))
	hNil.ReRender(renderMaybeNilGutter([]string{"only-line"}, true))
	hNil.ExpectText("only-line")
	row0 := strings.Split(hNil.PlainText(), "\n")[0]
	if gotX := strings.Index(row0, "only-line"); gotX != 0 {
		t.Fatalf("1000->0->1 with nil LeftGutter resurrected phantom blank gutter: 'only-line' at X=%d (want 0)\n%s", gotX, hNil.PlainText())
	}

	// Also verify direct 1000 -> 1 with LeftGutter(0) == nil clears gutter width cleanly.
	hNil.ReRender(renderMaybeNilGutter(makeWrappedLines(1000, false), false))
	hNil.ExpectText("999 item-999")
	hNil.ReRender(renderMaybeNilGutter([]string{"direct-line"}, true))
	hNil.ExpectText("direct-line")
	rowDirect := strings.Split(hNil.PlainText(), "\n")[0]
	if gotX := strings.Index(rowDirect, "direct-line"); gotX != 0 {
		t.Fatalf("direct 1000->1 with nil LeftGutter left phantom blank gutter: 'direct-line' at X=%d (want 0)\n%s", gotX, hNil.PlainText())
	}
}
