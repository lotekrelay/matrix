package matrix

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
)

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
	return Col(Props{Style: NewStyle().Grow(1).HPct(100).Clip(), OnClick: click}, rows...)
}

// ScrollViewProps configures a scrollable container [ScrollView] with an optional Neo scrollbar.
type ScrollViewProps struct {
	ScrollX       int
	ScrollY       int
	Controlled    bool
	HideScrollbar bool
	ID            string
	Focusable     bool
	AutoFocus     bool
	Style         Style
	OnScroll      func(scrollX, scrollY int)
}

var scrollViewComp = Component(func(c *Ctx, p ScrollViewProps) Node {
	th := UseTheme(c)
	nodeRef := UseRef(c, (*HostNode)(nil))
	scrollYState, setScrollYState := UseState(c, p.ScrollY)
	scrollXState, setScrollXState := UseState(c, p.ScrollX)
	contentH, setContentH := UseState(c, 0)
	viewH, setViewH := UseState(c, 0)

	curX, curY := scrollXState, scrollYState
	if p.Controlled {
		curX, curY = p.ScrollX, p.ScrollY
	}

	syncMetrics := func() {
		if n := nodeRef.Current; n != nil {
			_, maxY := n.ScrollBounds()
			vh := n.ContentRect().H
			ch := vh + maxY
			if vh != viewH {
				setViewH(vh)
			}
			if ch != contentH {
				setContentH(ch)
			}
		}
	}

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
		_, _, unregister := services.registerFocus(focusID, p.AutoFocus)
		return unregister
	}, focusID, p.Focusable, p.AutoFocus)

	st := fillStyle(p.Style).Row()

	var bar Node
	if !p.HideScrollbar {
		bar = scrollbar(&th, viewH, viewH, contentH, curY)
	}

	return Row(Props{Style: st},
		Col(Props{
			ID:               focusID,
			Focusable:        p.Focusable,
			AutoFocus:        p.AutoFocus,
			Ref:              nodeRef,
			ScrollX:          curX,
			ScrollY:          curY,
			ControlledScroll: p.Controlled,
			Style:            NewStyle().Grow(1).HPct(100).Scroll(),
			OnLayout: func(Rect) {
				syncMetrics()
			},
			OnScroll: func(sx, sy int) {
				if !p.Controlled {
					setScrollXState(sx)
					setScrollYState(sy)
				}
				syncMetrics()
				if p.OnScroll != nil {
					p.OnScroll(sx, sy)
				}
			},
		}, c.Children()...),
		bar,
	)
})

// ScrollView renders a scrollable viewport with keyboard/wheel scrolling and a Neo scrollbar indicator.
func ScrollView(props ScrollViewProps, children ...Node) *Element {
	return scrollViewComp(props, children...)
}

// SplitPaneProps configures a resizable horizontal or vertical [SplitPane].
type SplitPaneProps struct {
	First         Node
	Second        Node
	InitialRatio  float64 // Initial split fraction in (0, 1); default 0.5
	Ratio         float64 // Controlled split fraction when > 0
	Vertical      bool    // Stack Top / Bottom instead of Left / Right
	MinFirst      int
	MinSecond     int
	ID            string
	Style         Style
	OnRatioChange func(float64)
}

