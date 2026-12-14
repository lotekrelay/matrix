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
	Scroll        *ScrollOffset
	DefaultScroll ScrollOffset
	HideScrollbar bool
	ID            string
	Focusable     bool
	AutoFocus     bool
	Style         Style
	OnScroll      func(ScrollOffset)
}

var scrollViewComp = Component(func(c *Ctx, p ScrollViewProps) Node {
	nodeRef := UseRef(c, (*HostNode)(nil))
	offset, setOffset := useControlValue(c, p.Scroll, p.DefaultScroll, p.OnScroll)
	contentH, setContentH := UseState(c, 0)
	viewH, setViewH := UseState(c, 0)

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

	barH := viewH
	if p.HideScrollbar {
		barH = 0
	}
	bar := useScrollbar(c, barH, viewH, contentH, offset.Y, func(y int) { setOffset(ScrollOffset{X: offset.X, Y: y}) })

	return Row(Props{Style: st},
		Col(Props{
			ID:        focusID,
			Focusable: p.Focusable,
			AutoFocus: p.AutoFocus,
			Ref:       nodeRef,
			Scroll:    &offset,
			Style:     NewStyle().Grow(1).HPct(100).Scroll(),
			OnLayout: func(Rect) {
				syncMetrics()
			},
			OnScroll: setOffset,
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
	DefaultRatio float64  // Initial fraction, defaults to 0.5.
	Ratio        *float64 // Overrides any saved Dock ratio.
	Vertical     bool     // Stack Top / Bottom instead of Left / Right
	MinFirst     int
	MinSecond    int
	ID           string
	Style        Style
	OnChange     func(float64)
}

var splitPaneComp = Component(func(c *Ctx, p SplitPaneProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID})
	measureRef, boxRect := UseMeasure(c)

	dock := UseContext(c, dockContext)
	managed := p.Ratio == nil && dock.resize != nil && p.ID != ""
	if managed {
		ratio, ok := dock.ratios[p.ID]
		if !ok {
			ratio = p.DefaultRatio
		}
		p.Ratio = &ratio
	}
	ratio, setRatio := useControlValue(c, p.Ratio, p.DefaultRatio, p.OnChange)
	if !(ratio > 0 && ratio < 1) {
		ratio = 0.5
	}

	total := boxRect.W - 1
	prev, next, cursor := KeyLeft, KeyRight, MouseShapeResizeEW
	st := fillStyle(p.Style).Row()
	first, second, handle := NewStyle().HPct(100), NewStyle().HPct(100), NewStyle().W(1).HPct(100)
	if p.Vertical {
		total = boxRect.H - 1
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
		setRatio(r)
		if managed {
			dock.resize(p.ID, r)
		}
	}
	cells := clamp(int(math.Round(ratio * float64(total))))
	if total > 0 {
		first = first.Basis(Cells(cells)).Fixed()
	} else {
		first = first.Grow(ratio)
	}
	fg := th.Border.BlendOver(th.BG)
	if focus.Visible {
		fg = th.Primary
	}
	inner := boxRect.Inset(st.borderInsetsAt(boxRect.W, boxRect.H)).Inset(st.Padding)
	length, line, grip, gripSize := inner.H, "│", "┃", 3
	if p.Vertical {
		length, line, grip, gripSize = inner.W, "─", "━", 5
	}
	if length < gripSize+2 {
		gripSize = 0
	}
	before := length/2 - gripSize/2
	divider := RichText(Props{ID: focus.ID, Focusable: true, Style: handle.Fixed().Clip().CursorShape(cursor).FGColor(fg).WrapMode(WrapChar),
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
	}, S(strings.Repeat(line, before)+strings.Repeat(grip, gripSize)+strings.Repeat(line, length-before-gripSize)))
	return Box(Props{Ref: measureRef, Style: st}, Box(Props{Style: first.Clip()}, c.Children()[0]), divider, Box(Props{Style: second.Grow(1).Clip()}, c.Children()[1]))
})

// SplitPane renders a keyboard- and mouse-resizable horizontal or vertical split view.
func SplitPane(props SplitPaneProps, first, second Node) *Element {
	// Keep both slots even when one pane is conditionally empty.
	return splitPaneComp(props, Fragment(first), Fragment(second))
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
	Items           []TabItem
	ActiveID        *string
	DefaultActiveID string
	KeepMounted     bool // Preserve state in inactive panels with Activity.
	Glass           bool
	Rounded         Radius
	Role            ColorRole
	ID              string
	Style           Style
	OnChange        func(id string)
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
				Box(Props{Style: NewStyle().WPct(100).Grow(1)}, item.Content),
			).Key("panel-"+item.ID))
		} else if isActive {
			activeContent = Box(Props{Style: NewStyle().WPct(100).Grow(1)}, item.Content).Key("panel-" + item.ID)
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

// Tabs renders a tab strip and the active panel.
func Tabs(props TabsProps) *Element {
	return tabsComp(props)
}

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
	return RichText(Props{
		Style:        NewStyle().W(1).HPct(100).Fixed().CursorShape(MouseShapeGrab).FGColor(th.BorderDisabled).WrapMode(WrapChar),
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
		S(strings.Repeat("▎", start)),
		S(strings.Repeat(thumb, size), NewStyle().FGColor(th.Primary)),
		S(strings.Repeat("▎", travel-start)),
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
	keyDown              func(*KeyEvent)
	wheel                func(*MouseEvent)
	click                func(*MouseEvent)
	scroll               func(int)
}

// selected, when set, is the selection a caller owns; accepts reports that the
// caller always takes the selection it is offered through onSelect.
func useRowWindow[T any](c *Ctx, rows []T, page, itemHeight int, selected *int, accepts bool, defaultSelected int, followEnd bool, focus func(), onSelect, onActivate func(int, T)) rowWindow {
	last := len(rows) - 1
	maxTop := max(0, len(rows)-page)
	clamp := func(i int) int { return max(0, min(i, last)) }
	reveal := func(top, i int) int { return max(i-page+1, min(top, i)) }

	followEnd = followEnd && selected == nil
	prev, set := UseState(c, rowPosition{following: followEnd, selected: defaultSelected})
	pos := prev
	if selected != nil {
		pos.following = false
		if pos.selected != clamp(*selected) {
			pos.selected, pos.manual = *selected, false
		}
	} else if followEnd && pos.following {
		pos.selected, pos.top = last, maxTop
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
		if selected == nil || accepts || i == pos.selected {
			set(rowPosition{following: followEnd && i == last, selected: i, top: reveal(pos.top, i)})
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
	scroll := func(top int) {
		next := pos
		next.top = max(0, min(maxTop, top))
		next.manual = true
		next.following = followEnd && next.top == maxTop
		set(next)
	}
	wheel := wheelRows(func(delta int) { scroll(pos.top + delta) })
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
		keyDown: keyDown, wheel: wheel, click: click, scroll: scroll,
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
	Items           []T
	FollowEnd       bool // Follow appended items until the user scrolls away.
	ItemHeight      int  // Fixed item height in rows (default 1)
	Selected        *int // Display index owned by the parent.
	DefaultSelected int
	ItemKey         func(T) string // Stable unique item key. Defaults to the index.
	RenderItem      func(item T, index int, selected, focused bool) Node
	ID              string
	AutoFocus       bool
	Style           Style
	OnSelect        func(index int, item T)
	OnActivate      func(index int, item T)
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
		view := useRowWindow(c, p.Items, page, itemH, p.Selected, false, p.DefaultSelected, p.FollowEnd, focus.Focus, p.OnSelect, p.OnActivate)
		count := view.end - view.start
		cache := UseMemo(c, func() []listLabel {
			if p.RenderItem != nil {
				return nil
			}
			return make([]listLabel, count)
		}, count, p.RenderItem != nil, itemH, th.FG, th.Primary, th.FGHighlightBG)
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
					style = style.FGColor(th.Primary).BGColor(th.FGHighlightBG).Bold()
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
			useScrollbar(c, vpRect.H, page, len(p.Items), view.start, view.scroll),
		)
	})
}

// TableColumn defines one column in a [Table].
type TableColumn[T any] struct {
	Title   string
	Width   int     // Fixed column width in cells (0 uses Grow)
	Grow    float64 // Flex grow weight when Width == 0 (default 1)
	Align   TextAlign
	Cell    func(row T, selected bool) Node
	Compare func(a, b T) int // Enables interactive sorting on this column when non-nil
}

// TableProps configures a sortable Neo morphonic data [Table].
type TableProps[T any] struct {
	Columns         []TableColumn[T]
	Rows            []T
	Selected        *int // Index into Rows of the selected row, owned by the parent.
	DefaultSelected int
	RowKey          func(T) string // Stable unique row key. Defaults to the display index.
	ID              string
	AutoFocus       bool
	Style           Style
	OnSelect        func(index int, row T) // index is the row's position in Rows, whatever the sort.
	OnActivate      func(index int, row T) // index is the row's position in Rows, whatever the sort.
}

// tableOrder holds a table's rows in display order. When a column sort is
// active, index maps each display position to its Rows index and pos maps back.
type tableOrder[T any] struct {
	rows       []T
	index, pos []int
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

// Table renders a Neo morphonic data table with sortable columns, keyboard navigation, and windowed rows.
func Table[T any](props TableProps[T]) *Element {
	return genericComponent("Table", props, func(c *Ctx, p TableProps[T]) Node {
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, bodyRect := UseMeasure(c)

		sortCol, setSortCol := UseState(c, -1)
		sortDesc, setSortDesc := UseState(c, false)
		ownSel, setOwnSel := UseState(c, p.DefaultSelected)

		var compare func(T, T) int
		if sortCol >= 0 && sortCol < len(p.Columns) {
			compare = p.Columns[sortCol].Compare
		}
		sorted := UseMemo(c, func() tableOrder[T] {
			if compare == nil {
				return tableOrder[T]{rows: p.Rows}
			}
			o := tableOrder[T]{rows: make([]T, len(p.Rows)), index: make([]int, len(p.Rows)), pos: make([]int, len(p.Rows))}
			for i := range o.index {
				o.index[i] = i
			}
			slices.SortStableFunc(o.index, func(a, b int) int {
				if sortDesc {
					return compare(p.Rows[b], p.Rows[a])
				}
				return compare(p.Rows[a], p.Rows[b])
			})
			for d, i := range o.index {
				o.rows[d], o.pos[i] = p.Rows[i], d
			}
			return o
		}, p.Rows, compare, sortDesc)
		ordered := sorted.rows

		// Selection is a Rows index; the row window works in display order.
		selRow := ownSel
		if p.Selected != nil {
			selRow = *p.Selected
		}
		shown := selRow
		if sorted.pos != nil && selRow >= 0 && selRow < len(sorted.pos) {
			shown = sorted.pos[selRow]
		}
		rowsIndex := func(d int) int {
			if sorted.index != nil && d >= 0 && d < len(sorted.index) {
				return sorted.index[d]
			}
			return d
		}
		onSelect := func(d int, row T) {
			i := rowsIndex(d)
			if p.Selected == nil {
				setOwnSel(i)
			}
			if p.OnSelect != nil {
				p.OnSelect(i, row)
			}
		}
		var onActivate func(int, T)
		if p.OnActivate != nil {
			onActivate = func(d int, row T) { p.OnActivate(rowsIndex(d), row) }
		}

		page := bodyRect.H
		if page <= 0 {
			page = 10
		}
		view := useRowWindow(c, ordered, page, 1, &shown, p.Selected == nil, shown, false, focus.Focus, onSelect, onActivate)

		bar := useScrollbar(c, bodyRect.H, page, len(ordered), view.start, view.scroll)
		width := bodyRect.W
		if bar != nil {
			width--
		}
		th := UseTheme(c)
		line := UseMemo(c, func() Style { return tableStyle(p.Columns, width) }, p.Columns, width)
		hover, setHover := UseState(c, -1)
		titles := make([]Node, len(p.Columns))
		for i, col := range p.Columns {
			title := col.Title
			props := Props{Style: NewStyle().AlignText(col.Align).FGColor(th.FGSecondary).Bold().Truncate()}
			if col.Compare != nil {
				mark := " ↕"
				if i == sortCol {
					mark = " ↑"
					if sortDesc {
						mark = " ↓"
					}
				}
				title += mark
				props.Style.MouseShape = MouseShapePointer
				props.OnClick = func(ev *MouseEvent) {
					ev.StopPropagation()
					setSortDesc(sortCol == i && !sortDesc)
					setSortCol(i)
				}
			}
			titles[i] = RichText(props, S(title))
		}
		headerStyle := line
		if bar != nil {
			headerStyle.Padding.Right++
		}
		header := Grid(Props{Style: headerStyle}, titles...)
		bodyNodes := make([]Node, 0, view.end-view.start)
		for i := view.start; i < view.end; i++ {
			item := ordered[i]
			selected := i == view.selected
			style := line
			if selected {
				style.BG = th.BGTinted
				if focus.Focused {
					style.BG = th.FGHighlightBG
				}
			} else if i == hover {
				style.BG = th.BGSecondaryHover
			}
			cells := make([]Node, len(p.Columns))
			for j, col := range p.Columns {
				cellStyle := NewStyle().Clip()
				switch col.Align {
				case TextRight:
					cellStyle.JustifyContent = JustifyEnd
				case TextCenter:
					cellStyle.JustifyContent = JustifyCenter
				}
				if selected && j == 0 {
					cellStyle.FG = th.Primary
				}
				var content Node
				if col.Cell != nil {
					content = col.Cell(item, selected)
				}
				cells[j] = Row(Props{Style: cellStyle}, content)
			}
			bodyNodes = append(bodyNodes, Grid(Props{
				Key: rowKey(p.RowKey, item, i), Style: style,
				OnMouseEnter: func(*MouseEvent) { setHover(i) },
				OnMouseLeave: func(*MouseEvent) { setHover(-1) },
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
			Focused:   focus.Focused && len(ordered) == 0,
			Style:     st,
			OnKeyDown: view.keyDown,
		},
			header,
			Divider(),
			Row(Props{Ref: measureRef, Style: NewStyle().WPct(100).Grow(1).Clip(), OnWheel: view.wheel},
				Col(Props{
					Style:   NewStyle().Grow(1).HPct(100).Clip().CursorShape(MouseShapePointer),
					OnClick: view.click,
				}, bodyNodes...), bar),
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
	Roots             []TreeNode
	SelectedID        *string
	DefaultSelectedID string
	ID                string
	AutoFocus         bool
	Style             Style
	OnSelect          func(TreeNode)
	OnActivate        func(TreeNode)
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
	page := max(1, bounds.H)
	view := useRowWindow(c, flat, page, 1, new(treeRowOf(p.Roots, index.byID, sel)), false, 0, false, focus.Focus, selectRow, activate)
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
			st = st.BGColor(th.FGHighlightBG)
			if focus.Focused {
				st = st.FGColor(th.Primary).Bold()
			}
		}
		rows[j] = Text(strings.Repeat(" ", 1+2*r.depth)+caret+icon+r.node.Label, st).Key(r.node.ID)
	}
	return Row(Props{Style: fillStyle(p.Style), ID: focus.ID, Focusable: true, AutoFocus: p.AutoFocus, Ref: ref, OnWheel: view.wheel, OnKeyDown: keys},
		rowBody(rows, view.click), useScrollbar(c, page, page, len(flat), view.start, view.scroll))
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

type helpHint struct {
	KeyBinding
	width int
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
			if h.HelpKey != "" {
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
	st := bag.props.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		st.Height = Cells(1)
	}

	hints := make([]helpHint, 0, len(bag.bindings))
	for _, b := range bag.bindings {
		if !b.Enabled() || (b.HelpKey == "" && b.HelpDesc == "") {
			continue
		}
		w := StringWidth(b.HelpKey) + StringWidth(b.HelpDesc)
		if b.HelpKey != "" && b.HelpDesc != "" {
			w++
		}
		hints = append(hints, helpHint{b, w})
	}
	separator := bag.props.Separator
	start, end, pad, gap, more := fitHelp(hints, first, bounds.W, separator, th.Density == DensityCompact)
	hintProps := func(i int, style Style, click func(*MouseEvent)) Props {
		p := Props{Style: style}
		if click != nil {
			p.Style = style.CursorShape(MouseShapePointer)
			p.OnMouseEnter = func(*MouseEvent) { setHover(i) }
			p.OnMouseLeave = func(*MouseEvent) { setHover(-1) }
			p.OnClick = func(ev *MouseEvent) {
				ev.StopPropagation()
				click(ev)
			}
		}
		return p
	}

	line := NewStyle().H(1).Fixed().NoWrapText()
	var children []Node
	for i := start; i < end; i++ {
		h := hints[i]
		if i > start {
			children = append(children, Text(separator, line.W(gap).FGColor(th.Border)))
		}
		fg, key, bg := th.FGSecondary, th.Primary, th.BGTinted
		if hover == i && h.Handler != nil {
			fg, key, bg = th.FGHighlight, contrastInk(th.Primary), th.Primary
		}
		var cap, label Node
		w := h.width
		if h.HelpKey != "" {
			keyStyle := line.W(StringWidth(h.HelpKey) + 2*pad).Bold().FGColor(key).BGColor(bg)
			if pad > 0 {
				keyStyle = keyStyle.Pill().Borderless().PadXY(pad, 0)
			}
			cap = Text(h.HelpKey, keyStyle)
			w += 2 * pad
		}
		if h.HelpDesc != "" {
			label = Text(h.HelpDesc, line.FGColor(fg))
		}
		var click func(*MouseEvent)
		if h.Handler != nil {
			click = func(ev *MouseEvent) {
				h.Handler(&KeyEvent{Target: ev.Target, CurrentTarget: ev.CurrentTarget, TimeStamp: ev.TimeStamp, Phase: ev.Phase})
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
	body := NewStyle().H(1).Grow(1).Basis(Cells(0)).Clip()
	switch st.TextAlign {
	case TextCenter:
		body = body.Justify(JustifyCenter)
	case TextRight:
		body = body.Justify(JustifyEnd)
	}
	return Box(Props{Style: st},
		Row(Props{Ref: ref, Style: NewStyle().WPct(100).H(1).GapAll(1).Clip()},
			Row(Props{Style: body}, children...), pager))
})

// HelpBar renders enabled shortcuts. Clicking a hint invokes its handler
// with KeyUnknown, since there was no physical keystroke.
func HelpBar(bindings []KeyBinding, props ...HelpBarProps) *Element {
	var p HelpBarProps
	if len(props) > 0 {
		p = props[0]
	}
	return helpBarComp(helpBarBag{bindings: bindings, props: p})
}

// CompareOrdered compares table rows by an ordered field.
func CompareOrdered[Row any, T cmp.Ordered](fn func(Row) T) func(a, b Row) int {
	return func(a, b Row) int {
		return cmp.Compare(fn(a), fn(b))
	}
}
