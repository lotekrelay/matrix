package matrix_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func TestVirtualListFilterAndGlobalIndices(t *testing.T) {
	items := []string{"banana", "apple", "cherry", "apricot", "grape"}
	selectedIdx, activatedIdx := -1, -1
	var selectedItem, activatedItem string
	var lastFilter string

	h := matrixtest.Render(t, m.VirtualList(m.VirtualListProps[string]{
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
	}), matrixtest.WithSize(40, 8))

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

	// Verify matched runes are styled with underline via StyleIndices.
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
		t.Fatalf("expected StyleIndices underline highlight on matched runes 'ap' of 'apple'\n%s", h.PlainText())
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
	h2 := matrixtest.Render(t, m.VirtualList(m.VirtualListProps[entry]{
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
	}), matrixtest.WithSize(30, 6))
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

	h := matrixtest.Render(t, m.Table(m.TableProps[item]{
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
	}), matrixtest.WithSize(40, 10))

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
	plain := m.RenderString(makeTable(nil), m.WithRenderWidth(34), m.WithRenderProfile(m.ProfilePlain))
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

	colored := m.RenderString(makeTable(nil), m.WithRenderWidth(34), m.WithRenderProfile(m.ProfileTrueColor))
	if !strings.Contains(colored, "\x1b[") || !strings.Contains(colored, "┌") {
		t.Fatalf("expected ANSI-styled bordered table:\n%q", colored)
	}

	// 2. Interactive navigation + filtering on bordered Table.
	activated := -1
	h := matrixtest.Render(t, makeTable(func(i int, _ svc) { activated = i }), matrixtest.WithSize(36, 10))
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

	// Default connectors (├── / └── / │) + custom OpenIcon / ClosedIcon.
	hDef := matrixtest.Render(t, m.Tree(m.TreeProps{
		Roots:          roots,
		TreeConnectors: m.TreeConnectorsDefault,
		OpenIcon:       "[-]",
		ClosedIcon:     "[+]",
		AutoFocus:      true,
	}), matrixtest.WithSize(32, 8))
	hDef.ExpectText("[-] src")
	hDef.ExpectText("├── [-] pkg")
	hDef.ExpectText("│   ├── a.go")
	hDef.ExpectText("│   └── b.go")
	hDef.ExpectText("└── main.go")
	// Collapse root with Left arrow -> should display ClosedIcon.
	hDef.Press("left")
	hDef.ExpectText("[+] src")

	// Rounded connectors (├── / ╰── / │) + custom RenderNode.
	hRnd := matrixtest.Render(t, m.Tree(m.TreeProps{
		Roots:          roots,
		TreeConnectors: m.TreeConnectorsRounded,
		AutoFocus:      true,
		RenderNode: func(n m.TreeNode, selected, focused bool) m.Node {
			tag := ""
			if selected && focused {
				tag = " *"
			}
			return m.Text(n.Label + tag)
		},
	}), matrixtest.WithSize(32, 8))
	hRnd.ExpectText("src *")
	hRnd.ExpectText("├── ▾ pkg")
	hRnd.ExpectText("│   ╰── b.go")
	hRnd.ExpectText("╰── main.go")

	// ScrollOff keeps vertical context rows around selection.
	many := make([]m.TreeNode, 20)
	for i := range many {
		many[i] = m.TreeNode{ID: fmt.Sprintf("n%02d", i), Label: fmt.Sprintf("node-%02d", i)}
	}
	hOff := matrixtest.Render(t, m.Tree(m.TreeProps{
		Roots:     many,
		ScrollOff: 2,
		AutoFocus: true,
	}), matrixtest.WithSize(24, 7))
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
	h := matrixtest.Render(t, m.Col(m.Props{Style: m.NewStyle().WPct(100)},
		m.HelpBar(cmds, m.HelpBarProps{
			Expandable: true,
			OnExpandedChange: func(open bool) {
				expandedStates = append(expandedStates, open)
			},
		}),
	), matrixtest.WithSize(72, 10))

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

	h := matrixtest.Render(t, m.ScrollView(m.ScrollViewProps{
		ID:             "hscroll",
		Focusable:      true,
		AutoFocus:      true,
		HorizontalStep: 5,
		HideScrollbar:  true,
		OnScroll:       func(off m.ScrollOffset) { lastOff = off },
	}, m.Text(wideLine, m.NewStyle().W(len(wideLine)).NoWrapText().Fixed())), matrixtest.WithSize(16, 4))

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
	hDef := matrixtest.Render(t, m.ScrollView(m.ScrollViewProps{
		Focusable:     true,
		AutoFocus:     true,
		HideScrollbar: true,
		OnScroll:      func(off m.ScrollOffset) { defOff = off },
	}, m.Text(wideLine, m.NewStyle().W(len(wideLine)).NoWrapText().Fixed())), matrixtest.WithSize(16, 4))
	hDef.Press("right")
	if defOff.X != 4 {
		t.Fatalf("expected default HorizontalStep=4, got %+v", defOff)
	}

	// Content fitting within width does not scroll horizontally.
	var fitOff m.ScrollOffset
	hFit := matrixtest.Render(t, m.ScrollView(m.ScrollViewProps{
		Focusable:     true,
		AutoFocus:     true,
		HideScrollbar: true,
		OnScroll:      func(off m.ScrollOffset) { fitOff = off },
	}, m.Text("short")), matrixtest.WithSize(16, 4))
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
	hANSI := matrixtest.Render(t, m.Stream(m.StreamProps{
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
	}), matrixtest.WithSize(40, 5))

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
	hWrap := matrixtest.Render(t, m.Stream(m.StreamProps{
		Lines:    []string{"alpha bravo charlie delta echo foxtrot"},
		SoftWrap: true,
		LeftGutter: func(line int) m.Node {
			return m.Text(fmt.Sprintf("%d ", line+1), m.NewStyle().Fixed())
		},
	}), matrixtest.WithSize(18, 5))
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
	hSearch := matrixtest.Render(t, m.Stream(m.StreamProps{
		Lines:      logLines,
		Searchable: true,
		AutoFocus:  true,
		OnSelect:   func(first, last int) { selFirst, selLast = first, last },
	}), matrixtest.WithSize(32, 5))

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
	hCombo := matrixtest.Render(t, m.Stream(m.StreamProps{
		Lines:              []string{"\x1b[32mREADY\x1b[0m port 8080", "idle"},
		ANSI:               true,
		DefaultSearchQuery: "8080",
	}), matrixtest.WithSize(30, 4))
	hCombo.ExpectText("READY port 8080")
	hCombo.ExpectText("1 matches")
}

