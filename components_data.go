package matrix

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unsafe"
)

// ScrollHandle exposes imperative scroll controls on a mounted [ScrollView].
type ScrollHandle struct {
	ScrollTo    func(x, y int) // Scrolls to the clamped offset (x, y).
	ScrollToEnd func()         // Scrolls to the bottommost vertical offset and re-engages FollowEnd when enabled.
	AtBottom    func() bool    // Reports whether the viewport is currently at the bottommost vertical offset.
}

// ScrollViewProps configures a scrollable container [ScrollView] with an optional Neo scrollbar.
type ScrollViewProps struct {
	Scroll           *ScrollOffset       // Controlled scroll offset owned by the parent.
	DefaultScroll    ScrollOffset        // Initial scroll offset when Scroll is nil.
	FollowEnd        bool                // Stays pinned to the bottom as content grows until the user scrolls up.
	HideScrollbar    bool                // Hides the vertical scrollbar indicator.
	HorizontalStep   int                 // Horizontal scroll step in cells for Left/Right and Shift+Wheel (default 4).
	ID               string              // Focus and element identifier (auto-generated when Focusable and empty).
	Focusable        bool                // Registers the viewport as a keyboard focus target.
	AutoFocus        bool                // Requests focus automatically when mounted and Focusable is true.
	Style            Style               // Layout and visual style overrides (defaults width and height to 100%).
	OnScroll         func(ScrollOffset)  // Called with the new offset whenever scrolling occurs.
	OnAtBottomChange func(bool)          // Called when the viewport enters or leaves the bottommost vertical offset.
	HandleRef        *Ref[*ScrollHandle] // Populated with imperative scroll controls while mounted.
}

// ScrollView renders a scrollable viewport with keyboard/wheel scrolling and a Neo scrollbar indicator.
func ScrollView(props ScrollViewProps, children ...Node) *Element {
	return scrollViewComp(props, children...)
}

// TabItem describes one tab trigger and content panel in [Tabs].
type TabItem struct {
	ID       string // Unique identifier for selecting and keying this tab.
	Label    string // Text displayed on the tab trigger.
	Icon     string // Optional leading icon displayed before Label.
	Badge    string // Optional trailing counter or badge text shown on the trigger.
	Disabled bool   // Prevents selecting or focusing this tab.
	Content  Node   // Panel content rendered when this tab is active.
}

// TabsProps configures a morphonic Neo [Tabs] switcher.
type TabsProps struct {
	Items           []TabItem       // Ordered tab triggers and their associated panels.
	ActiveID        *string         // Controlled active tab ID owned by the parent.
	DefaultActiveID string          // Initial active tab ID when ActiveID is nil (defaults to the first enabled tab).
	KeepMounted     bool            // Preserves state in inactive panels using [Activity].
	Glass           bool            // Enables translucent frosted-glass material on the tab bar.
	Rounded         Radius          // Corner rounding preset for the tab bar and triggers.
	Role            ColorRole       // Semantic accent color role for the active tab (defaults to [RolePrimary]).
	ID              string          // Element identifier prefix for the container and tab triggers.
	Style           Style           // Layout and visual style overrides for the outer column.
	OnChange        func(id string) // Called with the newly selected tab ID.
}

// Tabs renders a tab strip and the active panel.
func Tabs(props TabsProps) *Element {
	return tabsComp(props)
}

// VirtualListProps configures a windowed [VirtualList].
type VirtualListProps[T any] struct {
	Items             []T                                                  // Slice of data items displayed by the list.
	FollowEnd         bool                                                 // Follow appended items until the user scrolls away.
	ItemHeight        int                                                  // Fixed item height in rows (default 1).
	Selected          *int                                                 // Display index owned by the parent (original slice index when filtered).
	DefaultSelected   int                                                  // Initial selected item index when Selected is nil.
	ItemKey           func(T) string                                       // Stable unique item key. Defaults to the index.
	RenderItem        func(item T, index int, selected, focused bool) Node // Custom row renderer (defaults to plain text via [fmt.Sprint]).
	Filterable        bool                                                 // Enables inline '/' fuzzy filtering bar.
	FilterText        *string                                              // Controlled filter query owned by the parent.
	DefaultFilterText string                                               // Initial uncontrolled filter query.
	FilterKey         func(T) string                                       // Extracts searchable text per item (defaults to [fmt.Sprint]).
	OnFilterChange    func(string)                                         // Called whenever the filter query changes.
	ID                string                                               // Focus and element identifier (auto-generated when empty).
	AutoFocus         bool                                                 // Requests focus automatically when mounted.
	Style             Style                                                // Layout and visual style overrides.
	OnSelect          func(index int, item T)                              // Called when selection moves; index is the item's position in Items.
	OnActivate        func(index int, item T)                              // Called on Enter or click; index is the item's position in Items.
}

// VirtualList renders only visible items inside a viewport, scaling to 100,000+ entries in O(visible) time.
func VirtualList[T any](props VirtualListProps[T]) *Element {
	return genericComponent("VirtualList", props, func(c *Ctx, p VirtualListProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, vpRect := UseMeasure(c)
		hasFilterFeature := p.Filterable || p.FilterText != nil || p.DefaultFilterText != ""
		fb := useFilterBar(c, filterBarOpts{
			Enabled:      hasFilterFeature,
			Interactive:  p.Filterable,
			ParentID:     focus.ID,
			ParentFocus:  focus.Focused,
			FocusParent:  focus.Focus,
			Query:        p.FilterText,
			DefaultQuery: p.DefaultFilterText,
			OnChange:     p.OnFilterChange,
		})
		activeQuery := ""
		if hasFilterFeature {
			activeQuery = fb.query
		}
		prevFilterRef := UseRef(c, activeQuery)
		filtered := useFilteredOrder(c, p.Items, activeQuery, p.FilterKey)
		displayCount := len(p.Items)
		if filtered.active {
			displayCount = len(filtered.index)
		}
		origIndex := func(d int) int {
			if filtered.active {
				return filtered.index[d]
			}
			return d
		}

		selPtr := p.Selected
		defaultSel := p.DefaultSelected
		if filtered.active {
			if p.Selected != nil {
				mapped := -1
				if *p.Selected >= 0 && *p.Selected < len(filtered.pos) && filtered.pos[*p.Selected] >= 0 {
					mapped = filtered.pos[*p.Selected]
				}
				selPtr = &mapped
			}
			if defaultSel >= 0 && defaultSel < len(filtered.pos) && filtered.pos[defaultSel] >= 0 {
				defaultSel = filtered.pos[defaultSel]
			} else {
				defaultSel = 0
			}
		}
		var onSelectIdx, onActivateIdx func(int)
		if p.OnSelect != nil {
			onSelectIdx = func(d int) {
				i := origIndex(d)
				p.OnSelect(i, p.Items[i])
			}
		}
		if p.OnActivate != nil {
			onActivateIdx = func(d int) {
				i := origIndex(d)
				p.OnActivate(i, p.Items[i])
			}
		}

		var rowStyle Style
		innerH := vpRect.H
		if !hasFilterFeature {
			rowStyle = fillStyle(p.Style).Row()
			if vpRect.H > 0 {
				innerH = vpRect.Inset(rowStyle.borderInsetsAt(vpRect.W, vpRect.H)).Inset(rowStyle.Padding).H
			}
		}
		itemH := max(1, p.ItemHeight)
		page := max(1, innerH/itemH)
		if vpRect.H <= 0 {
			page = 12
		}
		view := useRowIndexWindow(c, displayCount, page, itemH, selPtr, false, defaultSel, p.FollowEnd, 0, focus.Focus, onSelectIdx, onActivateIdx)

		if hasFilterFeature && activeQuery != prevFilterRef.Current {
			prevFilterRef.Current = activeQuery
			if p.Selected == nil {
				view.reset()
			}
		}

		count := view.end - view.start
		cache := UseMemo(c, func() []listLabel {
			if p.RenderItem != nil {
				return nil
			}
			return make([]listLabel, count)
		}, count, p.RenderItem != nil, itemH, filtered.active, activeQuery, th.FG, th.Primary, th.FGHighlight, th.FGHighlightBG)
		rows := make([]Node, count)
		stRow := NewStyle().WPct(100).H(itemH).Fixed().Clip()
		for i := range rows {
			idx := view.start + i
			origIdx := origIndex(idx)
			it := p.Items[origIdx]
			selected := idx == view.selected
			key := rowKey(p.ItemKey, it, origIdx)
			if p.RenderItem != nil {
				rows[i] = Box(Props{Key: key, Style: stRow}, p.RenderItem(it, origIdx, selected, fb.hasFocus))
				continue
			}
			label := toLabel(it)
			slot := &cache[idx%count]
			if slot.node != nil && slot.key == key && slot.text == label && slot.selected == selected {
				rows[i] = slot.node
				continue
			}
			rowSt := stRow.Truncate().FGColor(th.FG)
			if selected {
				rowSt = rowSt.FGColor(th.Primary).BGColor(th.FGHighlightBG).Bold()
			}
			var node *Element
			if filtered.active {
				if _, positions, ok := FuzzyMatch(activeQuery, label); ok && len(positions) > 0 {
					baseSt := NewStyle().FGColor(th.FG)
					matchSt := NewStyle().FGColor(th.Primary).Bold().Underline()
					if selected {
						baseSt = NewStyle().FGColor(th.Primary).Bold()
						matchSt = NewStyle().FGColor(th.FGHighlight).Bold().Underline()
					}
					node = RichText(Props{Key: key, Style: rowSt}, styleRuneIndices(label, positions, matchSt, baseSt)...)
				}
			}
			if node == nil {
				node = Text(label, rowSt).Key(key)
			}
			*slot = listLabel{text: label, key: key, selected: selected, node: node}
			rows[i] = node
		}

		if !hasFilterFeature {
			return Row(Props{
				ID:        focus.ID,
				Ref:       measureRef,
				Focusable: true,
				AutoFocus: p.AutoFocus,
				Style:     rowStyle,
				OnWheel:   view.wheel,
				OnKeyDown: view.keyDown,
			},
				rowBody(rows, view.click),
				useScrollbar(c, innerH, page, displayCount, view.start, view.scroll),
			)
		}

		keyDown := func(ev *KeyEvent) {
			if fb.editing {
				return
			}
			if fb.handleKey(ev) {
				return
			}
			view.keyDown(ev)
		}

		filterBar := fb.render(th, filterBarView{
			Key:         "vl-filter",
			Prefix:      "/",
			Placeholder: "Filter…",
			Trailing:    filterCountNode(th, fmt.Sprintf("%d/%d", displayCount, len(p.Items))),
			OnNavKey:    view.keyDown,
		})

		st := fillStyle(p.Style)
		st.FlexDirection = FlexColumn
		return Col(Props{
			ID:        focus.ID,
			Focusable: true,
			AutoFocus: p.AutoFocus,
			Style:     st,
			OnKeyDown: keyDown,
		},
			filterBar,
			Row(Props{Key: "vl-body", Ref: measureRef, Style: NewStyle().WPct(100).Grow(1).Clip(), OnWheel: view.wheel},
				rowBody(rows, view.click),
				useScrollbar(c, vpRect.H, page, displayCount, view.start, view.scroll),
			),
		)
	})
}

// TableColumn defines one column in a [Table].
type TableColumn[T any] struct {
	Title   string                          // Header label displayed at the top of the column.
	Width   int                             // Fixed column width in cells (0 uses Grow).
	Grow    float64                         // Flex grow weight when Width is 0 (default 1).
	Align   TextAlign                       // Horizontal alignment for header and cell content.
	Cell    func(row T, selected bool) Node // Renders the cell node for a row and selection state.
	Compare func(a, b T) int                // Enables interactive header sorting when non-nil (see [CompareOrdered]).
}