var splitPaneComp = Component(func(c *Ctx, p SplitPaneProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID})
	measureRef, boxRect := UseMeasure(c)

	initR := p.InitialRatio
	if initR <= 0 || initR >= 1 {
		initR = 0.5
	}
	ratio, setRatio := UseState(c, initR)
	if p.Ratio > 0 && p.Ratio < 1 {
		ratio = p.Ratio
	}

	total, cross := boxRect.W-1, boxRect.H
	prev, next, cursor := KeyLeft, KeyRight, MouseShapeResizeEW
	st := fillStyle(p.Style).Row()
	first, second, handle := NewStyle().HPct(100), NewStyle().HPct(100), NewStyle().W(1).HPct(100)
	if p.Vertical {
		total, cross = boxRect.H-1, boxRect.W
		prev, next, cursor = KeyUp, KeyDown, MouseShapeResizeNS
		st = st.Col()
		first, second, handle = NewStyle().WPct(100), NewStyle().WPct(100), NewStyle().WPct(100).H(1)
	}
	minA, minB := max(2, p.MinFirst), max(2, p.MinSecond)
	if minA+minB > total {
		minA, minB = min(1, max(0, total/2)), min(1, max(0, total/2))
	}
	clamp := func(n int) int { return max(minA, min(total-minB, n)) }
	resize := func(n int) {
		if total <= 1 {
			return
		}
		r := float64(clamp(n)) / float64(total)
		if p.Ratio <= 0 || p.Ratio >= 1 {
			setRatio(r)
		}
		if p.OnRatioChange != nil {
			p.OnRatioChange(r)
		}
	}
	cells := clamp(int(math.Round(ratio * float64(total))))
	if total > 0 {
		first = first.Basis(Cells(cells)).Fixed()
	} else {
		first = first.Grow(ratio)
	}
	fg := th.Border.BlendOver(th.BG)
	if focus.Focused {
		fg = th.Primary
	}
	glyph := strings.Repeat("│\n", max(0, cross-1)) + "│"
	if p.Vertical {
		glyph = strings.Repeat("─", max(1, cross))
	}
	divider := Box(Props{ID: focus.ID, Focusable: true, Style: handle.Fixed().Clip().CursorShape(cursor),
		OnKeyDown: func(ev *KeyEvent) {
			step := max(1, total/20)
			switch ev.Key {
			case prev:
				resize(cells - step)
			case next:
				resize(cells + step)
			default:
				return
			}
			ev.StopPropagation()
			ev.PreventDefault()
		},
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action != MouseDrag {
				return
			}
			ev.StopPropagation()
			if p.Vertical {
				resize(ev.Y - boxRect.Y)
			} else {
				resize(ev.X - boxRect.X)
			}
		},
	}, Text(glyph, NewStyle().FGColor(fg).NoWrapText()))
	return Box(Props{Ref: measureRef, Style: st}, Box(Props{Style: first.Clip()}, p.First), divider, Box(Props{Style: second.Grow(1).Clip()}, p.Second))
})

// SplitPane renders a keyboard- and mouse-resizable horizontal or vertical split view.
func SplitPane(props SplitPaneProps) *Element {
	return splitPaneComp(props)
}

// TabItem describes one tab trigger and content panel in [Tabs].
type TabItem struct {
	ID       string
	Label    string
	Icon     string
	Badge    string
	Disabled bool
	Content  Node
}

// TabsProps configures a morphonic Neo [Tabs] switcher.
type TabsProps struct {
	Controlled  bool
	Items       []TabItem
	ActiveID    string
	DefaultID   string
	KeepMounted bool // Preserve state in inactive panels with Activity.
	Glass       bool
	Rounded     Radius
	Role        ColorRole
	ID          string
	Style       Style
	OnChange    func(id string)
}