func TestSpinnerPresetsAndSpin(t *testing.T) {
	presets := []struct {
		name   string
		frames []string
	}{
		{"Dot", m.SpinnerDot},
		{"Line", m.SpinnerLine},
		{"MiniDot", m.SpinnerMiniDot},
		{"Pulse", m.SpinnerPulse},
		{"Points", m.SpinnerPoints},
		{"Meter", m.SpinnerMeter},
		{"Ellipsis", m.SpinnerEllipsis},
		{"Globe", m.SpinnerGlobe},
		{"Moon", m.SpinnerMoon},
		{"Jump", m.SpinnerJump},
	}
	for _, p := range presets {
		t.Run(p.name, func(t *testing.T) {
			if len(p.frames) < 2 {
				t.Fatalf("preset %s has too few frames: %v", p.name, p.frames)
			}
			h := matrixtest.Render(t, m.Spinner(m.SpinnerProps{
				Label:    p.name,
				Frames:   p.frames,
				Interval: 50 * time.Millisecond,
			}), matrixtest.WithSize(24, 2))
			h.ExpectText(p.name)
			h.ExpectText(strings.TrimSpace(p.frames[0]))
			h.Advance(50 * time.Millisecond)
			h.ExpectText(strings.TrimSpace(p.frames[1]))
		})
	}

	// Spin success case.
	term := matrixtest.NewTerminal(40, 4)
	var ran atomic.Bool
	err := m.Spin(context.Background(), "Building", func(ctx context.Context) error {
		ran.Store(true)
		time.Sleep(15 * time.Millisecond)
		return nil
	}, m.WithTerminal(term), m.WithoutProbe(), m.WithoutSignals())
	if err != nil {
		t.Fatalf("Spin success returned error: %v", err)
	}
	if !ran.Load() {
		t.Fatal("Spin did not run fn")
	}

	// Spin error propagation.
	wantErr := errors.New("compile failed")
	termErr := matrixtest.NewTerminal(40, 4)
	err = m.Spin(context.Background(), "Checking", func(ctx context.Context) error {
		return wantErr
	}, m.WithTerminal(termErr), m.WithoutProbe(), m.WithoutSignals())
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected Spin error %v, got %v", wantErr, err)
	}

	// Spin context cancellation.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	termCancel := matrixtest.NewTerminal(40, 4)
	err = m.Spin(ctx, "Waiting", func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}, m.WithTerminal(termCancel), m.WithoutProbe(), m.WithoutSignals())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from Spin, got %v", err)
	}
}