// TableProps configures a sortable Neo morphonic data [Table].
type TableProps[T any] struct {
	Columns           []TableColumn[T]       // Column definitions rendered from left to right.
	Rows              []T                    // Row data items displayed by the table.
	Selected          *int                   // Index into Rows of the selected row, owned by the parent.
	DefaultSelected   int                    // Initial selected index into Rows when Selected is nil.
	RowKey            func(T) string         // Stable unique row key. Defaults to the display index.
	Filterable        bool                   // Enables inline '/' fuzzy filtering bar.
	FilterText        *string                // Controlled filter query owned by the parent.
	DefaultFilterText string                 // Initial uncontrolled filter query.
	FilterKey         func(T) string         // Extracts searchable text per row (defaults to [fmt.Sprint]).
	OnFilterChange    func(string)           // Called whenever the filter query changes.
	Bordered          bool                   // Renders box-drawing outer borders and header/column dividers.
	ID                string                 // Focus and element identifier (auto-generated when empty).
	AutoFocus         bool                   // Requests focus automatically when mounted.
	Style             Style                  // Layout and visual style overrides.
	OnSelect          func(index int, row T) // Called when selection moves; index is the row's position in Rows regardless of filter or sort.
	OnActivate        func(index int, row T) // Called on Enter or click; index is the row's position in Rows regardless of filter or sort.
}

// Table renders a Neo morphonic data table with sortable columns, optional fuzzy filtering,
// box-drawing borders, keyboard navigation, and windowed rows.
func Table[T any](props TableProps[T]) *Element {
	return genericComponent("Table", props, func(c *Ctx, p TableProps[T]) Node {
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, bodyRect := UseMeasure(c)

		sortCol, setSortCol := UseState(c, -1)
		sortDesc, setSortDesc := UseState(c, false)
		selRow, setSelRow := useControlValue(c, p.Selected, p.DefaultSelected, nil)
		hasFilterFeature := p.Filterable || p.FilterText != nil || p.DefaultFilterText != ""
		fb := useFilterBar(c, filterBarOpts{
			Enabled:      hasFilterFeature,
			Interactive:  p.Filterable,
			ParentID:     focus.ID,
			ParentFocus:  focus.Focused,
			FocusParent:  focus.Focus,
			Query:        p.FilterText,
			DefaultQuery: p.DefaultFilterText,
			OnChange:     p.OnFilterChange,
		})

		activeQuery := ""
		if hasFilterFeature {
			activeQuery = fb.query
		}
		filtered := useFilteredOrder(c, p.Rows, activeQuery, p.FilterKey)

		var compare func(T, T) int
		var colTitle string
		if sortCol >= 0 && sortCol < len(p.Columns) {
			compare = p.Columns[sortCol].Compare
			colTitle = p.Columns[sortCol].Title
		}
		order := useTableOrder(c, p.Rows, filtered, sortCol, colTitle, compare, sortDesc)

		// Selection is a Rows index; the row window works in display order.
		shown := selRow
		if order.count == 0 {
			shown = -1
		} else if compare != nil {
			inSet := selRow >= 0 && selRow < len(p.Rows) && (!filtered.active || filtered.pos[selRow] >= 0)
			if inSet {
				d := sort.Search(order.count, func(k int) bool {
					a, b := order.index[k], selRow
					if a == b {
						return true
					}
					var res int
					if sortDesc {
						res = compare(p.Rows[b], p.Rows[a])
					} else {
						res = compare(p.Rows[a], p.Rows[b])
					}
					if res != 0 {
						return res > 0
					}
					return a > b
				})
				if d >= order.count || order.index[d] != selRow {
					d = slices.Index(order.index, selRow)
				}
				shown = d
			} else if p.Selected != nil {
				shown = -1
			} else {
				shown = 0
			}
		} else if order.pos != nil {
			if selRow >= 0 && selRow < len(order.pos) && order.pos[selRow] >= 0 {
				shown = order.pos[selRow]
			} else if p.Selected != nil {
				shown = -1
			} else {
				shown = 0
			}
		} else if p.Selected != nil && (*p.Selected < 0 || *p.Selected >= order.count) {
			shown = -1
		}
		rowsIndex := func(d int) int {
			if order.index != nil && d >= 0 && d < len(order.index) {
				return order.index[d]
			}
			return d
		}
		onSelect := func(d int) {
			i := rowsIndex(d)
			setSelRow(i)
			if p.OnSelect != nil {
				p.OnSelect(i, p.Rows[i])
			}
		}
		var onActivate func(int)
		if p.OnActivate != nil {
			onActivate = func(d int) {
				i := rowsIndex(d)
				p.OnActivate(i, p.Rows[i])
			}
		}

		page := bodyRect.H
		if page <= 0 {
			page = 10
		}
		view := useRowIndexWindow(c, order.count, page, 1, &shown, p.Selected == nil, shown, false, 0, focus.Focus, onSelect, onActivate)

		keyDown := view.keyDown
		if hasFilterFeature {
			keyDown = func(ev *KeyEvent) {
				if fb.editing {
					return
				}
				if fb.handleKey(ev) {
					return
				}
				view.keyDown(ev)
			}
		}

		bar := useScrollbar(c, bodyRect.H, page, order.count, view.start, view.scroll)
		width := bodyRect.W
		if width <= 0 {
			winW := 80
			if svc := c.services(); svc != nil {
				if w := svc.WindowSize().W; w > 0 {
					winW = w
				}
			}
			if w, ok := p.Style.Width.Resolve(winW); ok && w > 0 {
				width = w
			} else {
				width = winW
			}
			if !p.Bordered {
				width = max(1, width-2)
			}
		}
		if bar != nil {
			width = max(1, width-1)
		}
		th := UseTheme(c)
		hover, setHover := UseState(c, -1)

		var colW []int
		var gridLine Style
		if p.Bordered {
			colW = borderedColWidths(p.Columns, width)
		} else {
			gridLine = tableStyle(p.Columns, width)
		}

		borderSt := NewStyle().FGColor(th.Border).NoWrapText().Fixed()
		vSep := func() Node { return Text("│", borderSt.W(1).H(1)) }
		ruleNode := func(left, join, right rune) Node {
			if len(colW) == 0 {
				return nil
			}
			return Text(tableRule(left, join, right, colW), borderSt.WPct(100).H(1).Clip())
		}

		wrapRow := func(key string, bg Color, isHeader bool, hoverIdx int, cells []Node) Node {
			var onEnter, onLeave func(*MouseEvent)
			if hoverIdx >= 0 {
				idx := hoverIdx
				onEnter = func(*MouseEvent) { setHover(idx) }
				onLeave = func(*MouseEvent) { setHover(-1) }
			}
			if p.Bordered {
				parts := make([]Node, 0, 2*len(cells)+1)
				for _, cell := range cells {
					parts = append(parts, vSep(), cell)
				}
				if len(cells) > 0 {
					parts = append(parts, vSep())
				}
				rowSt := NewStyle().WPct(100).H(1).Fixed().Clip()
				if bg.IsSet() {
					rowSt.BG = bg
				}
				return Row(Props{
					Key:          key,
					Style:        rowSt,
					OnMouseEnter: onEnter,
					OnMouseLeave: onLeave,
				}, parts...)
			}
			rowSt := gridLine
			if isHeader && bar != nil {
				rowSt.Padding.Right++
			}
			if bg.IsSet() {
				rowSt.BG = bg
			}
			return Grid(Props{
				Key:          key,
				Style:        rowSt,
				OnMouseEnter: onEnter,
				OnMouseLeave: onLeave,
			}, cells...)
		}

		titles := make([]Node, len(p.Columns))
		for i, col := range p.Columns {
			title, suffix := col.Title, ""
			var onSort func(*MouseEvent)
			if col.Compare != nil {
				if i == sortCol {
					suffix = " ↑"
					if sortDesc {
						suffix = " ↓"
					}
				} else {
					title += " ↕"
				}
				colIdx := i
				onSort = func(ev *MouseEvent) {
					ev.StopPropagation()
					setSortDesc(sortCol == colIdx && !sortDesc)
					setSortCol(colIdx)
				}
			}
			textSt := NewStyle().FGColor(th.FGSecondary).Bold()
			// Preserve active sort direction even when the column title is clipped.
			var status Node
			if suffix != "" {
				status = Text(suffix, textSt.Fixed().NoWrapText())
			}
			rowSt := NewStyle().WPct(100).H(1).Clip()
			switch col.Align {
			case TextRight:
				rowSt.JustifyContent = JustifyEnd
			case TextCenter:
				rowSt.JustifyContent = JustifyCenter
			}
			if p.Bordered {
				rowSt = rowSt.W(colW[i]).Fixed().PadXY(borderedCellPad(colW[i]), 0)
			}
			cellProps := Props{Style: rowSt}
			if onSort != nil {
				cellProps.Style.MouseShape = MouseShapePointer
				cellProps.OnClick = onSort
			}
			titles[i] = Row(cellProps, Text(title, textSt.Truncate()), status)
		}
		header := wrapRow("", NoColor, true, -1, titles)

		bodyNodes := make([]Node, 0, view.end-view.start)
		for i := view.start; i < view.end; i++ {
			origIdx := rowsIndex(i)
			item := p.Rows[origIdx]
			selected := i == view.selected
			var rowBG Color
			if selected {
				rowBG = th.BGTinted
				if fb.hasFocus {
					rowBG = th.FGHighlightBG
				}
			} else if i == hover {
				rowBG = th.BGSecondaryHover
			}
			cells := make([]Node, len(p.Columns))
			for j, col := range p.Columns {
				cellSt := NewStyle().Clip()
				if p.Bordered {
					cellSt = cellSt.W(colW[j]).H(1).Fixed().PadXY(borderedCellPad(colW[j]), 0)
				}
				switch col.Align {
				case TextRight:
					cellSt.JustifyContent = JustifyEnd
				case TextCenter:
					cellSt.JustifyContent = JustifyCenter
				}
				if selected && j == 0 {
					cellSt.FG = th.Primary
				}
				var content Node
				if col.Cell != nil {
					content = col.Cell(item, selected)
				}
				cells[j] = Row(Props{Style: cellSt}, content)
			}
			bodyNodes = append(bodyNodes, wrapRow(rowKey(p.RowKey, item, origIdx), rowBG, false, i, cells))
		}

		showFilterBar := hasFilterFeature && (fb.editing || fb.query != "")
		filterBar := fb.render(th, filterBarView{
			Key:         "tbl-filter",
			Prefix:      "/",
			Placeholder: "Filter…",
			Trailing:    filterCountNode(th, fmt.Sprintf("%d/%d", order.count, len(p.Rows))),
			OnNavKey:    view.keyDown,
		})

		body := Row(Props{Key: "tbl-body", Ref: measureRef, Style: NewStyle().WPct(100).Grow(1).Clip(), OnWheel: view.wheel},
			Col(Props{
				Style:   NewStyle().Grow(1).HPct(100).Clip().CursorShape(MouseShapePointer),
				OnClick: view.click,
			}, bodyNodes...),
			bar,
		)

		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Pct(100)
		}
		if st.Height.IsAuto() {
			overhead, maxH := 5, 14
			if p.Bordered {
				overhead, maxH = 4, 16
			}
			if showFilterBar {
				overhead++
			}
			st.Height = Cells(min(maxH, order.count+overhead))
		}
		st.FlexDirection = FlexColumn

		if p.Bordered {
			return Box(Props{
				ID:        focus.ID,
				Focusable: true,
				AutoFocus: p.AutoFocus,
				Style:     st,
				OnKeyDown: keyDown,
			},
				filterBar,
				ruleNode('┌', '┬', '┐'),
				header,
				ruleNode('├', '┼', '┤'),
				body,
				ruleNode('└', '┴', '┘'),
			)
		}

		if st.Padding == (Edges{}) {
			st.Padding = PadXY(1, 0)
		}
		return Surface(SurfaceProps{
			ID:        focus.ID,
			Focusable: true,
			AutoFocus: p.AutoFocus,
			Elevation: 2,
			Focused:   fb.hasFocus && order.count == 0,
			Style:     st,
			OnKeyDown: keyDown,
		},
			filterBar,
			header,
			Divider(),
			body,
		)
	})
}

