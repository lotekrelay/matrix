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
	OnScroll         func(ScrollOffset)  // Called with the new offset whenever it changes, by the user, the handle, or FollowEnd, and with the requested one when Scroll is set.
	OnAtBottomChange func(bool)          // Called when the viewport enters or leaves the bottommost vertical offset.
	HandleRef        *Ref[*ScrollHandle] // Populated with imperative scroll controls while mounted.

	gap  int         // Cells between the children.
	keys func() bool // While it reports true, keys that nothing took scroll the view wherever the focus is.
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

	plain bool // Leaves out the bar around the triggers.
}

// Tabs renders a tab strip and the active panel.
func Tabs(props TabsProps) *Element {
	return tabsComp(props)
}

// VirtualListProps configures a windowed [VirtualList].
type VirtualListProps[T any] struct {
	Items             []T                                                  // Slice of data items displayed by the list.
	FollowEnd         bool                                                 // Stays pinned to the bottom as items are appended until the user scrolls away; a selection on the last item goes along. Has no effect with Selected.
	ItemHeight        int                                                  // Fixed item height in rows (default 1).
	Selected          *int                                                 // Index into Items of the selected item, owned by the parent. One that is not shown selects none.
	DefaultSelected   int                                                  // Initial selected index into Items when Selected is nil; negative for none.
	ItemKey           func(T) string                                       // Stable unique item key. Defaults to the index.
	RenderItem        func(item T, index int, selected, focused bool) Node // Custom row renderer (defaults to plain text via [fmt.Sprint]).
	Filterable        bool                                                 // Enables inline '/' fuzzy filtering bar. White space around the query does not count.
	FilterText        *string                                              // Controlled filter query owned by the parent.
	DefaultFilterText string                                               // Initial uncontrolled filter query.
	FilterKey         func(T) string                                       // Extracts searchable text per item (defaults to [fmt.Sprint]).
	OnFilterChange    func(string)                                         // Called whenever the filter query changes.
	ID                string                                               // Focus and element identifier (auto-generated when empty).
	AutoFocus         bool                                                 // Requests focus automatically when mounted.
	Style             Style                                                // Layout and visual style overrides.
	OnSelect          func(index int, item T)                              // Called when the user moves the selection; index is the item's position in Items.
	OnActivate        func(index int, item T)                              // Called on Enter or click; index is the item's position in Items.
	OnAtBottomChange  func(bool)                                           // Called when the viewport enters or leaves the bottommost scroll offset.
	HandleRef         *Ref[*ScrollHandle]                                  // Populated with imperative scroll controls while mounted.
}