func TestPaginatorAndPageBounds(t *testing.T) {
	cases := []struct {
		page, perPage, total int
		wantStart, wantEnd   int
	}{
		{0, 10, 25, 0, 10},
		{1, 10, 25, 10, 20},
		{2, 10, 25, 20, 25},
		{3, 10, 25, 25, 25},
		{-1, 10, 25, 0, 10},
		{0, 10, 0, 0, 0},
		{0, 0, 10, 0, 0},
		{1000, 10, 5, 5, 5},
	}
	for _, tc := range cases {
		s, e := m.PageBounds(tc.page, tc.perPage, tc.total)
		if s != tc.wantStart || e != tc.wantEnd {
			t.Fatalf("PageBounds(%d,%d,%d) = (%d,%d), want (%d,%d)", tc.page, tc.perPage, tc.total, s, e, tc.wantStart, tc.wantEnd)
		}
	}

	// Arabic mode: keyboard + click navigation.
	cur := -1
	h := matrixtest.Render(t, m.Paginator(m.PaginatorProps{
		TotalPages: 5,
		AutoFocus:  true,
		OnChange:   func(p int) { cur = p },
	}), matrixtest.WithSize(20, 2))
	h.ExpectText("1/5")
	h.Press("right")
	h.ExpectText("2/5")
	if cur != 1 {
		t.Fatalf("expected page 1, got %d", cur)
	}
	h.Press("end")
	h.ExpectText("5/5")
	if cur != 4 {
		t.Fatalf("expected page 4, got %d", cur)
	}
	h.Press("home")
	h.ExpectText("1/5")
	if cur != 0 {
		t.Fatalf("expected page 0, got %d", cur)
	}
	// Click '›' arrow.
	ln := strings.Split(h.PlainText(), "\n")[0]
	nx := strings.Index(ln, "›")
	h.Click(m.StringWidth(ln[:nx]), 0)
	h.ExpectText("2/5")

	// Dots mode: renders ● / ○ and supports clicking a specific dot.
	dotPage := -1
	hDots := matrixtest.Render(t, m.Paginator(m.PaginatorProps{
		TotalPages:  4,
		DefaultPage: 1,
		Dots:        true,
		AutoFocus:   true,
		OnChange:    func(p int) { dotPage = p },
	}), matrixtest.WithSize(20, 2))
	hDots.ExpectText("○ ● ○ ○")
	dotLine := strings.Split(hDots.PlainText(), "\n")[0]
	// Dots sit at x = 0, 2, 4, 6 -> click dot 3 at x = 6.
	if len(dotLine) < 7 {
		t.Fatalf("unexpected dots rendering: %q", dotLine)
	}
	hDots.Click(6, 0)
	if dotPage != 3 {
		t.Fatalf("expected clicking dot 3 to change page to 3, got %d\n%s", dotPage, hDots.PlainText())
	}
	hDots.ExpectText("○ ○ ○ ●")
}