// CompareOrdered compares table rows by an ordered field.
func CompareOrdered[Row any, T cmp.Ordered](fn func(Row) T) func(a, b Row) int {
	return func(a, b Row) int {
		return cmp.Compare(fn(a), fn(b))
	}
}

// TreeNode describes a node in a hierarchical [Tree].
type TreeNode struct {
	ID       string     // Unique identifier used for selection, expansion state, and row keys.
	Label    string     // Display text rendered for this node.
	Icon     string     // Optional icon displayed before Label.
	Expanded bool       // Initial expansion state when the node has children.
	Children []TreeNode // Nested child nodes shown while expanded.
}

// TreeProps configures an interactive hierarchical [Tree].
type TreeProps struct {
	Roots             []TreeNode                                       // Top-level nodes of the tree.
	SelectedID        *string                                          // Controlled selected node ID owned by the parent.
	DefaultSelectedID string                                           // Initial selected node ID when SelectedID is nil.
	Connectors        Border                                           // Branch connector glyphs (supports [BorderSingle], [BorderRounded], [BorderHeavy], [BorderDouble], [BorderASCII]; [BorderNone] disables).
	OpenIcon          string                                           // Disclosure indicator for expanded parent nodes (defaults to "▾").
	ClosedIcon        string                                           // Disclosure indicator for collapsed parent nodes (defaults to "▸").
	ScrollOff         int                                              // Vertical context margin (in rows) kept around the selected node.
	RenderNode        func(node TreeNode, selected, focused bool) Node // Custom content renderer placed after branch connectors and caret.
	ID                string                                           // Focus and element identifier (auto-generated when empty).
	AutoFocus         bool                                             // Requests focus automatically when mounted.
	Style             Style                                            // Layout and visual style overrides.
	OnSelect          func(TreeNode)                                   // Called when selection moves to a node.
	OnActivate        func(TreeNode)                                   // Called when a node is activated with Enter, Space, or click.
}

// Tree renders an interactive collapsible hierarchical tree view.
func Tree(props TreeProps) *Element {
	return treeComp(props)
}

// AccordionItem defines a disclosure section in an [Accordion].
type AccordionItem struct {
	ID       string // Unique identifier tracking open state and keying this section.
	Title    string // Header label shown on the section toggle button.
	Expanded bool   // Initial open state when the accordion mounts.
	Content  Node   // Body node rendered while the section is expanded.
}

// AccordionProps configures a collapsible Neo morphonic [Accordion].
type AccordionProps struct {
	Items    []AccordionItem // Ordered disclosure sections rendered in the stack.
	Multiple bool            // Allows more than one section to stay open at the same time.
	ID       string          // Element identifier prefix for the container and section headers.
	Style    Style           // Layout and visual style overrides.
}

// Accordion renders a stack of collapsible Neo morphonic disclosure panels.
func Accordion(props AccordionProps) *Element {
	return accordionComp(props)
}

// HelpBarProps configures optional styling and expandable full-help behavior for [HelpBar].
type HelpBarProps struct {
	Separator        string     // Text drawn between adjacent shortcut hints in the compact bar.
	Expandable       bool       // Shows a '?' toggle chip and binds '?' to toggle the categorized full-help grid.
	Expanded         *bool      // Controlled expanded state for the full-help grid owned by the parent.
	DefaultExpanded  bool       // Initial expanded state when Expanded is nil.
	OnExpandedChange func(bool) // Called when the full-help grid expands or collapses.
	Style            Style      // Layout and visual style overrides (TextAlign aligns the compact hint row).
}

// HelpBar renders enabled command shortcuts. Clicking a hint invokes its
// Action or Handler (with [KeyUnknown] when using Handler, since there was no
// physical keystroke).
func HelpBar(commands []CommandItem, props ...HelpBarProps) *Element {
	var p HelpBarProps
	if len(props) > 0 {
		p = props[0]
	}
	return helpBarComp(helpBarBag{commands: commands, props: p})
}

func fillStyle(st Style) Style {
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		st.Height = Pct(100)
	}
	return st
}

func rowBody(rows []Node, click func(*MouseEvent)) Node {
	return Col(Props{Style: NewStyle().Flex(1).HPct(100).Clip(), OnClick: click}, rows...)
}

type atBottomState struct {
	known bool
	value bool
}

type scrollActions struct {
	scrollTo    func(x, y int)
	scrollToEnd func()
	atBottom    func() bool
}

var scrollViewComp = Component(func(c *Ctx, p ScrollViewProps) Node {
	nodeRef := UseRef(c, (*HostNode)(nil))
	offset, setOffset := useControlValue(c, p.Scroll, p.DefaultScroll, p.OnScroll)
	offsetRef := UseRef(c, offset)
	followingRef := UseRef(c, p.FollowEnd)
	prevFollowRef := UseRef(c, p.FollowEnd)
	atBottomRef := UseRef(c, atBottomState{})
	actionsRef := UseRef(c, scrollActions{})
	contentH, setContentH := UseState(c, 0)
	viewH, setViewH := UseState(c, 0)

	reportAtBottom := func(at bool) {
		st := atBottomRef.Current
		if !st.known {
			atBottomRef.Current = atBottomState{known: true, value: at}
			return
		}
		if st.value != at {
			atBottomRef.Current.value = at
			if p.OnAtBottomChange != nil {
				p.OnAtBottomChange(at)
			}
		}
	}

	applyScroll := func(x, y int, updateFollow bool) {
		n := nodeRef.Current
		cur := offsetRef.Current
		nx, ny := max(0, x), max(0, y)
		maxY := 0
		if n != nil {
			maxX, my := n.ScrollBounds()
			maxY = my
			nx = max(0, min(maxX, x))
			ny = max(0, min(maxY, y))
		}
		if updateFollow {
			if ny < maxY {
				followingRef.Current = false
			} else if p.FollowEnd {
				followingRef.Current = true
			}
		}
		if n != nil && (n.ContentRect().H > 0 || !n.Bounds().Empty()) {
			reportAtBottom(ny >= maxY)
		}
		next := ScrollOffset{X: nx, Y: ny}
		if next != cur {
			offsetRef.Current = next
			setOffset(next)
		}
	}

	scrollToEnd := func() {
		if p.FollowEnd {
			followingRef.Current = true
		}
		n := nodeRef.Current
		if n == nil {
			return
		}
		maxX, maxY := n.ScrollBounds()
		cur := offsetRef.Current
		nx := max(0, min(maxX, cur.X))
		if n.ContentRect().H > 0 || !n.Bounds().Empty() {
			reportAtBottom(true)
		}
		next := ScrollOffset{X: nx, Y: maxY}
		if next != cur {
			offsetRef.Current = next
			setOffset(next)
		}
	}

	atBottom := func() bool {
		n := nodeRef.Current
		if n == nil {
			return p.FollowEnd
		}
		_, maxY := n.ScrollBounds()
		return offsetRef.Current.Y >= maxY
	}

	syncMetrics := func() {
		n := nodeRef.Current
		if n == nil {
			return
		}
		maxX, maxY := n.ScrollBounds()
		vh := n.ContentRect().H
		ch := vh + maxY
		if vh != viewH {
			setViewH(vh)
		}
		if ch != contentH {
			setContentH(ch)
		}
		cur := offsetRef.Current
		nx, ny := cur.X, cur.Y
		if p.Scroll == nil {
			nx = max(0, min(maxX, cur.X))
			if p.FollowEnd && followingRef.Current {
				ny = maxY
			} else {
				ny = max(0, min(maxY, cur.Y))
			}
			if nx != cur.X || ny != cur.Y {
				next := ScrollOffset{X: nx, Y: ny}
				offsetRef.Current = next
				setOffset(next)
			}
		} else if p.FollowEnd && followingRef.Current && cur.Y != maxY {
			ny = maxY
			next := ScrollOffset{X: nx, Y: ny}
			offsetRef.Current = next
			setOffset(next)
		}
		if vh > 0 || !n.Bounds().Empty() {
			reportAtBottom(ny >= maxY)
		}
	}

	hStep := p.HorizontalStep
	if hStep <= 0 {
		hStep = 4
	}
	scrollX := func(delta int) bool {
		n := nodeRef.Current
		if n == nil {
			return false
		}
		maxX, _ := n.ScrollBounds()
		cur := offsetRef.Current
		if maxX <= 0 && cur.X <= 0 {
			return false
		}
		nx := max(0, min(maxX, cur.X+delta))
		if nx != cur.X {
			next := ScrollOffset{X: nx, Y: cur.Y}
			offsetRef.Current = next
			setOffset(next)
		}
		return true
	}
	onKeyDown := func(ev *KeyEvent) {
		if ev.Mod != ModNone {
			return
		}
		switch ev.Key {
		case KeyLeft:
			if scrollX(-hStep) {
				ev.StopPropagation()
				ev.PreventDefault()
			}
		case KeyRight:
			if scrollX(hStep) {
				ev.StopPropagation()
				ev.PreventDefault()
			}
		case KeyUp, KeyDown, KeyPageUp, KeyPageDown, KeyHome, KeyEnd:
			n := nodeRef.Current
			if n == nil {
				return
			}
			_, maxY := n.ScrollBounds()
			if maxY <= 0 {
				return
			}
			page := max(1, n.ContentRect().H-1)
			cur := offsetRef.Current
			var targetY int
			switch ev.Key {
			case KeyUp:
				targetY = cur.Y - 1
			case KeyDown:
				targetY = cur.Y + 1
			case KeyPageUp:
				targetY = cur.Y - page
			case KeyPageDown:
				targetY = cur.Y + page
			case KeyHome:
				targetY = 0
			case KeyEnd:
				targetY = maxY
			}
			applyScroll(cur.X, targetY, true)
			ev.StopPropagation()
			ev.PreventDefault()
		}
	}
	onWheel := func(ev *MouseEvent) {
		var dx int
		switch {
		case ev.Mod.Has(ModShift) && ev.Action == MouseWheelUp:
			dx = -hStep
		case ev.Mod.Has(ModShift) && ev.Action == MouseWheelDown:
			dx = hStep
		case ev.Action == MouseWheelLeft:
			dx = -hStep
		case ev.Action == MouseWheelRight:
			dx = hStep
		default:
			return
		}
		if scrollX(dx) {
			ev.StopPropagation()
			ev.PreventDefault()
		}
	}

	UseInsertionEffect(c, func() Cleanup {
		offsetRef.Current = offset
		if p.FollowEnd != prevFollowRef.Current {
			prevFollowRef.Current = p.FollowEnd
			followingRef.Current = p.FollowEnd
		}
		actionsRef.Current = scrollActions{
			scrollTo:    func(x, y int) { applyScroll(x, y, true) },
			scrollToEnd: scrollToEnd,
			atBottom:    atBottom,
		}
		return nil
	})
	UseImperativeHandle(c, p.HandleRef, func() *ScrollHandle {
		return &ScrollHandle{
			ScrollTo: func(x, y int) {
				if fn := actionsRef.Current.scrollTo; fn != nil {
					fn(x, y)
				}
			},
			ScrollToEnd: func() {
				if fn := actionsRef.Current.scrollToEnd; fn != nil {
					fn()
				}
			},
			AtBottom: func() bool {
				if fn := actionsRef.Current.atBottom; fn != nil {
					return fn()
				}
				return false
			},
		}
	}, OnMount)

	// A scroll view needs a focus target, but doesn't render focus styling.
	autoID := UseID(c)
	focusID := p.ID
	if p.Focusable && focusID == "" {
		focusID = autoID
	}
	services := c.services()
	UseLayoutEffect(c, func() Cleanup {
		if !p.Focusable || services == nil {
			return nil
		}
		unregister := services.registerFocus(focusID, p.AutoFocus)
		return unregister
	}, focusID, p.Focusable, p.AutoFocus)

	st := fillStyle(p.Style).Row()

	barH := viewH
	if p.HideScrollbar {
		barH = 0
	}
	bar := useScrollbar(c, barH, viewH, contentH, offset.Y, func(y int) { applyScroll(offsetRef.Current.X, y, true) })

	return Row(Props{Style: st},
		Col(Props{
			ID:        focusID,
			Focusable: p.Focusable,
			AutoFocus: p.AutoFocus,
			Ref:       nodeRef,
			Scroll:    &offset,
			Style:     NewStyle().Flex(1).HPct(100).Scroll(),
			OnLayout: func(Rect) {
				syncMetrics()
			},
			OnKeyDown: onKeyDown,
			OnWheel:   onWheel,
			OnScroll: func(next ScrollOffset) {
				applyScroll(next.X, next.Y, true)
			},
		}, c.Children()...),
		bar,
	)
})