// VirtualList renders only visible items inside a viewport, scaling to 100,000+ entries in O(visible) time.
//
// A filter opens with '/', as letters are for navigation, and keeps the items in their order, which means
// something in a list, unlike the ranked results of a [Select] or [CommandPalette]. Enter keeps the query and
// returns to the list; Escape clears it, there or in the bar. The selection stays on its item. While the filter
// hides that, the first match stands in for it until the user moves.
func VirtualList[T any](props VirtualListProps[T]) *Element {
	return genericComponent("VirtualList", props, func(c *Ctx, p VirtualListProps[T]) Node {
		th := UseTheme(c)
		words := UseWords(c)
		ctl := useControl(c, fieldControl, p.ID, p.AutoFocus, false)
		measureRef, vpRect := UseMeasure(c)
		fb := useFilterBar(c, filterBarOpts{
			Parent: ctl.focus, Interactive: p.Filterable,
			Query: p.FilterText, DefaultQuery: p.DefaultFilterText, OnChange: p.OnFilterChange,
		})
		order := useFilteredOrder(c, p.Items, fb.match, p.FilterKey)

		var rowStyle Style
		innerH := vpRect.H
		if !fb.enabled {
			rowStyle = fillStyle(p.Style).Row()
			innerH = vpRect.Inset(rowStyle.borderInsetsAt(vpRect.W, vpRect.H)).Inset(rowStyle.Padding).H
		}
		rowOpts := itemRows(p.Items, order, p.Selected, p.OnSelect, p.OnActivate)
		rowOpts.follow = p.FollowEnd && p.Selected == nil
		pos := UseRef(c, startPos(rowOpts.follow, p.DefaultSelected, fb.match))
		rowOpts.pos, rowOpts.at, rowOpts.key, rowOpts.focus = pos, pos.Current, fb.match, ctl.focus.Focus
		rowOpts.step = max(1, p.ItemHeight)
		rowOpts.page, rowOpts.height = viewRows(vpRect, innerH, rowOpts.step, 12)
		rowOpts.onAtBottom, rowOpts.handle = p.OnAtBottomChange, p.HandleRef
		view := useRowWindow(c, rowOpts)

		count := view.end - view.top
		cache := UseMemo(c, func() []listLabel {
			if p.RenderItem != nil {
				return nil
			}
			return make([]listLabel, count)
		}, count, p.RenderItem != nil, rowOpts.step, fb.match, th.FG, th.Primary, th.FGHighlight, th.FGHighlightBG)
		rows := make([]Node, count)
		stRow := NewStyle().W(Pct(100)).H(Cells(rowOpts.step)).Shrink(0).Clip()
		for i := range rows {
			idx := view.top + i
			origIdx := order.item(idx)
			it := p.Items[origIdx]
			selected := idx == view.selected
			key := rowKey(p.ItemKey, it, origIdx)
			if p.RenderItem != nil {
				rows[i] = Box(Props{Key: key, Style: stRow}, p.RenderItem(it, origIdx, selected, fb.hasFocus))
				continue
			}
			label := StripANSI(toLabel(it))
			slot := &cache[idx%count]
			if slot.node != nil && slot.key == key && slot.text == label && slot.selected == selected {
				rows[i] = slot.node
				continue
			}
			rowSt := stRow.WrapMode(WrapTruncate).FGColor(th.FG)
			if selected {
				rowSt = rowSt.FGColor(th.Primary).BGColor(th.FGHighlightBG).Bold()
			}
			var node *Element
			if _, positions, ok := FuzzyMatch(fb.match, label); ok && len(positions) > 0 {
				node = RichText(Props{Key: key, Style: rowSt}, styleRuneIndices(label, positions, th.matchStyle(selected), Style{})...)
			}
			if node == nil {
				node = Text(label, rowSt).Key(key)
			}
			*slot = listLabel{text: label, key: key, selected: selected, node: node}
			rows[i] = node
		}

		if !fb.enabled {
			ctl.props.Ref, ctl.props.Style = measureRef, rowStyle
			ctl.props.OnWheel, ctl.props.OnKeyDown = view.wheel, view.keyDown
			return Row(ctl.props, rowBody(rows, view.click), view.bar)
		}

		filterBar := fb.render(th, filterBarView{
			Placeholder: words.Filter,
			Trailing:    filterCountNode(th.FGSecondary, fmt.Sprintf("%d/%d", rowOpts.total, len(p.Items))),
			OnNavKey:    view.keyDown,
		})

		st := fillStyle(p.Style)
		st.FlexDirection = FlexColumn
		ctl.props.Style, ctl.props.OnKeyDown = st, fb.keyDown(view.keyDown)
		return Col(ctl.props,
			filterBar,
			Row(Props{Key: "vl-body", Ref: measureRef, Style: NewStyle().W(Pct(100)).Grow(1).MinH(Cells(0)).Clip(), OnWheel: view.wheel},
				rowBody(rows, view.click),
				view.bar,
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
	DefaultSelected   int                    // Initial selected index into Rows when Selected is nil; negative for none.
	RowKey            func(T) string         // Stable unique row key. Defaults to the index into Rows.
	Filterable        bool                   // Enables inline '/' fuzzy filtering bar. White space around the query does not count.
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
	OnAtBottomChange  func(bool)             // Called when the rows enter or leave the bottommost scroll offset.
	HandleRef         *Ref[*ScrollHandle]    // Populated with imperative scroll controls while mounted.
}

// Table renders a Neo morphonic data table with sortable columns, optional fuzzy filtering,
// box-drawing borders, keyboard navigation, and windowed rows. Its filter works as that of a [VirtualList],
// and what it matched is marked in the texts of the cells, except in those that components draw.
func Table[T any](props TableProps[T]) *Element {
	return genericComponent("Table", props, func(c *Ctx, p TableProps[T]) Node {
		ctl := useControl(c, fieldControl, p.ID, p.AutoFocus, false)
		measureRef, bodyRect := UseMeasure(c)

		sortCol, setSortCol := UseState(c, -1)
		sortDesc, setSortDesc := UseState(c, false)
		fb := useFilterBar(c, filterBarOpts{
			Parent: ctl.focus, Interactive: p.Filterable,
			Query: p.FilterText, DefaultQuery: p.DefaultFilterText, OnChange: p.OnFilterChange,
		})

		var compare func(T, T) int
		var colTitle string
		if sortCol >= 0 && sortCol < len(p.Columns) {
			compare = p.Columns[sortCol].Compare
			colTitle = p.Columns[sortCol].Title
		}
		order := useTableOrder(c, p.Rows, useFilteredOrder(c, p.Rows, fb.match, p.FilterKey), sortCol, colTitle, compare, sortDesc)

		rowOpts := itemRows(p.Rows, order, p.Selected, p.OnSelect, p.OnActivate)
		pos := UseRef(c, startPos(false, p.DefaultSelected, fb.match))
		rowOpts.pos, rowOpts.at, rowOpts.key, rowOpts.focus = pos, pos.Current, fb.match, ctl.focus.Focus
		rowOpts.page, rowOpts.height = viewRows(bodyRect, bodyRect.H, 1, 10)
		rowOpts.onAtBottom, rowOpts.handle = p.OnAtBottomChange, p.HandleRef
		view := useRowWindow(c, rowOpts)
		count := rowOpts.total

		width := bodyRect.W
		if width <= 0 {
			width = unmeasuredWidth(c, p.Style.Width)
			if !p.Bordered {
				width = max(1, width-2)
			}
		}
		if view.bar != nil {
			width = max(1, width-1)
		}
		th := UseTheme(c)
		words := UseWords(c)
		hover, setHover := UseState(c, -1)

		var colW []int
		var gridLine Style
		if p.Bordered {
			colW = borderedColWidths(p.Columns, width)
		} else {
			gridLine = tableStyle(p.Columns, width)
		}

		borderSt := NewStyle().FGColor(th.Border).WrapMode(WrapNone).Shrink(0)
		vSep := func() Node { return Text("│", borderSt.W(Cells(1)).H(Cells(1))) }
		ruleNode := func(left, join, right rune) Node {
			if len(colW) == 0 {
				return nil
			}
			return Text(tableRule(left, join, right, colW), borderSt.W(Pct(100)).H(Cells(1)).Clip())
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
				rowSt := NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).Clip()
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
			if isHeader && view.bar != nil {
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
				status = Text(suffix, textSt.Shrink(0).WrapMode(WrapNone))
			}
			rowSt := NewStyle().W(Pct(100)).H(Cells(1)).Clip()
			switch col.Align {
			case TextRight:
				rowSt.JustifyContent = JustifyEnd
			case TextCenter:
				rowSt.JustifyContent = JustifyCenter
			}
			if p.Bordered {
				rowSt = rowSt.W(Cells(colW[i])).Shrink(0).Pad(XY(borderedCellPad(colW[i]), 0))
			}
			cellProps := Props{Style: rowSt}
			if onSort != nil {
				cellProps.Style.MouseShape = MouseShapePointer
				cellProps.OnClick = onSort
			}
			titles[i] = Row(cellProps, Text(title, textSt.WrapMode(WrapTruncate)), status)
		}
		header := wrapRow("", NoColor, true, -1, titles)

		bodyNodes := make([]Node, 0, view.end-view.top)
		for i := view.top; i < view.end; i++ {
			origIdx := order.item(i)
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
					cellSt = cellSt.W(Cells(colW[j])).H(Cells(1)).Shrink(0).Pad(XY(borderedCellPad(colW[j]), 0))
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
			if fb.match != "" {
				markMatches(cells, fb.match, th.matchStyle(selected))
			}
			bodyNodes = append(bodyNodes, wrapRow(rowKey(p.RowKey, item, origIdx), rowBG, false, i, cells))
		}

		filterBar := fb.render(th, filterBarView{
			Placeholder: words.Filter,
			Trailing:    filterCountNode(th.FGSecondary, fmt.Sprintf("%d/%d", count, len(p.Rows))),
			OnNavKey:    view.keyDown,
		})

		body := Row(Props{Key: "tbl-body", Ref: measureRef, Style: NewStyle().W(Pct(100)).Grow(1).Clip(), OnWheel: view.wheel},
			Col(Props{
				Style:   NewStyle().Grow(1).H(Pct(100)).Clip().CursorShape(MouseShapePointer),
				OnClick: view.click,
			}, bodyNodes...),
			view.bar,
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
			if filterBar != nil {
				overhead++
			}
			st.Height = Cells(min(maxH, count+overhead))
		}
		st.FlexDirection = FlexColumn

		ctl.props.OnKeyDown = fb.keyDown(view.keyDown)
		if p.Bordered {
			ctl.props.Style = st
			return Box(ctl.props,
				filterBar,
				ruleNode('┌', '┬', '┐'),
				header,
				ruleNode('├', '┼', '┤'),
				body,
				ruleNode('└', '┴', '┘'),
			)
		}

		if st.Padding == (Edges{}) {
			st.Padding = XY(1, 0)
		}
		return Surface(SurfaceProps{
			host:      &ctl.props,
			Elevation: 2,
			Focused:   fb.hasFocus && count == 0,
			Style:     st,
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
	SelectedID        *string                                          // Controlled selected node ID owned by the parent. An unknown or empty one selects no node.
	DefaultSelectedID string                                           // Initial selected node ID when SelectedID is nil. Without one no node is selected.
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
	OnAtBottomChange  func(bool)                                       // Called when the viewport enters or leaves the bottommost scroll offset.
	HandleRef         *Ref[*ScrollHandle]                              // Populated with imperative scroll controls while mounted.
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

// boundStyle has a box cut off content that is larger than it, so that it can be made smaller than that.
func boundStyle(st Style) Style {
	if st.Overflow == OverflowVisible {
		st.Overflow = OverflowHidden
	}
	return st
}

func rowBody(rows []Node, click func(*MouseEvent)) Node {
	return Col(Props{Style: NewStyle().Flex(1).H(Pct(100)).Clip(), OnClick: click}, rows...)
}

// scrollMetrics is what the last layout of a [ScrollView] gave it to scroll.
type scrollMetrics struct {
	maxX, view, content, children int
}

var scrollViewComp = Component(func(c *Ctx, p ScrollViewProps) Node {
	nodeRef := UseRef(c, (*HostNode)(nil))
	size, setSize := UseState(c, scrollMetrics{view: -1})
	start := startPos(p.FollowEnd, 0, "")
	start.x, start.top = p.DefaultScroll.X, p.DefaultScroll.Y
	pos := UseRef(c, start)
	at := pos.Current
	if p.Scroll != nil {
		at.x, at.top = p.Scroll.X, p.Scroll.Y
	}
	s := useScroller(c, scrollerOpts{
		pos: pos, at: at, owned: p.Scroll != nil,
		total: size.content, page: max(0, size.view), height: size.view, maxX: size.maxX,
		follow: p.FollowEnd, hideBar: p.HideScrollbar,
		items: size.children,
		span: func(i int) (int, int) {
			n := nodeRef.Current
			child := n.children[min(i, len(n.children)-1)]
			first := child.rect.Y - child.stickyOffY - n.contentRect.Y + n.lastScrollY
			return max(0, first), child.rect.H
		},
		onScroll: p.OnScroll, onAtBottom: p.OnAtBottomChange, handle: p.HandleRef,
	})
	offset := s.offset()

	stepX := p.HorizontalStep
	if stepX <= 0 {
		stepX = columnStep
	}
	keys := func(ev *KeyEvent) {
		dx := 0
		switch {
		case ev.Mod != ModNone || size.maxX == 0:
		case ev.Key == KeyLeft:
			dx = -stepX
		case ev.Key == KeyRight:
			dx = stepX
		}
		if dx == 0 {
			s.keyDown(ev)
			return
		}
		ev.consume()
		s.scroll(pos.Current.x+dx, pos.Current.top)
	}
	UseKey(c, func(ev *KeyEvent) {
		if p.keys != nil && !ev.PropagationStopped() && !ev.DefaultPrevented() && p.keys() {
			keys(ev)
		}
	})

	// A scroll view needs a focus target, but doesn't render focus styling.
	autoID := UseID(c)
	focusID := p.ID
	if p.Focusable && focusID == "" {
		focusID = autoID
	}
	app := c.app()
	UseLayoutEffect(c, func() Cleanup {
		if !p.Focusable {
			return nil
		}
		return app.registerFocus(focusID, p.AutoFocus)
	}, focusID, p.Focusable, p.AutoFocus)

	return Row(Props{Style: fillStyle(p.Style).Row(), OnWheel: s.wheel},
		Col(Props{
			ID:         focusID,
			Focusable:  p.Focusable,
			AutoFocus:  p.AutoFocus,
			Ref:        nodeRef,
			Scroll:     &offset,
			columnStep: stepX,
			Style:      NewStyle().Flex(1).H(Pct(100)).GapAll(p.gap).Scroll(),
			OnLayout: func(Rect) {
				n := nodeRef.Current
				if n == nil {
					return
				}
				maxX, maxY := n.ScrollBounds()
				setSize(scrollMetrics{maxX, n.contentRect.H, n.contentRect.H + maxY, len(n.children)})
			},
			OnKeyDown: keys,
			OnScroll:  func(to ScrollOffset) { s.scroll(to.X, to.Y) },
		}, c.Children()...),
		s.bar,
	)
})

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
		ev.consume()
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
		btnStyle := NewStyle().Pad(XY(2, 0))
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
				countColor = readableInk(activeAccent, activeBG)
			}
			countNode = Text(item.Badge, NewStyle().FGColor(countColor).WrapMode(WrapNone).Shrink(0))
		}
		triggers = append(triggers, Button(btnProps, countNode).Key("trig-"+item.ID))

		if p.KeepMounted {
			activityPanels = append(activityPanels, Activity(isActive,
				Box(Props{Style: NewStyle().W(Pct(100)).Flex(1).Clip()}, item.Content),
			).Key("panel-"+item.ID))
		} else if isActive && item.Content != nil {
			activeContent = Box(Props{Style: NewStyle().W(Pct(100)).Flex(1).Clip()}, item.Content).Key("panel-" + item.ID)
		}
	}

	strip := NewStyle().Row().WrapItems().Align(AlignCenter).GapXY(1, 1).Shrink(0)
	bar := Box(Props{Style: strip, OnKeyDown: keys}, triggers...)
	if !p.plain {
		bar = Surface(SurfaceProps{
			ID: suffixID(p.ID, "bar"), Elevation: -1, Glass: p.Glass, Rounded: p.Rounded, OnKeyDown: keys,
			Style: strip.Pad(XY(1, 0)),
		}, triggers...)
	}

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

// unmeasuredWidth is the width a component lays out against before its first measurement: its
// own style width where that is definite, else the window's.
func unmeasuredWidth(c *Ctx, own Dimension) int {
	winW := c.app().WindowSize().W
	if winW <= 0 {
		winW = 80
	}
	if w, ok := own.Resolve(winW); ok && w > 0 {
		return w
	}
	return winW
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

func filterCountNode(ink Color, text string) Node {
	if text == "" {
		return nil
	}
	return Text(text, NewStyle().FGColor(ink).WrapMode(WrapNone).Shrink(0))
}

type filterBarOpts struct {
	Parent       FocusHandle // The control with the bar, which gets the focus back from it.
	ID           string      // ID of the input, by default that of Parent with "-filter".
	Interactive  bool        // The user can type a query.
	AlwaysOpen   bool        // The bar is an input all the time, as that of a [CommandPalette].
	Disabled     bool        // There is no bar and no query.
	Query        *string
	DefaultQuery string
	OnChange     func(string)
}

type filterBarView struct {
	Placeholder string
	IdleHint    string
	AlwaysShow  bool
	Trailing    Node
	Field       *InputProps // The look of a bar that is always open.
	OnNavKey    func(*KeyEvent)
	OnSubmit    func(string)
	OnEscape    func()
	OnTab       func() // Called before Tab moves the focus. With it, Tab does not lead back to the input.
}

type filterBarHandle struct {
	enabled   bool   // There can be a query.
	query     string // As the user typed it.
	match     string // query without white space around it, which is no part of what a fuzzy filter looks for.
	editing   bool
	hasFocus  bool
	open      func()
	openWith  func(string)
	close     func(clear, restoreFocus bool)
	escape    func(closeAll func()) func()
	keyDown   func(next func(*KeyEvent)) func(*KeyEvent)
	handleKey func(ev *KeyEvent) bool
	typed     func(ev *KeyEvent) (query string, ok bool)
	render    func(th Theme, v filterBarView) Node
}

// useFilterBar manages an inline filter/search bar backed by a real [Input], automatically
// closing editing mode when focus leaves the bar and preserving parent navigation keys.
func useFilterBar(c *Ctx, opts filterBarOpts) filterBarHandle {
	query, setQuery := useControlValue(c, opts.Query, opts.DefaultQuery, opts.OnChange)
	editing, setEditing := UseState(c, false)
	openingRef := UseRef(c, false)
	filterID := cmp.Or(opts.ID, suffixID(opts.Parent.ID, "filter"))
	enabled := !opts.Disabled && (opts.Interactive || opts.Query != nil || opts.DefaultQuery != "")
	opens := enabled && opts.Interactive && !opts.AlwaysOpen
	canClear := query != "" && (opts.Query == nil || opts.OnChange != nil)

	app := c.app()
	var subscribe func(func()) Cleanup
	if opens {
		subscribe = func(onChange func()) Cleanup {
			return subscribeLocked(&app.focus.mu, &app.focus.subs, onChange)
		}
	}
	filterFocused := UseSyncExternalStore(c, subscribe, func() bool {
		return opens && app.ActiveFocusID() == filterID
	}, nil, opens)
	UseLayoutEffect(c, func() Cleanup {
		if !opens {
			openingRef.Current = false
		} else if editing && openingRef.Current {
			openingRef.Current = false
			if app.ActiveFocusID() != filterID {
				setEditing(false)
			}
		}
		return nil
	}, editing, opens)

	if editing && (!opens || (!filterFocused && !openingRef.Current)) {
		openingRef.Current = false
		editing = false
		setEditing(false)
	}

	openBar := func() {
		if !opens {
			return
		}
		if editing {
			app.SetFocus(filterID)
			return
		}
		// Let the mounted Input{AutoFocus: true} take focus during commit rather than
		// calling SetFocus(filterID) synchronously before reconcile(), so modal FocusTrap
		// return targets record the opener instead of the not-yet-mounted filter input.
		openingRef.Current = true
		setEditing(true)
	}
	openWith := func(next string) {
		if opens && next != query {
			setQuery(next)
		}
		openBar()
	}
	closeBar := func(clear, restoreFocus bool) {
		openingRef.Current = false
		if editing {
			setEditing(false)
		}
		if clear && query != "" {
			setQuery("")
		}
		if restoreFocus && opts.Parent.Focus != nil {
			opts.Parent.Focus()
		}
	}
	// escape returns what Escape does in a menu or dialog with the bar: it clears the query first, and calls
	// closeAll when there is none.
	escape := func(closeAll func()) func() {
		if !canClear {
			return closeAll
		}
		return func() { setQuery("") }
	}
	handleKey := func(ev *KeyEvent) bool {
		switch {
		case !opens || ev.Mod.Has(ModAlt):
			return false
		case ev.Matches("/"):
			openBar()
		case canClear && ev.Key == KeyEscape && ev.Mod == ModNone:
			setQuery("")
		default:
			return false
		}
		ev.consume()
		return true
	}
	// keyDown puts the keys of an idle bar ahead of those that next handles for the parent, which gets none
	// while the user types.
	keyDown := func(next func(*KeyEvent)) func(*KeyEvent) {
		return func(ev *KeyEvent) {
			if !editing && !handleKey(ev) {
				next(ev)
			}
		}
	}

	// typed is the query to open the bar with on a key that the parent got: "/" leaves it as it is, Backspace and text edit it.
	typed := func(ev *KeyEvent) (string, bool) {
		text := ev.typed()
		switch {
		case !opens:
		case ev.Matches("/"):
			return query, true
		case ev.Key == KeyBackspace && ev.Mod&^ModShift == 0 && query != "":
			clusters := splitGraphemes(query)
			return strings.Join(clusters[:len(clusters)-1], ""), true
		case ev.Key != KeySpace && text != "":
			return query + text, true
		}
		return "", false
	}

	render := func(th Theme, v filterBarView) Node {
		if !enabled || (!editing && !opts.AlwaysOpen && !v.AlwaysShow && query == "") {
			return nil
		}
		const prefix = "/"
		line := NewStyle().W(Pct(100)).Shrink(0).GapAll(1).Align(AlignCenter)
		if editing || opts.AlwaysOpen {
			var field InputProps
			if v.Field != nil {
				field = *v.Field
			} else {
				field = InputProps{Prefix: prefix, Rounded: RadiusNone,
					Style: NewStyle().Grow(1).Basis(Cells(0)).H(Cells(1)).BGColor(th.BGTinted).Pad(XY(1, 0))}
				line = line.H(Cells(1)).BGColor(th.BGTinted).Clip()
				if v.Trailing != nil {
					field.Style.Padding.Right = 0
					line.Padding.Right = 1
				}
			}
			if v.OnTab != nil {
				field.tabIndex = -1
			}
			field.ID, field.AutoFocus, field.Placeholder = filterID, true, v.Placeholder
			field.Value, field.OnChange = &query, setQuery
			field.OnSubmit = func(val string) {
				if v.OnSubmit != nil {
					v.OnSubmit(val)
				} else {
					closeBar(false, true)
				}
			}
			return Row(Props{
				Key:   "filter",
				Style: line,
				OnKeyDown: func(ev *KeyEvent) {
					if ev.Mod.Has(ModAlt) {
						return
					}
					switch ev.Key {
					case KeyEscape:
						if opts.AlwaysOpen {
							return // It is for the dialog around.
						}
						ev.consume()
						if v.OnEscape != nil {
							v.OnEscape()
						} else {
							closeBar(true, true)
						}
					case KeyTab, KeyBackTab:
						if v.OnTab != nil {
							v.OnTab()
						}
					case KeyUp, KeyDown, KeyPageUp, KeyPageDown:
						if v.OnNavKey != nil {
							v.OnNavKey(ev)
						}
					}
				},
			},
				Input(field),
				v.Trailing,
			)
		}

		ink := th.FG
		if query == "" {
			ink = th.FGSecondary
		}
		rowProps := Props{
			Key:   "filter",
			Style: line.H(Cells(1)).BGColor(th.BGInset).Pad(XY(1, 0)).Clip(),
		}
		if opens {
			rowProps.Style = rowProps.Style.CursorShape(MouseShapeText)
			rowProps.OnClick = func(ev *MouseEvent) {
				ev.StopPropagation()
				openBar()
			}
		}
		return Row(rowProps,
			Text(prefix, NewStyle().FGColor(th.Primary).Bold().WrapMode(WrapNone).Shrink(0)),
			Text(cmp.Or(query, v.IdleHint, v.Placeholder), NewStyle().Grow(1).H(Cells(1)).FGColor(ink).WrapMode(WrapTruncate)),
			v.Trailing,
		)
	}

	h := filterBarHandle{
		enabled:   enabled,
		editing:   editing,
		hasFocus:  opts.Parent.Focused || filterFocused || openingRef.Current,
		open:      openBar,
		openWith:  openWith,
		close:     closeBar,
		escape:    escape,
		keyDown:   keyDown,
		handleKey: handleKey,
		typed:     typed,
		render:    render,
	}
	if enabled {
		h.query, h.match = query, strings.TrimSpace(query)
	}
	return h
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

// rowOrder is the order in which a list or table shows its items after a filter and a sort. It is immutable, as
// handlers use it until the next commit. Nil shows all items as they are.
type rowOrder struct {
	index []int // The item in each row.
	pos   []int // The row of each item, -1 for one that is not shown.
}

func newRowOrder(index []int, items int) *rowOrder {
	o := &rowOrder{index, make([]int, items)}
	for i := range o.pos {
		o.pos[i] = -1
	}
	for row, i := range index {
		o.pos[i] = row
	}
	return o
}

func (o *rowOrder) rows(items int) int {
	if o == nil {
		return items
	}
	return len(o.index)
}

func (o *rowOrder) item(row int) int {
	if o == nil {
		return row
	}
	return o.index[row]
}

func (o *rowOrder) row(item int) int {
	if o == nil {
		return item
	}
	if item < 0 || item >= len(o.pos) {
		return -1
	}
	return o.pos[item]
}

// itemRows returns the options of a [rowWindow] that have to do with the items of a list or table shown in
// order. Its callbacks get the position of an item in items.
func itemRows[T any](items []T, order *rowOrder, selected *int, onSelect, onActivate func(int, T)) rowWindowOpts {
	o := rowWindowOpts{
		scrollerOpts: scrollerOpts{
			total: order.rows(len(items)), items: len(items),
			span: func(i int) (int, int) { return order.row(i), 1 },
		},
		item: order.item, row: order.row, selected: selected,
		onSelect: func(row int, moved bool) bool {
			if moved && onSelect != nil {
				i := order.item(row)
				onSelect(i, items[i])
			}
			return moved
		},
	}
	if onActivate != nil {
		o.onActivate = func(row int) {
			i := order.item(row)
			onActivate(i, items[i])
		}
	}
	return o
}

type filterCache[T any] struct {
	order    *rowOrder
	snapshot []T
	keys     []string
	query    string
	keyFn    func(T) string
}

// plainSize returns the size of a T, or 0 if equal bytes do not mean equal values.
func plainSize[T any]() uintptr {
	var zero T
	if plainKindOf(reflect.TypeFor[T]()) == notPlain {
		return 0
	}
	return unsafe.Sizeof(zero)
}

func useFilteredOrder[T any](c *Ctx, items []T, query string, keyFn func(T) string) *rowOrder {
	cache := UseRef(c, filterCache[T]{})
	cur := &cache.Current
	if query == "" {
		*cur = filterCache[T]{}
		return nil
	}

	size := plainSize[T]()
	changed := cur.order == nil || len(cur.keys) != len(items)
	if changed {
		cur.keys, cur.snapshot = make([]string, len(items)), nil
	}
	setKey := func(i int) {
		if key := StripANSI(filterKeyOf(keyFn, items[i])); key != cur.keys[i] {
			cur.keys[i], changed = key, true
		}
	}
	stable := size > 0 && valuesEqual(cur.keyFn, keyFn)
	if stable && cur.snapshot != nil {
		diffPlainSlice(cur.snapshot, items, size, func(i int) {
			cur.snapshot[i] = items[i]
			setKey(i)
		})
	} else {
		for i := range items {
			setKey(i)
		}
		cur.snapshot = nil
		if stable {
			cur.snapshot = slices.Clone(items)
		}
	}
	cur.keyFn = keyFn
	if !changed && cur.query == query {
		return cur.order
	}

	// Items that did not match the start of a query do not match the rest of it either.
	var among *rowOrder
	if !changed && foldQuery(cur.query).match(query) {
		among = cur.order
	}
	matcher := foldQuery(query)
	var index []int
	for row := range among.rows(len(items)) {
		if i := among.item(row); matcher.match(cur.keys[i]) {
			index = append(index, i)
		}
	}
	cur.order, cur.query = newRowOrder(index, len(items)), query
	return cur.order
}

// markMatches has the letters that match query drawn in style in the texts of nodes, which are taken as one line.
func markMatches(nodes []Node, query string, style Style) {
	var line strings.Builder
	shown := func(p *hostTextPayload) string {
		if p.spans == nil {
			return StripANSI(p.text)
		}
		return p.text
	}
	mapTexts(nodes, func(p *hostTextPayload) *hostTextPayload {
		line.WriteString(shown(p))
		line.WriteString(" ")
		return p
	})
	_, positions, _ := FuzzyMatch(query, line.String())
	at := 0
	mapTexts(nodes, func(p *hostTextPayload) *hostTextPayload {
		text := shown(p)
		var ranges []StyleRange
		for i := range text {
			if len(positions) > 0 && positions[0] == at {
				ranges = append(ranges, StyleRange{Start: i, End: i + 1, Style: style})
				positions = positions[1:]
			}
			at++
		}
		at++
		if len(ranges) == 0 {
			return p
		}
		marked := *p
		marked.text = text
		if p.spans == nil {
			marked.spans = []Span{{Text: text}}
		}
		marked.spans = applyRangesToSpans(marked.spans, Style{}, ranges)
		return &marked
	})
}

// mapTexts replaces the texts in nodes and their children by what fn returns for them, and reports whether
// that is another one for any. Elements are copied where they change.
func mapTexts(nodes []Node, fn func(*hostTextPayload) *hostTextPayload) (changed bool) {
	for i, n := range nodes {
		el, _ := n.(*Element)
		if el == nil {
			continue
		}
		if p, ok := el.props.(*hostTextPayload); ok {
			if next := fn(p); next != p {
				cp := *el
				cp.props, nodes[i], changed = next, &cp, true
			}
		} else if children := slices.Clone(el.children); mapTexts(children, fn) {
			cp := *el
			cp.children, nodes[i], changed = children, &cp, true
		}
	}
	return changed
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

type tableSortCache[T any] struct {
	order    *rowOrder
	from     *rowOrder // What the filter left to sort.
	sortCol  int
	colTitle string
	compare  func(T, T) int
	desc     bool
	snapshot []T // The rows, once compare stays the same and tells by their bytes which ones changed.
}

// useTableOrder sorts the rows that a filter left. Rows that change by themselves are put in their new places
// without another sort.
func useTableOrder[T any](c *Ctx, rows []T, filtered *rowOrder, sortCol int, colTitle string, compare func(T, T) int, desc bool) *rowOrder {
	cache := UseRef(c, tableSortCache[T]{})
	cur := &cache.Current
	m := filtered.rows(len(rows))
	if compare == nil || m == 0 {
		*cur = tableSortCache[T]{}
		return filtered
	}
	byValue := func(a, b int) int {
		if desc {
			a, b = b, a
		}
		return compare(rows[a], rows[b])
	}
	// Rows that compare equal keep their order.
	byRow := func(a, b int) int { return cmp.Or(byValue(a, b), cmp.Compare(a, b)) }

	last := *cur
	size := plainSize[T]()
	stable := size > 0 && valuesEqual(last.compare, compare)
	known := last.order != nil && len(last.order.pos) == len(rows) && last.from == filtered && last.sortCol == sortCol && last.colTitle == colTitle
	var index []int // Where the order is another one.
	switch {
	case !known:
		index = make([]int, m)
		for row := range index {
			index[row] = filtered.item(row)
		}
		slices.SortFunc(index, byRow)
	case stable && last.desc == desc && last.snapshot != nil:
		var moved []int
		diffPlainSlice(last.snapshot, rows, size, func(i int) {
			old := last.snapshot[i]
			last.snapshot[i] = rows[i]
			if last.order.pos[i] >= 0 && (compare(old, rows[i]) != 0 || compare(rows[i], old) != 0) {
				moved = append(moved, i)
			}
		})
		if len(moved) == 0 {
			break
		}
		index = slices.Clone(last.order.index)
		if len(moved) > m/8 {
			slices.SortFunc(index, byRow)
			break
		}
		for _, i := range moved {
			index[last.order.pos[i]] = -1
		}
		kept := len(slices.DeleteFunc(index, func(i int) bool { return i < 0 }))
		slices.SortFunc(moved, byRow)
		// Merge from the end, which moves the rows behind each place at most once.
		for n := len(moved); n > 0; n-- {
			i := moved[n-1]
			at := sort.Search(kept, func(row int) bool { return byRow(index[row], i) > 0 })
			copy(index[at+n:], index[at:kept])
			index[at+n-1], kept = i, at
		}
	default:
		if last.desc != desc {
			index = slices.Clone(last.order.index)
			slices.Reverse(index)
			for i := 0; i < m; {
				j := i + 1
				for j < m && byValue(index[i], index[j]) == 0 && byValue(index[j], index[i]) == 0 {
					j++
				}
				slices.Reverse(index[i:j])
				i = j
			}
		}
		sorted := index
		if sorted == nil {
			sorted = last.order.index
		}
		if !slices.IsSortedFunc(sorted, byRow) {
			index = slices.Clone(sorted)
			slices.SortFunc(index, byRow)
		}
	}

	*cur = tableSortCache[T]{last.order, filtered, sortCol, colTitle, compare, desc, last.snapshot}
	if !known || !stable {
		cur.snapshot = nil
	} else if cur.snapshot == nil {
		cur.snapshot = slices.Clone(rows)
	}
	if index != nil {
		cur.order = newRowOrder(index, len(rows))
	}
	return cur.order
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
			tracks[i] = Track(Cells(w))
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
	return NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).Grid(tracks...).GridRows(Track(Cells(1))).GapXY(gap, 0).Pad(XY(pad, 0)).Clip()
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
// visible ancestor when a collapsed parent hides it. It is -1 for an unknown id.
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
	return -1
}

var treeComp = Component(func(c *Ctx, p TreeProps) Node {
	th := UseTheme(c)
	ctl := useControl(c, fieldControl, p.ID, p.AutoFocus, false)
	ref, bounds := UseMeasure(c)
	overrides, setOverrides := UseUpdater(c, map[string]bool{})
	hasConnectors := !p.Connectors.IsZero()
	index := UseMemo(c, func() *treeIndex {
		t := &treeIndex{byID: make(map[string]int)}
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
	flat := index.rows
	selRow := UseMemo(c, func() int { return treeRowOf(p.Roots, index.byID, sel) }, index, sel)
	selectRow := func(i int, _ bool) bool {
		node := flat[i].node
		if node.ID == sel {
			return false
		}
		setSel(node.ID)
		if p.OnSelect != nil {
			p.OnSelect(node)
		}
		return true
	}
	toggle := func(r flatTreeRow) {
		setOverrides(func(old map[string]bool) map[string]bool {
			next := maps.Clone(old)
			next[r.node.ID] = !r.expanded
			return next
		})
	}
	activate := func(i int) {
		r := flat[i]
		if len(r.node.Children) > 0 {
			toggle(r)
		}
		if p.OnActivate != nil {
			p.OnActivate(r.node)
		}
	}
	boxStyle := fillStyle(p.Style)
	innerH := bounds.H
	if !bounds.Empty() {
		innerH = bounds.Inset(boxStyle.borderInsetsAt(bounds.W, bounds.H)).Inset(boxStyle.Padding).H
	}
	page, height := viewRows(bounds, innerH, 1, 1)
	pos := UseRef(c, startPos(false, 0, ""))
	view := useRowWindow(c, rowWindowOpts{
		scrollerOpts: scrollerOpts{
			pos: pos, at: pos.Current,
			total: len(flat), page: page, height: height, items: len(flat),
			onAtBottom: p.OnAtBottomChange, handle: p.HandleRef,
		},
		selected: &selRow, scrollOff: p.ScrollOff,
		focus: ctl.focus.Focus, onSelect: selectRow, onActivate: activate,
	})
	keys := func(ev *KeyEvent) {
		if len(flat) == 0 || ev.Mod != ModNone {
			return
		}
		i := view.selected
		if i < 0 || i >= len(flat) {
			view.keyDown(ev)
			return
		}
		row := flat[i]
		switch {
		case ev.Key == KeyRight:
			if len(row.node.Children) > 0 {
				if row.expanded {
					selectRow(i+1, true)
				} else {
					toggle(row)
				}
			}
		case ev.Key == KeyLeft:
			if len(row.node.Children) > 0 && row.expanded {
				toggle(row)
			} else if row.parent >= 0 {
				selectRow(row.parent, true)
			}
		case ev.Key == KeySpace:
			activate(i)
		default:
			view.keyDown(ev)
			return
		}
		ev.consume()
	}
	openIcon := p.OpenIcon
	if openIcon == "" {
		openIcon = "▾"
	}
	closedIcon := p.ClosedIcon
	if closedIcon == "" {
		closedIcon = "▸"
	}
	rows := make([]Node, view.end-view.top)
	for j := range rows {
		i := j + view.top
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
		st := NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).WrapMode(WrapTruncate).FGColor(th.FG)
		if selected {
			st = st.BGColor(th.FGHighlightBG)
			if ctl.focus.Focused {
				st = st.FGColor(th.Primary).Bold()
			}
		}
		if p.RenderNode != nil {
			var lead Node
			if hasConnectors && r.depth > 0 {
				lead = RichText(Props{Style: NewStyle().H(Cells(1)).Shrink(0).WrapMode(WrapNone)},
					S(" "+r.connectors, NewStyle().FGColor(th.Border)),
					S(caret, NewStyle().FGColor(th.FGSecondary)),
				)
			} else {
				lead = Text(strings.Repeat(" ", 1+2*r.depth)+caret, NewStyle().H(Cells(1)).Shrink(0).WrapMode(WrapNone).FGColor(th.FGSecondary))
			}
			rowSt := NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).Clip().FGColor(th.FG)
			if selected {
				rowSt = rowSt.BGColor(th.FGHighlightBG)
				if ctl.focus.Focused {
					rowSt = rowSt.FGColor(th.Primary).Bold()
				}
			}
			rows[j] = Row(Props{Key: r.node.ID, Style: rowSt}, lead, p.RenderNode(r.node, selected, ctl.focus.Focused))
			continue
		}
		icon := r.node.Icon
		if icon != "" {
			icon += " "
		}
		if hasConnectors && r.depth > 0 {
			labelSt := NewStyle().FGColor(th.FG)
			if selected && ctl.focus.Focused {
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
	ctl.props.Style, ctl.props.Ref = boxStyle, ref
	ctl.props.OnWheel, ctl.props.OnKeyDown = view.wheel, keys
	return Row(ctl.props, rowBody(rows, view.click), view.bar)
})

var accordionComp = Component(func(c *Ctx, p AccordionProps) Node {
	th := UseTheme(c)
	openMap, setOpenMap := UseUpdater(c, nil, func() map[string]bool {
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
			Style:   NewStyle().W(Pct(100)).Shrink(0),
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
		}, Row(Props{Style: NewStyle().W(Pct(100)).Align(AlignCenter).GapAll(1)},
			Text(item.Title, NewStyle().Grow(1).WrapMode(WrapTruncate).Bold()),
			Text(caret, NewStyle().FGColor(th.Primary).Shrink(0))))
		var body Node
		if isOpen {
			// Where there is no room for all sections the bodies give way, not the headers after them.
			body = Box(Props{Style: NewStyle().W(Pct(100)).Pad(TRBL(0, 1, 1, 2)).FGColor(th.FGSecondary).Clip()}, item.Content)
		}
		sections = append(sections, Surface(SurfaceProps{
			Elevation: 1,
			Style:     NewStyle().W(Pct(100)).Col().Pad(XY(1, 0)),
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
	words := UseWords(c)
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
		ev.consume()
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

	line := NewStyle().H(Cells(1)).Shrink(0).WrapMode(WrapNone)
	var children []Node
	for i := start; i < end; i++ {
		h := hints[i]
		if i > start {
			children = append(children, Text(separator, line.W(Cells(gap)).FGColor(th.Border)))
		}
		fg, key, bg := th.FGSecondary, th.Primary, th.BGTinted
		if hover == i && h.cmd.hasHandler() {
			fg, key, bg = th.FGHighlight, contrastInk(th.Primary), th.Primary
		}
		var cap, label Node
		w := h.width
		if h.key != "" {
			keyStyle := line.W(Cells(StringWidth(h.key) + 2*pad)).Bold().FGColor(key).BGColor(bg)
			if pad > 0 {
				keyStyle = keyStyle.Rounded(RadiusPill).Borderless().Pad(XY(pad, 0))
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
				h.cmd.invoke(&KeyEvent{Propagation: Propagation{Target: ev.Target, CurrentTarget: ev.CurrentTarget, TimeStamp: ev.TimeStamp, Phase: ev.Phase}})
			}
		}
		children = append(children, Row(hintProps(i, line.W(Cells(w)).GapAll(1), click), cap, label).Key(strconv.Itoa(i)))
	}

	var pager Node
	if more != "" {
		fg, bg := th.Primary, th.BGTinted
		if hover == len(hints) {
			fg, bg = contrastInk(th.Primary), th.Primary
		}
		style := line.W(Cells(StringWidth(more))).Bold().FGColor(fg).BGColor(bg)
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
		chipSt := line.W(Cells(toggleW)).Bold().FGColor(fg).BGColor(bg).AlignText(TextCenter).Rounded(RadiusPill).Borderless()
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

	body := NewStyle().H(Cells(1)).Grow(1).Basis(Cells(0)).Clip()
	switch st.TextAlign {
	case TextCenter:
		body = body.Justify(JustifyCenter)
	case TextRight:
		body = body.Justify(JustifyEnd)
	}
	barRow := Row(Props{Ref: ref, Style: NewStyle().W(Pct(100)).H(Cells(1)).GapAll(1).Clip()},
		Row(Props{Style: body}, children...), pager, toggleChip)

	if !showFull {
		return Box(Props{Style: st}, barRow)
	}

	var groups []helpCategory
	byName := make(map[string]int)
	for i, h := range hints {
		cat := h.cmd.Category
		if cat == "" {
			cat = words.General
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
		colItems = append(colItems, Text(g.name, NewStyle().H(Cells(1)).Shrink(0).FGColor(th.Primary).Bold().WrapMode(WrapTruncate)))
		for _, idx := range g.items {
			h := hints[idx]
			hIdx := len(hints) + 2 + idx
			fg, keyFG, bg := th.FGSecondary, th.Primary, th.BGTinted
			if hover == hIdx && h.cmd.hasHandler() {
				fg, keyFG, bg = th.FGHighlight, contrastInk(th.Primary), th.Primary
			}
			var capNode, descNode Node
			if h.key != "" {
				capNode = Text(h.key, NewStyle().H(Cells(1)).Shrink(0).WrapMode(WrapNone).Pad(XY(1, 0)).Bold().FGColor(keyFG).BGColor(bg))
			}
			if h.desc != "" {
				descNode = Text(h.desc, NewStyle().H(Cells(1)).Grow(1).WrapMode(WrapTruncate).FGColor(fg))
			}
			var click func(*MouseEvent)
			if h.cmd.hasHandler() {
				click = func(ev *MouseEvent) {
					h.cmd.invoke(&KeyEvent{Propagation: Propagation{Target: ev.Target, CurrentTarget: ev.CurrentTarget, TimeStamp: ev.TimeStamp, Phase: ev.Phase}})
				}
			}
			colItems = append(colItems, Row(hintProps(hIdx, NewStyle().W(Pct(100)).H(Cells(1)).Shrink(0).GapAll(1).Clip(), click), capNode, descNode).Key("full-"+strconv.Itoa(idx)))
		}
		groupNodes = append(groupNodes, Col(Props{Key: "cat-" + g.name, Style: NewStyle().W(Pct(100)).Clip()}, colItems...))
	}

	panel := Grid(Props{Style: NewStyle().W(Pct(100)).Grid(tracks...).GapXY(2, 1).Pad(XY(1, 0)).BGColor(th.BGSecondary)}, groupNodes...)
	st.FlexDirection = FlexColumn
	return Col(Props{Style: st}, barRow, Divider(), panel)
})