func TestBulletListInteractiveAndStatic(t *testing.T) {
	// Enumerator presets.
	if got := m.EnumBullet(0); got != "•" {
		t.Fatalf("EnumBullet = %q", got)
	}
	if got := m.EnumDash(0); got != "-" {
		t.Fatalf("EnumDash = %q", got)
	}
	if got := m.EnumAsterisk(0); got != "*" {
		t.Fatalf("EnumAsterisk = %q", got)
	}
	if got := m.EnumArabic(2); got != "3." {
		t.Fatalf("EnumArabic(2) = %q", got)
	}
	if got := m.EnumAlpha(0); got != "A." {
		t.Fatalf("EnumAlpha(0) = %q", got)
	}
	if got := m.EnumAlpha(25); got != "Z." {
		t.Fatalf("EnumAlpha(25) = %q", got)
	}
	if got := m.EnumAlpha(26); got != "AA." {
		t.Fatalf("EnumAlpha(26) = %q", got)
	}
	for i, want := range []string{"I.", "II.", "III.", "IV.", "V.", "VI.", "VII.", "VIII.", "IX.", "X."} {
		if got := m.EnumRoman(i); got != want {
			t.Fatalf("EnumRoman(%d) = %q, want %q", i, got, want)
		}
	}

	nested := m.BulletList(m.BulletListProps{
		Enumerator: m.EnumRoman,
		Items: []m.BulletItem{
			{
				Text: "Setup",
				Children: []m.BulletItem{
					{Text: "Install"},
					{Text: "Configure"},
				},
			},
			{Text: "Deploy"},
			{Text: "Verify"},
			{Text: "Monitor"},
		},
	})

	// Static RenderString (Plain + TrueColor).
	plain := m.RenderString(nested, m.WithRenderWidth(40), m.WithRenderProfile(m.ProfilePlain))
	if strings.Contains(plain, "\x1b[") {
		t.Fatalf("expected plain output without ANSI escapes:\n%q", plain)
	}
	for _, want := range []string{"I.", "Setup", "  I.", "Install", "  II.", "Configure", "II.", "Deploy", "III.", "Verify", "IV.", "Monitor"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("BulletList plain output missing %q:\n%s", want, plain)
		}
	}
	colored := m.RenderString(nested, m.WithRenderWidth(40), m.WithRenderProfile(m.ProfileTrueColor))
	if !strings.Contains(colored, "\x1b[") {
		t.Fatalf("expected styled ANSI output from RenderString:\n%q", colored)
	}

	// Live TUI rendering with default bullet enumerator.
	h := matrixtest.Render(t, m.BulletList(m.BulletListProps{
		Items: []m.BulletItem{
			{Text: "Alpha", Children: []m.BulletItem{{Text: "Nested"}}},
			{Text: "Beta"},
		},
	}), matrixtest.WithSize(30, 5))
	h.ExpectText("• Alpha")
	h.ExpectText("  • Nested")
	h.ExpectText("• Beta")
}

func TestCountdownTimerAndStopwatch(t *testing.T) {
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
	hCD := matrixtest.Render(t, cdView(), matrixtest.WithSize(30, 2))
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

	// 2. Timer component + OnTimeout firing once.
	timeouts := 0
	hTimer := matrixtest.Render(t, m.Timer(m.TimerProps{
		Label:     "ETA",
		Duration:  3 * time.Second,
		Running:   true,
		Interval:  500 * time.Millisecond,
		OnTimeout: func() { timeouts++ },
	}), matrixtest.WithSize(24, 2))
	hTimer.ExpectText("ETA 00:03")
	hTimer.Advance(time.Second)
	hTimer.ExpectText("ETA 00:02")
	hTimer.Advance(2 * time.Second)
	hTimer.ExpectText("ETA 00:00")
	if timeouts != 1 {
		t.Fatalf("expected OnTimeout once, got %d", timeouts)
	}
	hTimer.Advance(time.Second)
	if timeouts != 1 {
		t.Fatalf("expected OnTimeout not to repeat, got %d", timeouts)
	}

	// 3. UseStopwatch hook: ticking, pause/resume, and reset.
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
	hSW := matrixtest.Render(t, swView(), matrixtest.WithSize(24, 2))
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

	// 4. Stopwatch component (live + static RenderString).
	hStop := matrixtest.Render(t, m.Stopwatch(m.StopwatchProps{
		Label:    "Run",
		Running:  true,
		Interval: 500 * time.Millisecond,
	}), matrixtest.WithSize(24, 2))
	hStop.ExpectText("Run 00:00")
	hStop.Advance(2 * time.Second)
	hStop.ExpectText("Run 00:02")

	staticSW := m.RenderString(m.Stopwatch(m.StopwatchProps{Label: "Build"}), m.WithRenderProfile(m.ProfilePlain))
	if !strings.Contains(staticSW, "Build 00:00") {
		t.Fatalf("unexpected static Stopwatch render: %q", staticSW)
	}
}