// enabledItem searches in the requested direction, returning fallback if none match.
func enabledItem(count, start, direction, fallback int, disabled func(int) bool) int {
	for i := start; i >= 0 && i < count; i += direction {
		if !disabled(i) {
			return i
		}
	}
	return fallback
}

// nearestEnabled searches from start in dir, falling back to the opposite direction.
func nearestEnabled(count, start, dir, fallback int, disabled func(int) bool) int {
	if i := enabledItem(count, start, dir, -1, disabled); i >= 0 {
		return i
	}
	return enabledItem(count, start, -dir, fallback, disabled)
}

// windowReveal adjusts top so index sel stays inside [top, top+page) while
// clamping top to [0, max(0, total-page)].
func windowReveal(top, sel, page, total int) int {
	return max(0, min(total-page, max(sel-page+1, min(top, sel))))
}

// windowRevealMargin behaves like windowReveal while keeping margin context rows
// above and below sel when possible.
func windowRevealMargin(top, sel, page, total, margin int) int {
	if margin <= 0 || page <= 1 {
		return windowReveal(top, sel, page, total)
	}
	if total <= page {
		return 0
	}
	m := min(margin, (page-1)/2)
	if sel-m < top {
		top = sel - m
	}
	if sel+m >= top+page {
		top = sel + m - page + 1
	}
	return max(0, min(total-page, top))
}

var tabsComp = Component(func(c *Ctx, p TabsProps) Node {
	activeState, selectTab := useControlValue(c, p.ActiveID, p.DefaultActiveID, p.OnChange)
	disabled := func(i int) bool { return p.Items[i].Disabled }
	if p.ActiveID == nil && !slices.ContainsFunc(p.Items, func(it TabItem) bool { return it.ID == activeState && !it.Disabled }) {
		if i := enabledItem(len(p.Items), 0, 1, -1, disabled); i >= 0 {
			activeState = p.Items[i].ID
		}
	}
	base := UseID(c)
	if p.ID != "" {
		base = p.ID
	}
	triggerID := func(id string) string { return suffixID(base, "tab-"+id) }
	app := UseApp(c)
	keys := func(ev *KeyEvent) {
		if ev.Mod != ModNone {
			return
		}
		i := slices.IndexFunc(p.Items, func(it TabItem) bool { return triggerID(it.ID) == ev.Target.ID() })
		if i < 0 {
			return
		}
		start, step := i+1, 1
		switch ev.Key {
		case KeyHome:
			start = 0
		case KeyEnd:
			start, step = len(p.Items)-1, -1
		case KeyLeft:
			start, step = i-1, -1
		case KeyRight:
		default:
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
		next := enabledItem(len(p.Items), start, step, i, disabled)
		if next != i {
			id := p.Items[next].ID
			app.SetFocus(triggerID(id))
			selectTab(id)
		}
	}

	th := UseTheme(c)
	triggers := make([]Node, 0, len(p.Items))
	var activeContent Node
	var activityPanels []Node

	activeRole := p.Role
	if activeRole == RoleDefault {
		activeRole = RolePrimary
	}
	activeAccent := th.RoleColor(activeRole)
	activeBG := Mix(th.BGSecondary, th.ShadowLight, .72)
	if th.Mode == ModeLight {
		activeBG = th.ShadowLight
	}
	if p.Role != RoleDefault {
		activeBG = Mix(activeBG, activeAccent, .18)
	}

	for _, item := range p.Items {
		isActive := item.ID == activeState
		btnStyle := NewStyle().PadXY(2, 0)
		role := RoleDefault
		if isActive {
			role = activeRole
			btnStyle = btnStyle.BGColor(activeBG).FGColor(th.FGHighlight).Bold()
		} else if !item.Disabled {
			btnStyle = btnStyle.FGColor(th.FGSecondary)
		}
		btnProps := ButtonProps{
			ID: triggerID(item.ID), Label: item.Label, Icon: item.Icon,
			Compact: true, Variant: ButtonText, Rounded: p.Rounded, Role: role,
			Disabled: item.Disabled,
			Style:    btnStyle,
			OnClick:  func() { selectTab(item.ID) },
		}
		var countNode Node
		if item.Badge != "" {
			countColor := Mix(th.BG, th.FGSecondary, .72)
			if isActive {
				countColor = activeAccent
			}
			countNode = Text(item.Badge, NewStyle().FGColor(countColor).NoWrapText().Fixed())
		}
		triggers = append(triggers, Button(btnProps, countNode).Key("trig-"+item.ID))

		if p.KeepMounted {
			activityPanels = append(activityPanels, Activity(isActive,
				Box(Props{Style: NewStyle().WPct(100).Flex(1)}, item.Content),
			).Key("panel-"+item.ID))
		} else if isActive {
			activeContent = Box(Props{Style: NewStyle().WPct(100).Flex(1)}, item.Content).Key("panel-" + item.ID)
		}
	}

	bar := Surface(SurfaceProps{
		ID: suffixID(p.ID, "bar"), Elevation: -1, Glass: p.Glass, Rounded: p.Rounded, OnKeyDown: keys,
		Style: NewStyle().Row().WrapItems().Align(AlignCenter).GapXY(1, 1).PadXY(1, 0).Fixed(),
	}, triggers...)

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexColumn
	if st.Gap == 0 {
		st.Gap = 1
	}

	if p.KeepMounted {
		children := make([]Node, 0, 1+len(activityPanels))
		children = append(children, bar)
		children = append(children, activityPanels...)
		return Col(Props{ID: p.ID, Style: st}, children...)
	}
	return Col(Props{ID: p.ID, Style: st}, bar, activeContent)
})

// Keep the grab point in terminal cells across renders. The scroll offset
// can be in cells or items, including lists with multi-row items.
func useScrollbar(c *Ctx, height, page, total, top int, scroll func(int)) Node {
	th := UseTheme(c)
	grab := UseRef(c, 0)
	hover, setHover := UseState(c, false)
	if height < 2 || page <= 0 || total <= page {
		return nil
	}
	size := min(height-1, max(1, int(math.Round(float64(height)*float64(page)/float64(total)))))
	limit, travel := total-page, height-size
	top = max(0, min(top, limit))
	start := int(math.Round(float64(top) * float64(travel) / float64(limit)))
	seek := func(y int) {
		offset := max(0, min(travel, y-grab.Current))
		scroll(int(math.Round(float64(offset) * float64(limit) / float64(travel))))
	}
	thumb := "▎"
	if hover {
		thumb = "▌"
	}
	// Two plain runs keep the thumb independent of the track without
	// allocating wrapped Span slices for every screen row on scroll.
	column := func(mark string, rows int) string {
		return strings.Repeat(mark+"\n", rows-1) + mark
	}
	run := NewStyle().W(1).NoWrapText().IgnorePointer().Fixed()
	return Box(Props{
		Style:        NewStyle().W(1).HPct(100).Fixed().CursorShape(MouseShapeGrab).Clip(),
		OnMouseEnter: func(*MouseEvent) { setHover(true) },
		OnMouseLeave: func(*MouseEvent) { setHover(false) },
		OnMouseDown: func(ev *MouseEvent) {
			if ev.Button != MouseLeft {
				return
			}
			ev.StopPropagation()
			grab.Current = ev.LocalY - start
			if grab.Current < 0 || grab.Current >= size {
				grab.Current = size / 2
				seek(ev.LocalY)
			}
		},
		OnClick: func(ev *MouseEvent) { ev.StopPropagation() },
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action == MouseDrag {
				ev.StopPropagation()
				seek(ev.LocalY)
			}
		},
		OnWheel: wheelRows(func(delta int) { scroll(max(0, min(limit, top+delta))) }),
	},
		Text(column("▎", height), run.H(height).FGColor(th.BorderDisabled)),
		Text(column(thumb, size), run.H(size).Absolute().TopOffset(start).LeftOffset(0).FGColor(th.Primary)),
	)
}