var tabsComp = Component(func(c *Ctx, p TabsProps) Node {
	initID := p.ActiveID
	if initID == "" {
		initID = p.DefaultID
	}
	if initID == "" && len(p.Items) > 0 {
		initID = p.Items[0].ID
	}
	activeState, selectTab := useControlValue(c, p.ActiveID, initID, p.Controlled, p.OnChange)

	triggers := make([]Node, 0, len(p.Items))
	var activeContent Node
	var activityPanels []Node

	for _, item := range p.Items {
		isActive := item.ID == activeState
		lbl := item.Label
		if item.Badge != "" {
			lbl = lbl + " (" + item.Badge + ")"
		}
		btnProps := ButtonProps{
			ID:     suffixID(p.ID, "tab-"+item.ID),
			Label:  lbl,
			Icon:   item.Icon,
			Toggle: true, Controlled: true,
			Checked:  isActive,
			Disabled: item.Disabled,
			Rounded:  p.Rounded,
			Role:     p.Role,
			Compact:  false,
			OnClick:  func() { selectTab(item.ID) },
		}
		if isActive {
			btnProps.Elevation = -2
		} else {
			btnProps.Variant = ButtonText
			btnProps.Style = NewStyle().H(3).PadXY(2, 0)
		}
		triggers = append(triggers, Button(btnProps).Key("trig-"+item.ID))

		if p.KeepMounted {
			activityPanels = append(activityPanels, Activity(isActive,
				Box(Props{Style: NewStyle().WPct(100).Grow(1)}, item.Content),
			).Key("panel-"+item.ID))
		} else if isActive {
			activeContent = Box(Props{Style: NewStyle().WPct(100).Grow(1)}, item.Content).Key("panel-" + item.ID)
		}
	}

	bar := ButtonGroup(ButtonGroupProps{
		ID:        suffixID(p.ID, "bar"),
		Elevation: 2,
		Glass:     p.Glass,
		Rounded:   p.Rounded,
		Gap:       1,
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

// Tabs renders a tab strip and the active panel.
func Tabs(props TabsProps) *Element {
	return tabsComp(props)
}

// height is in terminal cells. page, total and top use the same scroll unit
// (cells for ScrollView, items for VirtualList).
func scrollbar(th *Theme, height, page, total, top int) Node {
	if height <= 0 || page <= 0 || total <= page {
		return nil
	}
	size := max(1, int(math.Round(float64(height)*float64(page)/float64(total))))
	limit := total - page
	top = max(0, min(top, limit))
	start := int(math.Round(float64(top) * float64(height-size) / float64(limit)))
	track := Text("│", NewStyle().FGColor(Mix(th.BG, th.Border.BlendOver(th.BG), 0.55)).NoWrapText())
	thumb := Text("┃", NewStyle().FGColor(Mix(th.BG, th.Primary, 0.70)).NoWrapText())
	cells := make([]Node, height)
	for i := range cells {
		if i >= start && i < start+size {
			cells[i] = thumb
		} else {
			cells[i] = track
		}
	}
	return Col(Props{Style: NewStyle().W(1).HPct(100).Fixed()}, cells...)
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
	prop          int
	following     bool
	manual        bool // Wheel scrolling may leave the selection outside the window.
}

type rowWindow struct {
	start, end, selected int
	keyDown              func(*KeyEvent)
	wheel                func(*MouseEvent)
	click                func(*MouseEvent)
}

func useRowWindow[T any](c *Ctx, rows []T, page, itemHeight, selected int, controlled, followEnd bool, focus func(), onSelect, onActivate func(int, T)) rowWindow {
	last := len(rows) - 1
	maxTop := max(0, len(rows)-page)
	clamp := func(i int) int { return max(0, min(i, last)) }
	reveal := func(top, i int) int { return max(i-page+1, min(top, i)) }

	initial := clamp(selected)
	if followEnd && !controlled {
		initial = clamp(last)
	}
	prev, set := UseState(c, rowPosition{following: followEnd && !controlled, prop: selected, selected: initial, top: reveal(0, initial)})
	pos := prev
	if pos.following && followEnd && !controlled {
		pos.selected = initial
		pos.top = maxTop
	}
	if selected != pos.prop || (controlled && pos.selected != initial) {
		pos.prop, pos.selected, pos.manual = selected, initial, false
	}
	pos.selected = clamp(pos.selected)
	pos.top = min(pos.top, maxTop)
	if !pos.manual {
		pos.top = reveal(pos.top, pos.selected)
	}
	if pos != prev {
		set(pos)
	}

	move := func(i int) {
		if len(rows) == 0 {
			return
		}
		i = clamp(i)
		if !controlled || i == pos.selected {
			set(rowPosition{following: followEnd && i == last, prop: selected, selected: i, top: reveal(pos.top, i)})
		}
		if onSelect != nil {
			onSelect(i, rows[i])
		}
	}
	keyDown := func(ev *KeyEvent) {
		i := pos.selected
		switch {
		case ev.Key == KeyUp || ev.Matches("k"):
			i--
		case ev.Key == KeyDown || ev.Matches("j"):
			i++
		case ev.Key == KeyPageUp:
			i -= page
		case ev.Key == KeyPageDown:
			i += page
		case ev.Key == KeyHome:
			i = 0
		case ev.Key == KeyEnd:
			i = last
		case ev.Key == KeyEnter && last >= 0 && onActivate != nil:
			ev.StopPropagation()
			ev.PreventDefault()
			onActivate(i, rows[i])
			return
		default:
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
		move(i)
	}
	wheel := wheelRows(func(delta int) {
		next := pos
		next.top = max(0, min(maxTop, pos.top+delta))
		next.manual = true
		next.following = followEnd && next.top == maxTop
		set(next)
	})
	// One delegated click listener per viewport. Each row occupies an exact
	// number of cells, so scrolling never needs to rebind per-row closures.
	end := min(len(rows), pos.top+page)
	click := func(ev *MouseEvent) {
		i := pos.top + ev.LocalY/itemHeight
		if ev.LocalY < 0 || i >= end {
			return
		}
		ev.StopPropagation()
		focus()
		move(i)
		if onActivate != nil {
			onActivate(i, rows[i])
		}
	}
	return rowWindow{
		start: pos.top, end: end, selected: pos.selected,
		keyDown: keyDown, wheel: wheel, click: click,
	}
}

func rowKey[T any](key func(T) string, row T, index int) string {
	if key != nil {
		return key(row)
	}
	return strconv.Itoa(index)
}

// VirtualListProps configures a high-performance windowed [VirtualList].
type VirtualListProps[T any] struct {
	Items      []T
	FollowEnd  bool           // Follow appended items until the user scrolls away.
	ItemHeight int            // Fixed item height in rows (default 1)
	Selected   int            // Initial index. Changing it also moves the selection.
	Controlled bool           // Keep Selected authoritative until the parent accepts OnSelect.
	ItemKey    func(T) string // Stable unique item key. Defaults to the index.
	RenderItem func(item T, index int, selected, focused bool) Node
	ID         string
	AutoFocus  bool
	Style      Style
	OnSelect   func(index int, item T)
	OnActivate func(index int, item T)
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

// VirtualList renders only visible items inside a viewport, scaling to 100,000+ entries in O(visible) time.
func VirtualList[T any](props VirtualListProps[T]) *Element {
	return genericComponent("VirtualList", props, func(c *Ctx, p VirtualListProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, vpRect := UseMeasure(c)

		itemH := max(1, p.ItemHeight)
		page := max(1, vpRect.H/itemH)
		if vpRect.H <= 0 {
			page = 12
		}
		view := useRowWindow(c, p.Items, page, itemH, p.Selected, p.Controlled, p.FollowEnd, focus.Focus, p.OnSelect, p.OnActivate)
		count := view.end - view.start
		cache := UseMemo(c, func() []listLabel {
			if p.RenderItem != nil {
				return nil
			}
			return make([]listLabel, count)
		}, count, p.RenderItem != nil, itemH, th.FG, th.Primary, th.BGInset)
		rows := make([]Node, count)
		stRow := NewStyle().WPct(100).H(itemH).Fixed().Clip()
		for i := range rows {
			idx := view.start + i
			it := p.Items[idx]
			selected := idx == view.selected
			key := rowKey(p.ItemKey, it, idx)
			if p.RenderItem != nil {
				rows[i] = Box(Props{Key: key, Style: stRow}, p.RenderItem(it, idx, selected, focus.Focused))
				continue
			}
			label := toLabel(it)
			slot := &cache[idx%count]
			if slot.node == nil || slot.key != key || slot.text != label || slot.selected != selected {
				style := stRow.Truncate().FGColor(th.FG)
				if selected {
					style = style.FGColor(th.Primary).BGColor(th.BGInset).Bold()
				}
				*slot = listLabel{text: label, key: key, selected: selected, node: Text(label, style).Key(key)}
			}
			rows[i] = slot.node
		}

		st := fillStyle(p.Style).Row()

		return Row(Props{
			ID:        focus.ID,
			Ref:       measureRef,
			Focusable: true,
			AutoFocus: p.AutoFocus,
			Style:     st,
			OnWheel:   view.wheel,
			OnKeyDown: view.keyDown,
		},
			rowBody(rows, view.click),
			scrollbar(&th, vpRect.H, page, len(p.Items), view.start),
		)
	})
}

// TableColumn defines one column in a [Table].
type TableColumn[T any] struct {
	Title   string
	Width   int     // Fixed column width in cells (0 uses Grow)
	Grow    float64 // Flex grow weight when Width == 0 (default 1)
	Align   TextAlign
	Render  func(row T) string
	Cell    func(row T, selected bool) Node
	Compare func(a, b T) int // Enables interactive sorting on this column when non-nil
}

// TableProps configures a sortable Neo morphonic data [Table].
type TableProps[T any] struct {
	Columns    []TableColumn[T]
	Rows       []T
	Selected   int            // Initial index in display order. Changing it also moves the selection.
	Controlled bool           // Keep Selected authoritative until the parent accepts OnSelect.
	RowKey     func(T) string // Stable unique row key. Defaults to the display index.
	ID         string
	AutoFocus  bool
	Style      Style
	OnSelect   func(index int, row T)
	OnActivate func(index int, row T)
}

// Table renders a Neo morphonic data table with sortable columns, keyboard navigation, and windowed rows.
func Table[T any](props TableProps[T]) *Element {
	return genericComponent("Table", props, func(c *Ctx, p TableProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, bodyRect := UseMeasure(c)

		sortCol, setSortCol := UseState(c, -1)
		sortDesc, setSortDesc := UseState(c, false)

		var compare func(T, T) int
		if sortCol >= 0 && sortCol < len(p.Columns) {
			compare = p.Columns[sortCol].Compare
		}
		ordered := UseMemo(c, func() []T {
			if compare == nil {
				return p.Rows
			}
			cp := slices.Clone(p.Rows)
			slices.SortStableFunc(cp, func(a, b T) int {
				if sortDesc {
					return compare(b, a)
				}
				return compare(a, b)
			})
			return cp
		}, p.Rows, compare, sortDesc)

		page := bodyRect.H
		if page <= 0 {
			page = 10
		}
		view := useRowWindow(c, ordered, page, 1, p.Selected, p.Controlled, false, focus.Focus, p.OnSelect, p.OnActivate)

		colStyle := func(col TableColumn[T]) Style {
			s := NewStyle().H(1).AlignText(col.Align).Clip()
			if col.Width > 0 {
				s = s.W(col.Width).Fixed()
			} else {
				g := col.Grow
				if g <= 0 {
					g = 1
				}
				s = s.Grow(g)
			}
			return s
		}

		headerCells := make([]Node, 0, len(p.Columns))
		for cIdx, column := range p.Columns {
			title := column.Title
			if sortCol == cIdx {
				if sortDesc {
					title += " ▼"
				} else {
					title += " ▲"
				}
			}
			cs := colStyle(column)
			if column.Compare != nil {
				cs.MouseShape = MouseShapePointer
			}
			headerCells = append(headerCells, Box(Props{
				Key:   strconv.Itoa(cIdx),
				Style: cs,
				OnClick: func(ev *MouseEvent) {
					if column.Compare == nil {
						return
					}
					ev.StopPropagation()
					if sortCol == cIdx {
						setSortDesc(!sortDesc)
					} else {
						setSortCol(cIdx)
						setSortDesc(false)
					}
				},
			}, Text(title, NewStyle().FGColor(th.FGSecondary).Bold().AlignText(column.Align).Truncate())))
		}

		header := Row(Props{
			Style: NewStyle().WPct(100).H(1).PadXY(1, 0).GapAll(2).Fixed(),
		}, headerCells...)

		bodyNodes := make([]Node, 0, view.end-view.start)
		for rIdx := view.start; rIdx < view.end; rIdx++ {
			rowVal := ordered[rIdx]
			isSel := rIdx == view.selected
			rowBG := NoColor
			rowFG := th.FG
			var rowAttrs TextAttr
			if isSel {
				rowBG = th.BGInset
				if focus.Focused {
					rowFG = th.Primary
					rowAttrs |= AttrBold
				}
			}
			cells := make([]Node, 0, len(p.Columns))
			for ci, col := range p.Columns {
				var content Node
				if col.Cell != nil {
					content = col.Cell(rowVal, isSel)
				} else {
					txt := ""
					if col.Render != nil {
						txt = col.Render(rowVal)
					}
					content = Text(txt, Style{FG: rowFG, BG: rowBG, Attrs: rowAttrs, TextAlign: col.Align, TextWrap: WrapTruncate})
				}
				cells = append(cells, Box(Props{Key: strconv.Itoa(ci), Style: colStyle(col).BGColor(rowBG)}, content))
			}
			bodyNodes = append(bodyNodes, Row(Props{
				Style: Style{
					Width:    Pct(100),
					Height:   Cells(1),
					Padding:  PadXY(1, 0),
					Gap:      2,
					BG:       rowBG,
					NoShrink: true,
				},
				Key: rowKey(p.RowKey, rowVal, rIdx),
			}, cells...))
		}

		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Pct(100)
		}
		if st.Height.IsAuto() {
			st.Height = Cells(min(14, len(ordered)+5))
		}
		st.FlexDirection = FlexColumn
		if st.Padding == (Edges{}) {
			st.Padding = PadXY(1, 0)
		}

		return Surface(SurfaceProps{
			ID:        focus.ID,
			Focusable: true,
			AutoFocus: p.AutoFocus,
			Elevation: 2,
			Focused:   focus.Focused,
			Style:     st,
			OnKeyDown: view.keyDown,
		},
			header,
			Divider(DividerProps{Elevation: -2}),
			Col(Props{
				Ref:     measureRef,
				Style:   NewStyle().WPct(100).Grow(1).Clip(),
				OnWheel: view.wheel,
				OnClick: view.click,
			}, bodyNodes...),
		)
	})
}

// TreeNode describes a node in a hierarchical [Tree].
type TreeNode struct {
	ID       string
	Label    string
	Icon     string
	Expanded bool
	Children []TreeNode
}

// TreeProps configures an interactive hierarchical [Tree].
type TreeProps struct {
	Controlled bool
	Roots      []TreeNode
	SelectedID string
	ID         string
	AutoFocus  bool
	Style      Style
	OnSelect   func(TreeNode)
	OnActivate func(TreeNode)
}

type flatTreeRow struct {
	node          TreeNode
	depth, parent int
	expanded      bool
}

type treeIndex struct {
	rows []flatTreeRow
	byID map[string]int
}

var treeComp = Component(func(c *Ctx, p TreeProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	ref, bounds := UseMeasure(c)
	overrides, setOverrides := UseUpdater(c, map[string]bool{})
	index := UseMemo(c, func() treeIndex {
		t := treeIndex{byID: make(map[string]int)}
		var walk func([]TreeNode, int, int)
		walk = func(nodes []TreeNode, depth, parent int) {
			for _, n := range nodes {
				expanded, ok := overrides[n.ID]
				if !ok {
					expanded = n.Expanded
				}
				i := len(t.rows)
				t.byID[n.ID] = i
				t.rows = append(t.rows, flatTreeRow{n, depth, parent, expanded})
				if expanded {
					walk(n.Children, depth+1, i)
				}
			}
		}
		walk(p.Roots, 0, -1)
		return t
	}, p.Roots, overrides)
	sel, setSel := useControlValue(c, p.SelectedID, p.SelectedID, p.Controlled, nil)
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
	page := max(1, bounds.H)
	view := useRowWindow(c, flat, page, 1, index.byID[sel], true, false, focus.Focus, selectRow, activate)
	keys := func(ev *KeyEvent) {
		if len(flat) == 0 {
			return
		}
		i := view.selected
		row := flat[i]
		switch ev.Key {
		case KeyRight:
			if len(row.node.Children) > 0 {
				if row.expanded {
					selectRow(i+1, flat[i+1])
				} else {
					toggle(row)
				}
			}
		case KeyLeft:
			if len(row.node.Children) > 0 && row.expanded {
				toggle(row)
			} else if row.parent >= 0 {
				selectRow(row.parent, flat[row.parent])
			}
		case KeySpace:
			activate(i, row)
		default:
			view.keyDown(ev)
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
	}
	rows := make([]Node, view.end-view.start)
	for j := range rows {
		i := j + view.start
		r := flat[i]
		caret := "  "
		if len(r.node.Children) > 0 {
			if r.expanded {
				caret = "▾ "
			} else {
				caret = "▸ "
			}
		}
		icon := r.node.Icon
		if icon != "" {
			icon += " "
		}
		st := NewStyle().WPct(100).H(1).Fixed().Truncate().FGColor(th.FG)
		if i == view.selected {
			st = st.BGColor(th.BGInset)
			if focus.Focused {
				st = st.FGColor(th.Primary).Bold()
			}
		}
		rows[j] = Text(strings.Repeat(" ", 1+2*r.depth)+caret+icon+r.node.Label, st).Key(r.node.ID)
	}
	return Row(Props{Style: fillStyle(p.Style), ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, Ref: ref, OnWheel: view.wheel, OnKeyDown: keys},
		rowBody(rows, view.click), scrollbar(&th, page, page, len(flat), view.start))
})

// Tree renders an interactive collapsible hierarchical tree view.
func Tree(props TreeProps) *Element {
	return treeComp(props)
}

// AccordionItem defines a disclosure section in an [Accordion].
type AccordionItem struct {
	ID       string
	Title    string
	Expanded bool
	Content  Node
}

// AccordionProps configures a collapsible Neo morphonic [Accordion].
type AccordionProps struct {
	Items    []AccordionItem
	Multiple bool
	ID       string
	Style    Style
}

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
			Icon:    caret,
			Label:   item.Title,
			Variant: ButtonText,
			Style:   NewStyle().WPct(100).Justify(JustifyStart),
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
		})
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

// Accordion renders a stack of collapsible Neo morphonic disclosure panels.
func Accordion(props AccordionProps) *Element {
	return accordionComp(props)
}

// HelpBarProps configures optional styling for [HelpBar].
type HelpBarProps struct {
	Separator string
	Style     Style
}

type helpBarBag struct {
	bindings []KeyBinding
	props    HelpBarProps
}

var helpBarComp = Component(func(c *Ctx, bag helpBarBag) Node {
	th := UseTheme(c)
	sep := bag.props.Separator
	if sep == "" {
		sep = " • "
	}
	var spans []Span
	for _, b := range bag.bindings {
		if !b.Enabled() || (b.HelpKey == "" && b.HelpDesc == "") {
			continue
		}
		if len(spans) > 0 {
			spans = append(spans, S(sep, NewStyle().FGColor(th.Border.BlendOver(th.BG))))
		}
		if b.HelpKey != "" {
			spans = append(spans, S(b.HelpKey, NewStyle().FGColor(th.Primary).Bold()))
		}
		if b.HelpDesc != "" {
			prefix := " "
			if b.HelpKey == "" {
				prefix = ""
			}
			spans = append(spans, S(prefix+b.HelpDesc, NewStyle().FGColor(th.FGSecondary)))
		}
	}
	st := bag.props.Style
	st.TextWrap = WrapTruncate
	return RichText(Props{Style: st}, spans...)
})

// HelpBar renders enabled [KeyBinding] hints concisely on a single styled row.
func HelpBar(bindings []KeyBinding, props ...HelpBarProps) *Element {
	var p HelpBarProps
	if len(props) > 0 {
		p = props[0]
	}
	return helpBarComp(helpBarBag{bindings: bindings, props: p})
}

// CompareOrdered is a convenience comparator for sortable [TableColumn] definitions.
func CompareOrdered[T cmp.Ordered](fn func(row any) T) func(a, b any) int {
	return func(a, b any) int {
		return cmp.Compare(fn(a), fn(b))
	}
}