func wheelRows(move func(int)) func(*MouseEvent) {
	return func(ev *MouseEvent) {
		delta := 3
		switch ev.Action {
		case MouseWheelUp:
			delta = -delta
		case MouseWheelDown:
		default:
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
		move(delta)
	}
}

type rowPosition struct {
	selected, top int
	following     bool
	manual        bool // Wheel scrolling may leave the selection outside the window.
}

type rowWindow struct {
	start, end, selected int
	position             rowPosition
	keyDown              func(*KeyEvent)
	wheel                func(*MouseEvent)
	click                func(*MouseEvent)
	scroll               func(int)
	jump                 func(int)
	reset                func()
}

// useRowIndexWindow manages windowed row selection, scrolling, and keyboard/mouse input
// over a virtual sequence of count items without requiring a materialized backing slice.
// A negative *selected represents "no selection" (e.g. a controlled selection filtered out).
func useRowIndexWindow(c *Ctx, count, page, itemHeight int, selected *int, accepts bool, defaultSelected int, followEnd bool, scrollOff int, focus func(), onSelect, onActivate func(int)) rowWindow {
	posRef := UseRef(c, rowPosition{following: followEnd && selected == nil, selected: defaultSelected})
	return usePositionedRowWindow(c, count, page, itemHeight, selected, accepts, followEnd, scrollOff, focus, onSelect, onActivate, posRef.Current, posRef)
}

func usePositionedRowWindow(c *Ctx, count, page, itemHeight int, selected *int, accepts, followEnd bool, scrollOff int, focus func(), onSelect, onActivate func(int), pos rowPosition, posRef *Ref[rowPosition]) rowWindow {
	last := count - 1
	maxTop := max(0, count-page)
	clamp := func(i int) int {
		if last < 0 {
			return -1
		}
		return max(0, min(i, last))
	}
	reveal := func(top, i int) int { return windowRevealMargin(top, i, page, count, scrollOff) }

	followEnd = followEnd && selected == nil
	_, bump := UseUpdater(c, uint64(0))
	if selected != nil {
		pos.following = false
		want := -1
		if *selected >= 0 && last >= 0 {
			want = clamp(*selected)
		}
		if pos.selected != want {
			pos.selected, pos.manual = want, false
		}
	} else if followEnd && pos.following {
		pos.selected, pos.top = last, maxTop
	}
	if selected == nil || pos.selected >= 0 {
		pos.selected = clamp(pos.selected)
	}
	pos.top = max(0, min(pos.top, maxTop))
	if !pos.manual && pos.selected >= 0 {
		pos.top = reveal(pos.top, pos.selected)
	}
	committed := pos
	UseLayoutEffect(c, func() Cleanup {
		posRef.Current = committed
		return nil
	})

	set := func(next rowPosition) {
		if posRef.Current != next {
			posRef.Current = next
			bump(incrementCounter)
		}
	}
	move := func(i int) {
		if count == 0 {
			return
		}
		i = clamp(i)
		cur := posRef.Current
		if selected == nil || accepts || i == cur.selected {
			set(rowPosition{following: followEnd && i == last, selected: i, top: reveal(cur.top, i)})
		}
		if onSelect != nil {
			onSelect(i)
		}
	}
	reset := func() {
		next := rowPosition{following: followEnd, selected: 0, top: 0}
		committed = next
		set(next)
	}
	keyDown := func(ev *KeyEvent) {
		if ev.Mod&(ModAlt|ModCtrl|ModSuper) != 0 {
			return
		}
		i := posRef.Current.selected
		switch {
		case ev.Key == KeyUp || ev.Matches("k"):
			if i < 0 {
				i = last
			} else {
				i--
			}
		case ev.Key == KeyDown || ev.Matches("j"):
			if i < 0 {
				i = 0
			} else {
				i++
			}
		case ev.Key == KeyPageUp:
			if i < 0 {
				i = 0
			} else {
				i -= page
			}
		case ev.Key == KeyPageDown:
			if i < 0 {
				i = 0
			} else {
				i += page
			}
		case ev.Key == KeyHome:
			i = 0
		case ev.Key == KeyEnd:
			i = last
		case ev.Key == KeyEnter && onActivate != nil:
			ev.StopPropagation()
			ev.PreventDefault()
			if i >= 0 && i <= last {
				onActivate(i)
			}
			return
		default:
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
		move(i)
	}
	scroll := func(top int) {
		next := posRef.Current
		next.top = max(0, min(maxTop, top))
		next.manual = true
		next.following = followEnd && next.top == maxTop
		set(next)
	}
	wheel := wheelRows(func(delta int) { scroll(posRef.Current.top + delta) })
	// One delegated click listener per viewport. Each row occupies an exact
	// number of cells, so scrolling never needs to rebind per-row closures.
	end := min(count, pos.top+page)
	click := func(ev *MouseEvent) {
		i := pos.top + ev.LocalY/itemHeight
		if ev.LocalY < 0 || i >= end {
			return
		}
		ev.StopPropagation()
		focus()
		move(i)
		if onActivate != nil {
			onActivate(i)
		}
	}
	return rowWindow{
		start: pos.top, end: end, selected: pos.selected, position: pos,
		keyDown: keyDown, wheel: wheel, click: click, scroll: scroll, jump: move, reset: reset,
	}
}

// selected, when set, is the selection a caller owns; accepts reports that the
// caller always takes the selection it is offered through onSelect.
func useRowWindow[T any](c *Ctx, rows []T, page, itemHeight int, selected *int, accepts bool, defaultSelected int, followEnd bool, scrollOff int, focus func(), onSelect, onActivate func(int, T)) rowWindow {
	var selFn, actFn func(int)
	if onSelect != nil {
		selFn = func(i int) { onSelect(i, rows[i]) }
	}
	if onActivate != nil {
		actFn = func(i int) { onActivate(i, rows[i]) }
	}
	return useRowIndexWindow(c, len(rows), page, itemHeight, selected, accepts, defaultSelected, followEnd, scrollOff, focus, selFn, actFn)
}

func rowKey[T any](key func(T) string, row T, index int) string {
	if key != nil {
		return key(row)
	}
	return strconv.Itoa(index)
}

func filterKeyOf[T any](fn func(T) string, item T) string {
	if fn != nil {
		return fn(item)
	}
	return toLabel(item)
}

func filterCountNode(th Theme, text string) Node {
	if text == "" {
		return nil
	}
	return Text(text, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed())
}

type filterBarOpts struct {
	Enabled      bool
	Interactive  bool
	ParentID     string
	ParentFocus  bool
	FocusParent  func()
	Query        *string
	DefaultQuery string
	OnChange     func(string)
}

type filterBarView struct {
	Key         string
	Prefix      string
	Placeholder string
	IdleHint    string
	AlwaysShow  bool
	Trailing    Node
	OnNavKey    func(*KeyEvent)
	OnSubmit    func(string)
	OnEscape    func()
	OnTab       func(*KeyEvent)
}

type filterBarHandle struct {
	query     string
	editing   bool
	hasFocus  bool
	setQuery  func(string)
	open      func()
	openWith  func(string)
	close     func(clear, restoreFocus bool)
	handleKey func(ev *KeyEvent) bool
	render    func(th Theme, v filterBarView) Node
}

// useFilterBar manages an inline filter/search bar backed by a real [Input], automatically
// closing editing mode when focus leaves the bar and preserving parent navigation keys.
func useFilterBar(c *Ctx, opts filterBarOpts) filterBarHandle {
	query, setQuery := useControlValue(c, opts.Query, opts.DefaultQuery, opts.OnChange)
	editing, setEditing := UseState(c, false)
	openingRef := UseRef(c, false)
	filterID := suffixID(opts.ParentID, "filter")

	services := c.services()
	filterFocused := opts.Enabled && services != nil && services.ActiveFocusID() == filterID
	reportFilterFocused := useLiveBool(c, filterFocused, func() bool {
		return opts.Enabled && services != nil && services.ActiveFocusID() == filterID
	})
	UseLayoutEffect(c, func() Cleanup {
		if !opts.Enabled || services == nil {
			openingRef.Current = false
			return nil
		}
		unsub := services.subscribeFocus(func(activeID string) {
			reportFilterFocused(activeID == filterID)
		})
		reportFilterFocused(services.ActiveFocusID() == filterID)
		return unsub
	}, opts.Enabled, filterID)
	UseLayoutEffect(c, func() Cleanup {
		if editing && openingRef.Current {
			openingRef.Current = false
			if services != nil && services.ActiveFocusID() != filterID {
				setEditing(false)
			}
		}
		return nil
	}, editing)

	if editing && (!opts.Enabled || !opts.Interactive || (services != nil && !filterFocused && !openingRef.Current)) {
		openingRef.Current = false
		editing = false
		setEditing(false)
	}

	openBar := func() {
		if !opts.Enabled || !opts.Interactive {
			return
		}
		if editing {
			if services != nil {
				services.SetFocus(filterID)
			}
			return
		}
		// Let the mounted Input{AutoFocus: true} take focus during commit rather than
		// calling SetFocus(filterID) synchronously before reconcile(), so modal FocusTrap
		// return targets record the opener instead of the not-yet-mounted filter input.
		openingRef.Current = true
		setEditing(true)
	}
	openWith := func(next string) {
		if !opts.Enabled || !opts.Interactive {
			return
		}
		if next != query {
			setQuery(next)
		}
		if editing {
			if services != nil {
				services.SetFocus(filterID)
			}
			return
		}
		openingRef.Current = true
		setEditing(true)
	}
	closeBar := func(clear, restoreFocus bool) {
		openingRef.Current = false
		if editing {
			setEditing(false)
		}
		if clear && query != "" {
			setQuery("")
		}
		if restoreFocus && opts.FocusParent != nil {
			opts.FocusParent()
		}
	}
	handleKey := func(ev *KeyEvent) bool {
		if !opts.Enabled || !opts.Interactive || ev.Mod.Has(ModAlt) {
			return false
		}
		if ev.Matches("/") {
			ev.StopPropagation()
			ev.PreventDefault()
			openBar()
			return true
		}
		if query != "" && ev.Key == KeyEscape && ev.Mod == ModNone {
			ev.StopPropagation()
			ev.PreventDefault()
			setQuery("")
			return true
		}
		return false
	}

	render := func(th Theme, v filterBarView) Node {
		if !opts.Enabled || (!editing && !v.AlwaysShow && query == "") {
			return nil
		}
		prefix := v.Prefix
		if prefix == "" {
			prefix = "/"
		}
		if editing {
			inputPad := PadXY(1, 0)
			rightPad := 0
			if v.Trailing != nil {
				inputPad = PadTRBL(0, 0, 0, 1)
				rightPad = 1
			}
			inputSt := NewStyle().Grow(1).Basis(Cells(0)).H(1).BGColor(th.BGTinted)
			inputSt.Padding = inputPad
			return Row(Props{
				Key:   v.Key,
				Style: NewStyle().WPct(100).H(1).Fixed().BGColor(th.BGTinted).PadTRBL(0, rightPad, 0, 0).GapAll(1).Align(AlignCenter).Clip(),
				OnKeyDown: func(ev *KeyEvent) {
					if ev.Mod.Has(ModAlt) {
						return
					}
					switch ev.Key {
					case KeyEscape:
						ev.StopPropagation()
						ev.PreventDefault()
						if v.OnEscape != nil {
							v.OnEscape()
						} else {
							closeBar(true, true)
						}
					case KeyTab, KeyBackTab:
						if v.OnTab != nil {
							v.OnTab(ev)
						}
					case KeyUp, KeyDown, KeyPageUp, KeyPageDown:
						if v.OnNavKey != nil {
							v.OnNavKey(ev)
						}
					}
				},
			},
				Input(InputProps{
					ID:          filterID,
					AutoFocus:   true,
					Value:       &query,
					Prefix:      prefix,
					Placeholder: v.Placeholder,
					Rounded:     RadiusNone,
					Style:       inputSt,
					OnChange:    setQuery,
					OnSubmit: func(val string) {
						if v.OnSubmit != nil {
							v.OnSubmit(val)
						} else {
							closeBar(false, true)
						}
					},
				}),
				v.Trailing,
			)
		}

		hint := v.Placeholder
		if v.IdleHint != "" {
			hint = v.IdleHint
		}
		var textNode Node
		if query != "" {
			textNode = Text(query, NewStyle().Grow(1).H(1).FGColor(th.FG).Truncate())
		} else {
			textNode = Text(hint, NewStyle().Grow(1).H(1).FGColor(th.FGSecondary).Truncate())
		}
		rowProps := Props{
			Key:   v.Key,
			Style: NewStyle().WPct(100).H(1).Fixed().BGColor(th.BGInset).PadXY(1, 0).GapAll(1).Align(AlignCenter).Clip(),
		}
		if opts.Interactive {
			rowProps.Style = rowProps.Style.CursorShape(MouseShapeText)
			rowProps.OnClick = func(ev *MouseEvent) {
				ev.StopPropagation()
				openBar()
			}
		}
		return Row(rowProps,
			Text(prefix, NewStyle().FGColor(th.Primary).Bold().NoWrapText().Fixed()),
			textNode,
			v.Trailing,
		)
	}

	return filterBarHandle{
		query:     query,
		editing:   editing,
		hasFocus:  opts.ParentFocus || filterFocused || openingRef.Current,
		setQuery:  setQuery,
		open:      openBar,
		openWith:  openWith,
		close:     closeBar,
		handleKey: handleKey,
		render:    render,
	}
}

const diffChunkSize = 256

func sliceBytes[T any](s []T, lo, count int, elemSize uintptr) []byte {
	if count <= 0 || elemSize == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&s[lo])), uintptr(count)*elemSize)
}

func diffPlainSlice[T any](snapshot, items []T, elemSize uintptr, onDiff func(i int)) {
	for lo := 0; lo < len(items); lo += diffChunkSize {
		hi := min(lo+diffChunkSize, len(items))
		cnt := hi - lo
		if bytes.Equal(sliceBytes(snapshot, lo, cnt, elemSize), sliceBytes(items, lo, cnt, elemSize)) {
			continue
		}
		for i := lo; i < hi; i++ {
			if !bytes.Equal(sliceBytes(snapshot, i, 1, elemSize), sliceBytes(items, i, 1, elemSize)) {
				onDiff(i)
			}
		}
	}
}

type filteredOrder struct {
	active bool
	ver    uint64
	index  []int // display index -> original index in items
	pos    []int // original index -> display index (-1 if excluded)
}

type filterCache[T any] struct {
	valid    bool
	ver      uint64
	plain    bool
	elemSize uintptr
	snapshot []T
	keys     []string
	matcher  fuzzyMatcher
	query    string
	keyFn    func(T) string
	index    []int
	pos      []int
}

func useFilteredOrder[T any](c *Ctx, items []T, query string, keyFn func(T) string) filteredOrder {
	cache := UseRef(c, filterCache[T]{})
	cur := &cache.Current
	if query == "" {
		if cur.valid {
			ver := cur.ver + 1
			*cur = filterCache[T]{ver: ver}
			return filteredOrder{ver: ver}
		}
		return filteredOrder{ver: cur.ver}
	}

	n := len(items)
	if !cur.valid {
		cur.plain = plainKindOf(reflect.TypeFor[T]()) != notPlain
		var zero T
		cur.elemSize = unsafe.Sizeof(zero)
	}

	keysChanged := false
	if !cur.valid || len(cur.keys) != n || !valuesEqual(cur.keyFn, keyFn) {
		if cap(cur.keys) < n {
			cur.keys = make([]string, n)
		} else {
			cur.keys = cur.keys[:n]
		}
		for i, it := range items {
			cur.keys[i] = filterKeyOf(keyFn, it)
		}
		if cur.plain && cur.elemSize > 0 {
			if cap(cur.snapshot) < n {
				cur.snapshot = make([]T, n)
			} else {
				cur.snapshot = cur.snapshot[:n]
			}
			copy(cur.snapshot, items)
		} else {
			cur.snapshot = nil
		}
		keysChanged = true
	} else if n > 0 {
		if cur.plain && cur.elemSize > 0 {
			diffPlainSlice(cur.snapshot, items, cur.elemSize, func(i int) {
				cur.snapshot[i] = items[i]
				if k := filterKeyOf(keyFn, items[i]); k != cur.keys[i] {
					cur.keys[i] = k
					keysChanged = true
				}
			})
		} else {
			for i, it := range items {
				k := filterKeyOf(keyFn, it)
				if k != cur.keys[i] {
					cur.keys[i] = k
					keysChanged = true
				}
			}
		}
	}

	if cur.valid && !keysChanged && cur.query == query {
		return filteredOrder{
			active: true,
			ver:    cur.ver,
			index:  cur.index,
			pos:    cur.pos,
		}
	}

	nextMatcher := newFuzzyMatcher(query)
	if cur.valid && !keysChanged && nextMatcher.narrows(cur.matcher) {
		write := 0
		for _, origIdx := range cur.index {
			if _, ok := nextMatcher.match(cur.keys[origIdx]); ok {
				cur.index[write] = origIdx
				cur.pos[origIdx] = write
				write++
			} else {
				cur.pos[origIdx] = -1
			}
		}
		cur.index = cur.index[:write]
	} else {
		if cap(cur.pos) < n {
			cur.pos = make([]int, n)
		} else {
			cur.pos = cur.pos[:n]
		}
		cur.index = cur.index[:0]
		for i, k := range cur.keys {
			if _, ok := nextMatcher.match(k); ok {
				cur.pos[i] = len(cur.index)
				cur.index = append(cur.index, i)
			} else {
				cur.pos[i] = -1
			}
		}
	}

	cur.ver++
	cur.valid = true
	cur.query = query
	cur.matcher = nextMatcher
	cur.keyFn = keyFn
	return filteredOrder{
		active: true,
		ver:    cur.ver,
		index:  cur.index,
		pos:    cur.pos,
	}
}

func toLabel[T any](v T) string {
	if s, ok := any(v).(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// Cache only plain rows, indexed modulo the visible count. Custom renderers
// can depend on application state and are always evaluated.
type listLabel struct {
	text, key string
	selected  bool
	node      *Element
}

// tableOrder holds a table's display order without copying row structs. When filtering or
// sorting is active, index maps each display position to its Rows index; pos is non-nil only
// when unsorted and filtered (reusing filtered.pos directly).
type tableOrder struct {
	count int
	index []int
	pos   []int
}

type tableSortCache[T any] struct {
	valid        bool
	plain        bool
	elemSize     uintptr
	rowsLen      int
	filterActive bool
	filterVer    uint64
	sortCol      int
	colTitle     string
	compare      func(T, T) int
	sortDesc     bool
	snapshot     []T
	index        []int
	scratch      []int
	dirty        []int
	moved        []int
	oldPos       []int
}

func useTableOrder[T any](c *Ctx, rows []T, filtered filteredOrder, sortCol int, colTitle string, compare func(T, T) int, sortDesc bool) tableOrder {
	cache := UseRef(c, tableSortCache[T]{})
	cur := &cache.Current
	if compare == nil {
		if cur.valid {
			*cur = tableSortCache[T]{}
		}
		if !filtered.active {
			return tableOrder{count: len(rows)}
		}
		return tableOrder{count: len(filtered.index), index: filtered.index, pos: filtered.pos}
	}

	n := len(rows)
	m := n
	if filtered.active {
		m = len(filtered.index)
	}
	if m == 0 {
		if cur.valid {
			*cur = tableSortCache[T]{}
		}
		if filtered.active {
			return tableOrder{count: 0, pos: filtered.pos}
		}
		return tableOrder{count: 0}
	}

	if !cur.valid {
		cur.plain = plainKindOf(reflect.TypeFor[T]()) != notPlain
		var zero T
		cur.elemSize = unsafe.Sizeof(zero)
	}

	cmpIdx := func(a, b int) int {
		if a == b {
			return 0
		}
		var res int
		if sortDesc {
			res = compare(rows[b], rows[a])
		} else {
			res = compare(rows[a], rows[b])
		}
		if res != 0 {
			return res
		}
		return cmp.Compare(a, b)
	}

	sameDataset := cur.valid &&
		cur.rowsLen == n &&
		cur.filterActive == filtered.active &&
		cur.filterVer == filtered.ver &&
		cur.sortCol == sortCol &&
		cur.colTitle == colTitle

	// Fast Path 1: same dataset, direction, and stable comparator over plain value rows.
	if sameDataset && cur.sortDesc == sortDesc && cur.plain && cur.elemSize > 0 && valuesEqual(cur.compare, compare) {
		cur.dirty = cur.dirty[:0]
		cur.moved = cur.moved[:0]
		diffPlainSlice(cur.snapshot, rows, cur.elemSize, func(i int) {
			cur.dirty = append(cur.dirty, i)
			if (!filtered.active || filtered.pos[i] >= 0) &&
				(compare(cur.snapshot[i], rows[i]) != 0 || compare(rows[i], cur.snapshot[i]) != 0) {
				cur.moved = append(cur.moved, i)
			}
		})
		if len(cur.dirty) == 0 {
			return tableOrder{count: m, index: cur.index}
		}
		if len(cur.moved) == 0 {
			for _, i := range cur.dirty {
				cur.snapshot[i] = rows[i]
			}
			return tableOrder{count: m, index: cur.index}
		}
		if len(cur.moved) <= m/8 {
			// Locate old display positions via binary search while cur.snapshot still holds
			// the previous values under which cur.index is strictly sorted.
			oldCmpIdx := func(a, b int) int {
				if a == b {
					return 0
				}
				var res int
				if sortDesc {
					res = compare(cur.snapshot[b], cur.snapshot[a])
				} else {
					res = compare(cur.snapshot[a], cur.snapshot[b])
				}
				if res != 0 {
					return res
				}
				return cmp.Compare(a, b)
			}
			cur.oldPos = cur.oldPos[:0]
			for _, orig := range cur.moved {
				p := sort.Search(m, func(k int) bool {
					return oldCmpIdx(cur.index[k], orig) >= 0
				})
				if p >= m || cur.index[p] != orig {
					p = slices.Index(cur.index, orig)
				}
				cur.oldPos = append(cur.oldPos, p)
			}
			for _, i := range cur.dirty {
				cur.snapshot[i] = rows[i]
			}
			slices.Sort(cur.oldPos)
			if cap(cur.scratch) < m {
				cur.scratch = make([]int, m)
			}
			kept := cur.scratch[:m-len(cur.moved)]
			prev, w := 0, 0
			for _, p := range cur.oldPos {
				w += copy(kept[w:], cur.index[prev:p])
				prev = p + 1
			}
			w += copy(kept[w:], cur.index[prev:m])
			kept = kept[:w]

			slices.SortFunc(cur.moved, cmpIdx)
			aPos, out := 0, 0
			for _, b := range cur.moved {
				rel := sort.Search(len(kept)-aPos, func(k int) bool {
					return cmpIdx(b, kept[aPos+k]) < 0
				})
				copy(cur.index[out:out+rel], kept[aPos:aPos+rel])
				out += rel
				aPos += rel
				cur.index[out] = b
				out++
			}
			copy(cur.index[out:], kept[aPos:])
			return tableOrder{count: m, index: cur.index}
		}
		for _, i := range cur.dirty {
			cur.snapshot[i] = rows[i]
		}
		slices.SortFunc(cur.index, cmpIdx)
		return tableOrder{count: m, index: cur.index}
	}

	// Fast Path 2: same dataset & column, but toggled direction, inline comparator, or pointer rows.
	if sameDataset {
		if cur.plain && cur.elemSize > 0 {
			copy(cur.snapshot, rows)
		}
		if cur.sortDesc != sortDesc {
			slices.Reverse(cur.index)
			for i := 0; i < m; {
				j := i + 1
				for j < m && compare(rows[cur.index[i]], rows[cur.index[j]]) == 0 && compare(rows[cur.index[j]], rows[cur.index[i]]) == 0 {
					j++
				}
				if j-i > 1 {
					slices.Reverse(cur.index[i:j])
				}
				i = j
			}
		}
		if !slices.IsSortedFunc(cur.index, cmpIdx) {
			slices.SortFunc(cur.index, cmpIdx)
		}
		cur.compare = compare
		cur.sortDesc = sortDesc
		return tableOrder{count: m, index: cur.index}
	}

	// Full sort (initial sort, scope/filter change, or column switch).
	if cap(cur.index) < m {
		cur.index = make([]int, m)
	} else {
		cur.index = cur.index[:m]
	}
	if cap(cur.scratch) < m {
		cur.scratch = make([]int, m)
	}
	if filtered.active {
		copy(cur.index, filtered.index)
	} else {
		for i := range m {
			cur.index[i] = i
		}
	}
	slices.SortFunc(cur.index, cmpIdx)
	if cur.plain && cur.elemSize > 0 {
		if cap(cur.snapshot) < n {
			cur.snapshot = make([]T, n)
		} else {
			cur.snapshot = cur.snapshot[:n]
		}
		copy(cur.snapshot, rows)
	} else {
		cur.snapshot = nil
	}
	cur.valid = true
	cur.rowsLen = n
	cur.filterActive = filtered.active
	cur.filterVer = filtered.ver
	cur.sortCol = sortCol
	cur.colTitle = colTitle
	cur.compare = compare
	cur.sortDesc = sortDesc
	return tableOrder{count: m, index: cur.index}
}

// Share one grid template across the header and visible rows. Shrink gaps
// and padding before reducing fixed widths on narrow screens.
func tableStyle[T any](cols []TableColumn[T], width int) Style {
	n := len(cols)
	fixed, flex := 0, 0
	for _, col := range cols {
		if col.Width > 0 {
			fixed += col.Width
		} else {
			flex++
		}
	}
	pad, gap := 1, 2
	if width < fixed+12*flex+2*n {
		gap = 1
	}
	if width < fixed+12*flex+n+1 {
		pad = 0
	}
	if width < 2*n {
		gap = 0
	}
	space := max(0, width-2*pad-max(0, n-1)*gap)
	fixedSpace := min(fixed, space-min(10*flex, space*flex/max(1, n)))
	tracks := make([]GridTrack, n)
	for i, col := range cols {
		if col.Width > 0 {
			w := (fixedSpace*col.Width + fixed/2) / fixed
			tracks[i] = TrackCells(w)
			fixedSpace -= w
			fixed -= col.Width
		} else {
			weight := col.Grow
			if !(weight > 0) || math.IsInf(weight, 1) {
				weight = 1
			}
			tracks[i] = Fr(weight)
		}
	}
	return NewStyle().WPct(100).H(1).Fixed().Grid(tracks...).GridRows(TrackCells(1)).GapXY(gap, 0).PadXY(pad, 0).Clip()
}

func borderedCellPad(colW int) int {
	if colW >= 4 {
		return 1
	}
	return 0
}

func borderedColWidths[T any](cols []TableColumn[T], width int) []int {
	n := len(cols)
	if n == 0 {
		return nil
	}
	inner := max(0, width-(n+1))
	basePad := 0
	if inner >= 3*n {
		basePad = 1
	}
	widths := make([]int, n)
	fixedSum, flexCount := 0, 0
	flexWeight := 0.0
	for _, col := range cols {
		if col.Width > 0 {
			fixedSum += col.Width + 2*basePad
		} else {
			flexCount++
			w := col.Grow
			if !(w > 0) || math.IsInf(w, 1) {
				w = 1
			}
			flexWeight += w
		}
	}
	fixedBudget := min(fixedSum, inner)
	if flexCount > 0 {
		minFlex := min(6*flexCount, inner*flexCount/max(1, n))
		if inner-fixedBudget < minFlex {
			fixedBudget = max(0, inner-minFlex)
		}
	}
	remFixed := fixedBudget
	remOrig := fixedSum
	used := 0
	for i, col := range cols {
		if col.Width > 0 {
			want := col.Width + 2*basePad
			w := 0
			if remOrig > 0 {
				w = (remFixed*want + remOrig/2) / remOrig
			}
			widths[i] = w
			remFixed -= w
			remOrig -= want
			used += w
		}
	}
	rem := max(0, inner-used)
	if flexCount > 0 {
		remW := flexWeight
		for i, col := range cols {
			if col.Width > 0 {
				continue
			}
			weight := col.Grow
			if !(weight > 0) || math.IsInf(weight, 1) {
				weight = 1
			}
			w := 0
			if remW > 0 {
				w = int(math.Round(float64(rem) * weight / remW))
				w = max(0, min(rem, w))
			}
			widths[i] = w
			rem -= w
			remW -= weight
		}
	}
	if rem > 0 {
		widths[n-1] += rem
	}
	return widths
}

func tableRule(left, join, right rune, colW []int) string {
	var sb strings.Builder
	sb.WriteRune(left)
	for i, w := range colW {
		if i > 0 {
			sb.WriteRune(join)
		}
		if w > 0 {
			sb.WriteString(strings.Repeat("─", w))
		}
	}
	sb.WriteRune(right)
	return sb.String()
}

func treeConnectorGlyphs(b Border) (midBranch, lastBranch, vertPrefix string) {
	vert := b.Left
	if vert == 0 {
		vert = '│'
	}
	corner := b.BottomLeft
	if corner == 0 {
		corner = '└'
	}
	horiz := b.Top
	if horiz == 0 {
		horiz = '─'
	}
	tee := vert
	switch vert {
	case '│':
		tee = '├'
	case '┃':
		tee = '┣'
	case '║':
		tee = '╠'
	case '|':
		tee = '|'
	}
	h2 := string([]rune{horiz, horiz})
	return string(tee) + h2 + " ", string(corner) + h2 + " ", string(vert) + "   "
}

type flatTreeRow struct {
	node          TreeNode
	depth, parent int
	expanded      bool
	connectors    string
}

type treeIndex struct {
	rows []flatTreeRow
	byID map[string]int
}

// treeRowOf finds the row showing id: its own row, or the row of its nearest
// visible ancestor when a collapsed parent hides it.
func treeRowOf(roots []TreeNode, byID map[string]int, id string) int {
	if i, ok := byID[id]; ok {
		return i
	}
	var path []string
	var find func([]TreeNode) bool
	find = func(nodes []TreeNode) bool {
		for _, n := range nodes {
			path = append(path, n.ID)
			if n.ID == id || find(n.Children) {
				return true
			}
			path = path[:len(path)-1]
		}
		return false
	}
	if find(roots) {
		for j := len(path) - 1; j >= 0; j-- {
			if i, ok := byID[path[j]]; ok {
				return i
			}
		}
	}
	return 0
}

var treeComp = Component(func(c *Ctx, p TreeProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	ref, bounds := UseMeasure(c)
	overrides, setOverrides := UseUpdater(c, map[string]bool{})
	hasConnectors := !p.Connectors.IsZero()
	index := UseMemo(c, func() treeIndex {
		t := treeIndex{byID: make(map[string]int)}
		var midBranch, lastBranch, vertPrefix string
		if hasConnectors {
			midBranch, lastBranch, vertPrefix = treeConnectorGlyphs(p.Connectors)
		}
		var walk func([]TreeNode, int, int, string)
		walk = func(nodes []TreeNode, depth, parent int, prefix string) {
			for idx, n := range nodes {
				expanded, ok := overrides[n.ID]
				if !ok {
					expanded = n.Expanded
				}
				isLast := idx == len(nodes)-1
				conn := ""
				childPrefix := ""
				if hasConnectors && depth > 0 {
					if isLast {
						conn = prefix + lastBranch
						childPrefix = prefix + "    "
					} else {
						conn = prefix + midBranch
						childPrefix = prefix + vertPrefix
					}
				}
				i := len(t.rows)
				t.byID[n.ID] = i
				t.rows = append(t.rows, flatTreeRow{node: n, depth: depth, parent: parent, expanded: expanded, connectors: conn})
				if expanded {
					walk(n.Children, depth+1, i, childPrefix)
				}
			}
		}
		walk(p.Roots, 0, -1, "")
		return t
	}, p.Roots, overrides, p.Connectors)
	sel, setSel := useControlValue(c, p.SelectedID, p.DefaultSelectedID, nil)
	selectRow := func(_ int, r flatTreeRow) {
		setSel(r.node.ID)
		if p.OnSelect != nil {
			p.OnSelect(r.node)
		}
	}
	toggle := func(r flatTreeRow) {
		setOverrides(func(old map[string]bool) map[string]bool {
			next := maps.Clone(old)
			next[r.node.ID] = !r.expanded
			return next
		})
	}
	activate := func(_ int, r flatTreeRow) {
		if len(r.node.Children) > 0 {
			toggle(r)
		}
		if p.OnActivate != nil {
			p.OnActivate(r.node)
		}
	}
	flat := index.rows
	boxStyle := fillStyle(p.Style)
	innerH := bounds.H
	if !bounds.Empty() {
		innerH = bounds.Inset(boxStyle.borderInsetsAt(bounds.W, bounds.H)).Inset(boxStyle.Padding).H
	}
	page := max(1, innerH)
	view := useRowWindow(c, flat, page, 1, new(treeRowOf(p.Roots, index.byID, sel)), false, 0, false, p.ScrollOff, focus.Focus, selectRow, activate)
	keys := func(ev *KeyEvent) {
		if len(flat) == 0 || ev.Mod&(ModAlt|ModCtrl|ModSuper) != 0 {
			return
		}
		i := view.selected
		if i < 0 || i >= len(flat) {
			view.keyDown(ev)
			return
		}
		row := flat[i]
		switch {
		case ev.Key == KeyRight && ev.Mod == ModNone:
			if len(row.node.Children) > 0 {
				if row.expanded {
					selectRow(i+1, flat[i+1])
				} else {
					toggle(row)
				}
			}
		case ev.Key == KeyLeft && ev.Mod == ModNone:
			if len(row.node.Children) > 0 && row.expanded {
				toggle(row)
			} else if row.parent >= 0 {
				selectRow(row.parent, flat[row.parent])
			}
		case ev.Key == KeySpace && ev.Mod == ModNone:
			activate(i, row)
		default:
			view.keyDown(ev)
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
	}
	openIcon := p.OpenIcon
	if openIcon == "" {
		openIcon = "▾"
	}
	closedIcon := p.ClosedIcon
	if closedIcon == "" {
		closedIcon = "▸"
	}
	rows := make([]Node, view.end-view.start)
	for j := range rows {
		i := j + view.start
		r := flat[i]
		selected := i == view.selected
		hasChildren := len(r.node.Children) > 0
		caret := ""
		if hasChildren {
			if r.expanded {
				caret = openIcon + " "
			} else {
				caret = closedIcon + " "
			}
		} else if !hasConnectors || r.depth == 0 {
			caret = "  "
		}
		st := NewStyle().WPct(100).H(1).Fixed().Truncate().FGColor(th.FG)
		if selected {
			st = st.BGColor(th.FGHighlightBG)
			if focus.Focused {
				st = st.FGColor(th.Primary).Bold()
			}
		}
		if p.RenderNode != nil {
			var lead Node
			if hasConnectors && r.depth > 0 {
				lead = RichText(Props{Style: NewStyle().H(1).Fixed().NoWrapText()},
					S(" "+r.connectors, NewStyle().FGColor(th.Border)),
					S(caret, NewStyle().FGColor(th.FGSecondary)),
				)
			} else {
				lead = Text(strings.Repeat(" ", 1+2*r.depth)+caret, NewStyle().H(1).Fixed().NoWrapText().FGColor(th.FGSecondary))
			}
			rowSt := NewStyle().WPct(100).H(1).Fixed().Clip().FGColor(th.FG)
			if selected {
				rowSt = rowSt.BGColor(th.FGHighlightBG)
				if focus.Focused {
					rowSt = rowSt.FGColor(th.Primary).Bold()
				}
			}
			rows[j] = Row(Props{Key: r.node.ID, Style: rowSt}, lead, p.RenderNode(r.node, selected, focus.Focused))
			continue
		}
		icon := r.node.Icon
		if icon != "" {
			icon += " "
		}
		if hasConnectors && r.depth > 0 {
			labelSt := NewStyle().FGColor(th.FG)
			if selected && focus.Focused {
				labelSt = NewStyle().FGColor(th.Primary).Bold()
			}
			rows[j] = RichText(Props{Key: r.node.ID, Style: st},
				S(" "+r.connectors, NewStyle().FGColor(th.Border)),
				S(caret+icon+r.node.Label, labelSt),
			)
			continue
		}
		rows[j] = Text(strings.Repeat(" ", 1+2*r.depth)+caret+icon+r.node.Label, st).Key(r.node.ID)
	}
	return Row(Props{Style: boxStyle, ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, Ref: ref, OnWheel: view.wheel, OnKeyDown: keys},
		rowBody(rows, view.click), useScrollbar(c, innerH, page, len(flat), view.start, view.scroll))
})

var accordionComp = Component(func(c *Ctx, p AccordionProps) Node {
	th := UseTheme(c)
	openMap, setOpenMap := UseUpdaterInit(c, func() map[string]bool {
		m := make(map[string]bool)
		for _, it := range p.Items {
			if it.Expanded {
				m[it.ID] = true
				if !p.Multiple {
					break
				}
			}
		}
		return m
	})

	sections := make([]Node, 0, len(p.Items))
	for _, item := range p.Items {
		isOpen := openMap[item.ID]
		caret := "▸"
		if isOpen {
			caret = "▾"
		}
		hdr := Button(ButtonProps{
			ID:      suffixID(p.ID, "acc-"+item.ID),
			Variant: ButtonText,
			Style:   NewStyle().WPct(100),
			OnClick: func() {
				setOpenMap(func(prev map[string]bool) map[string]bool {
					next := make(map[string]bool)
					if p.Multiple {
						maps.Copy(next, prev)
					}
					next[item.ID] = !prev[item.ID]
					return next
				})
			},
		}, Row(Props{Style: NewStyle().WPct(100).Align(AlignCenter).GapAll(1)},
			Text(item.Title, NewStyle().Grow(1).Truncate().Bold()),
			Text(caret, NewStyle().FGColor(th.Primary).Fixed())))
		var body Node
		if isOpen {
			body = Box(Props{Style: NewStyle().WPct(100).PadTRBL(0, 1, 1, 2).FGColor(th.FGSecondary)}, item.Content)
		}
		sections = append(sections, Surface(SurfaceProps{
			Elevation: 1,
			Style:     NewStyle().WPct(100).Col().PadXY(1, 0),
		}, hdr, body).Key("acc-sec-"+item.ID))
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexColumn
	if st.Gap == 0 {
		st.Gap = 1
	}
	return Col(Props{ID: p.ID, Style: st}, sections...)
})

type helpBarBag struct {
	commands []CommandItem
	props    HelpBarProps
}

type helpHint struct {
	cmd   CommandItem
	key   string
	desc  string
	width int
}

type helpCategory struct {
	name  string
	items []int // indices into hints
}

// Fit whole shortcuts before spending spare space on key padding and gaps.
// On a narrow page keep at least one shortcut and reserve the last button
// for paging forward or returning to the first page.
func fitHelp(hints []helpHint, first, width int, separator string, compact bool) (start, end, pad, gap int, more string) {
	gap = max(1, StringWidth(separator))
	used := 0
	for i, h := range hints {
		if i > 0 {
			used += gap
		}
		used += h.width
	}
	end = len(hints)
	if used > width && len(hints) > 1 {
		if first < len(hints) {
			start = first
		}
		used = 0
		for i := start; i < len(hints); i++ {
			next := used + hints[i].width
			if i > start {
				next += gap
			}
			button := "←"
			if left := len(hints) - i - 1; left > 0 {
				button = "+" + strconv.Itoa(left)
			}
			if i > start && next+1+StringWidth(button) > width {
				break
			}
			used, end, more = next, i+1, button
		}
		used += 1 + StringWidth(more)
	}
	if !compact {
		keys := 0
		for _, h := range hints[start:end] {
			if h.key != "" {
				keys++
			}
		}
		if used+2*keys <= width {
			pad = 1
			used += 2 * keys
		}
	}
	if separator == "" && used+end-start-1 <= width {
		gap++
	}
	return
}

var helpBarComp = Component(func(c *Ctx, bag helpBarBag) Node {
	th := UseTheme(c)
	ref, bounds := UseMeasure(c)
	first, setFirst := UseState(c, 0)
	hover, setHover := UseState(c, -1)
	p := bag.props
	expanded, setExpanded := useControlValue(c, p.Expanded, p.DefaultExpanded, p.OnExpandedChange)

	UseKey(c, func(ev *KeyEvent) {
		if !p.Expandable || ev == nil || ev.Release || ev.PropagationStopped() || !ev.Matches("?") {
			return
		}
		for _, cmd := range bag.commands {
			if cmd.hasHandler() && cmd.Matches(*ev) {
				return
			}
		}
		ev.StopPropagation()
		ev.PreventDefault()
		setExpanded(!expanded)
	})

	hints := make([]helpHint, 0, len(bag.commands))
	for _, cmd := range bag.commands {
		key, desc := cmd.shortcutLabel(), cmd.Title
		if !cmd.Enabled() || (key == "" && desc == "") {
			continue
		}
		w := StringWidth(key) + StringWidth(desc)
		if key != "" && desc != "" {
			w++
		}
		hints = append(hints, helpHint{cmd: cmd, key: key, desc: desc, width: w})
	}

	availW := bounds.W
	toggleW := 0
	if p.Expandable {
		toggleW = 3
		if availW > toggleW+1 {
			availW -= toggleW + 1
		}
	}
	separator := p.Separator
	start, end, pad, gap, more := fitHelp(hints, first, availW, separator, th.Density == DensityCompact)
	hintProps := func(i int, style Style, click func(*MouseEvent)) Props {
		pr := Props{Style: style}
		if click != nil {
			pr.Style = style.CursorShape(MouseShapePointer)
			pr.OnMouseEnter = func(*MouseEvent) { setHover(i) }
			pr.OnMouseLeave = func(*MouseEvent) { setHover(-1) }
			pr.OnClick = func(ev *MouseEvent) {
				ev.StopPropagation()
				click(ev)
			}
		}
		return pr
	}

	line := NewStyle().H(1).Fixed().NoWrapText()
	var children []Node
	for i := start; i < end; i++ {
		h := hints[i]
		if i > start {
			children = append(children, Text(separator, line.W(gap).FGColor(th.Border)))
		}
		fg, key, bg := th.FGSecondary, th.Primary, th.BGTinted
		if hover == i && h.cmd.hasHandler() {
			fg, key, bg = th.FGHighlight, contrastInk(th.Primary), th.Primary
		}
		var cap, label Node
		w := h.width
		if h.key != "" {
			keyStyle := line.W(StringWidth(h.key) + 2*pad).Bold().FGColor(key).BGColor(bg)
			if pad > 0 {
				keyStyle = keyStyle.Pill().Borderless().PadXY(pad, 0)
			}
			cap = Text(h.key, keyStyle)
			w += 2 * pad
		}
		if h.desc != "" {
			label = Text(h.desc, line.FGColor(fg))
		}
		var click func(*MouseEvent)
		if h.cmd.hasHandler() {
			click = func(ev *MouseEvent) {
				h.cmd.invoke(&KeyEvent{Target: ev.Target, CurrentTarget: ev.CurrentTarget, TimeStamp: ev.TimeStamp, Phase: ev.Phase})
			}
		}
		children = append(children, Row(hintProps(i, line.W(w).GapAll(1), click), cap, label).Key(strconv.Itoa(i)))
	}

	var pager Node
	if more != "" {
		fg, bg := th.Primary, th.BGTinted
		if hover == len(hints) {
			fg, bg = contrastInk(th.Primary), th.Primary
		}
		style := line.W(StringWidth(more)).Bold().FGColor(fg).BGColor(bg)
		pager = RichText(hintProps(len(hints), style, func(*MouseEvent) {
			next := end
			if next == len(hints) {
				next = 0
			}
			setFirst(next)
			setHover(-1)
		}), S(more))
	}

	var toggleChip Node
	if p.Expandable {
		toggleHoverIdx := len(hints) + 1
		fg, bg := th.Primary, th.BGTinted
		if expanded || hover == toggleHoverIdx {
			fg, bg = contrastInk(th.Primary), th.Primary
		}
		chipSt := line.W(toggleW).Bold().FGColor(fg).BGColor(bg).AlignText(TextCenter).Pill().Borderless()
		toggleChip = RichText(hintProps(toggleHoverIdx, chipSt, func(*MouseEvent) {
			setExpanded(!expanded)
			setHover(-1)
		}), S("?"))
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	showFull := (p.Expandable || p.Expanded != nil || p.DefaultExpanded) && expanded
	if st.Height.IsAuto() && !showFull {
		st.Height = Cells(1)
	}

	body := NewStyle().H(1).Grow(1).Basis(Cells(0)).Clip()
	switch st.TextAlign {
	case TextCenter:
		body = body.Justify(JustifyCenter)
	case TextRight:
		body = body.Justify(JustifyEnd)
	}
	barRow := Row(Props{Ref: ref, Style: NewStyle().WPct(100).H(1).GapAll(1).Clip()},
		Row(Props{Style: body}, children...), pager, toggleChip)

	if !showFull {
		return Box(Props{Style: st}, barRow)
	}

	var groups []helpCategory
	byName := make(map[string]int)
	for i, h := range hints {
		cat := h.cmd.Category
		if cat == "" {
			cat = "General"
		}
		gi, ok := byName[cat]
		if !ok {
			gi = len(groups)
			byName[cat] = gi
			groups = append(groups, helpCategory{name: cat})
		}
		groups[gi].items = append(groups[gi].items, i)
	}

	panelW := bounds.W
	if panelW <= 0 {
		panelW = 80
	}
	colCount := min(max(1, len(groups)), max(1, panelW/22))
	tracks := make([]GridTrack, colCount)
	for i := range tracks {
		tracks[i] = Fr(1)
	}

	groupNodes := make([]Node, 0, len(groups))
	for _, g := range groups {
		colItems := make([]Node, 0, 1+len(g.items))
		colItems = append(colItems, Text(g.name, NewStyle().H(1).Fixed().FGColor(th.Primary).Bold().Truncate()))
		for _, idx := range g.items {
			h := hints[idx]
			hIdx := len(hints) + 2 + idx
			fg, keyFG, bg := th.FGSecondary, th.Primary, th.BGTinted
			if hover == hIdx && h.cmd.hasHandler() {
				fg, keyFG, bg = th.FGHighlight, contrastInk(th.Primary), th.Primary
			}
			var capNode, descNode Node
			if h.key != "" {
				capNode = Text(h.key, NewStyle().H(1).Fixed().NoWrapText().PadXY(1, 0).Bold().FGColor(keyFG).BGColor(bg))
			}
			if h.desc != "" {
				descNode = Text(h.desc, NewStyle().H(1).Grow(1).Truncate().FGColor(fg))
			}
			var click func(*MouseEvent)
			if h.cmd.hasHandler() {
				click = func(ev *MouseEvent) {
					h.cmd.invoke(&KeyEvent{Target: ev.Target, CurrentTarget: ev.CurrentTarget, TimeStamp: ev.TimeStamp, Phase: ev.Phase})
				}
			}
			colItems = append(colItems, Row(hintProps(hIdx, NewStyle().WPct(100).H(1).Fixed().GapAll(1).Clip(), click), capNode, descNode).Key("full-"+strconv.Itoa(idx)))
		}
		groupNodes = append(groupNodes, Col(Props{Key: "cat-" + g.name, Style: NewStyle().WPct(100).Clip()}, colItems...))
	}

	panel := Grid(Props{Style: NewStyle().WPct(100).Grid(tracks...).GapXY(2, 1).PadXY(1, 0).BGColor(th.BGSecondary)}, groupNodes...)
	st.FlexDirection = FlexColumn
	return Col(Props{Style: st}, barRow, Divider(), panel)
})
