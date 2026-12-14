package matrix

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
	"unsafe"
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
	Scroll         *ScrollOffset
	DefaultScroll  ScrollOffset
	HideScrollbar  bool
	HorizontalStep int // Horizontal scroll step in cells for Left/Right and Shift+Wheel (default 4).
	ID             string
	Focusable      bool
	AutoFocus      bool
	Style          Style
	OnScroll       func(ScrollOffset)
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
		if maxX <= 0 {
			return false
		}
		nx := max(0, min(maxX, offset.X+delta))
		if nx != offset.X {
			setOffset(ScrollOffset{X: nx, Y: offset.Y})
		}
		return true
	}
	onKeyDown := func(ev *KeyEvent) {
		if ev.Mod != ModNone {
			return
		}
		var dx int
		switch ev.Key {
		case KeyLeft:
			dx = -hStep
		case KeyRight:
			dx = hStep
		default:
			return
		}
		if scrollX(dx) {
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
			OnKeyDown: onKeyDown,
			OnWheel:   onWheel,
			OnScroll:  setOffset,
		}, c.Children()...),
		bar,
	)
})

// ScrollView renders a scrollable viewport with keyboard/wheel scrolling and a Neo scrollbar indicator.
func ScrollView(props ScrollViewProps, children ...Node) *Element {
	return scrollViewComp(props, children...)
}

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
	jump                 func(int)
	reset                func()
}

// useRowIndexWindow manages windowed row selection, scrolling, and keyboard/mouse input
// over a virtual sequence of count items without requiring a materialized backing slice.
func useRowIndexWindow(c *Ctx, count, page, itemHeight int, selected *int, accepts bool, defaultSelected int, followEnd bool, scrollOff int, focus func(), onSelect, onActivate func(int)) rowWindow {
	last := count - 1
	maxTop := max(0, count-page)
	clamp := func(i int) int { return max(0, min(i, last)) }
	reveal := func(top, i int) int { return windowRevealMargin(top, i, page, count, scrollOff) }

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
		if count == 0 {
			return
		}
		i = clamp(i)
		if selected == nil || accepts || i == pos.selected {
			set(rowPosition{following: followEnd && i == last, selected: i, top: reveal(pos.top, i)})
		}
		if onSelect != nil {
			onSelect(i)
		}
	}
	reset := func() {
		set(rowPosition{following: followEnd, selected: 0, top: 0})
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
			onActivate(i)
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
		start: pos.top, end: end, selected: pos.selected,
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

func trimLastRune(s string) string {
	if s == "" {
		return ""
	}
	_, size := utf8.DecodeLastRuneInString(s)
	return s[:len(s)-size]
}

// editFilterKey processes text-editing keystrokes for inline filter/search bars.
func editFilterKey(ev *KeyEvent, query string) (handled bool, nextQuery string, stillEditing bool) {
	switch {
	case ev.Key == KeyEscape:
		return true, "", false
	case ev.Key == KeyEnter:
		return true, query, false
	case ev.Key == KeyBackspace:
		return true, trimLastRune(query), true
	case ev.Matches("ctrl+u"):
		return true, "", true
	case ev.Key == KeySpace && ev.Mod&(ModCtrl|ModAlt|ModSuper) == 0:
		return true, query + " ", true
	case ev.Key == KeyRune && ev.Mod&(ModCtrl|ModAlt|ModSuper) == 0:
		if ev.Text != "" {
			return true, query + ev.Text, true
		}
		if ev.Rune != 0 {
			return true, query + string(ev.Rune), true
		}
	}
	return false, query, true
}

func isNavKey(k Key) bool {
	switch k {
	case KeyUp, KeyDown, KeyPageUp, KeyPageDown, KeyHome, KeyEnd:
		return true
	}
	return false
}

func sanitizeInlinePaste(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return s
}

func renderFilterBar(th Theme, prefix, query, placeholder string, editing bool, right string) Node {
	bg := th.BGInset
	if editing {
		bg = th.BGTinted
	}
	var querySpans []Span
	if query != "" {
		querySpans = append(querySpans, S(query, NewStyle().FGColor(th.FG)))
	}
	if editing {
		querySpans = append(querySpans, S("▏", NewStyle().FGColor(th.Primary).Bold()))
		if query == "" && placeholder != "" {
			querySpans = append(querySpans, S(placeholder, NewStyle().FGColor(th.FGSecondary)))
		}
	} else if query == "" && placeholder != "" {
		querySpans = append(querySpans, S(placeholder, NewStyle().FGColor(th.FGSecondary)))
	}
	var rightNode Node
	if right != "" {
		rightNode = Text(right, NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed())
	}
	return Row(Props{Style: NewStyle().WPct(100).H(1).Fixed().BGColor(bg).PadXY(1, 0).GapAll(1).Clip()},
		Text(prefix, NewStyle().FGColor(th.Primary).Bold().NoWrapText().Fixed()),
		RichText(Props{Style: NewStyle().Grow(1).H(1).Truncate()}, querySpans...),
		rightNode,
	)
}

// VirtualListProps configures a high-performance windowed [VirtualList].
type VirtualListProps[T any] struct {
	Items             []T
	FollowEnd         bool // Follow appended items until the user scrolls away.
	ItemHeight        int  // Fixed item height in rows (default 1)
	Selected          *int // Display index owned by the parent (original slice index when filtered).
	DefaultSelected   int
	ItemKey           func(T) string // Stable unique item key. Defaults to the index.
	RenderItem        func(item T, index int, selected, focused bool) Node
	Filterable        bool           // Enables inline '/' fuzzy filtering bar.
	FilterText        *string        // Controlled filter query owned by the parent.
	DefaultFilterText string         // Initial uncontrolled filter query.
	FilterKey         func(T) string // Extracts searchable text per item (defaults to fmt.Sprint).
	OnFilterChange    func(string)   // Called whenever the filter query changes.
	ID                string
	AutoFocus         bool
	Style             Style
	OnSelect          func(index int, item T)
	OnActivate        func(index int, item T)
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

type vlistFilterState struct {
	query string
	open  bool
}

type vlistFilterCache[T any] struct {
	valid     bool
	srcPtr    *T
	srcLen    int
	query     string
	prevQuery string
	keyFnID   unsafe.Pointer
	items     []T
	index     []int   // display index -> original Items index
	pos       []int   // original Items index -> display index (-1 if excluded)
	hits      [][]int // matched rune positions for each displayed item
}

// VirtualList renders only visible items inside a viewport, scaling to 100,000+ entries in O(visible) time.
func VirtualList[T any](props VirtualListProps[T]) *Element {
	return genericComponent("VirtualList", props, func(c *Ctx, p VirtualListProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, vpRect := UseMeasure(c)
		fState, setFState := UseState(c, vlistFilterState{query: p.DefaultFilterText})
		fCacheRef := UseRef(c, vlistFilterCache[T]{prevQuery: p.DefaultFilterText})

		hasFilterFeature := p.Filterable || p.FilterText != nil || p.DefaultFilterText != ""
		filterText := fState.query
		if p.FilterText != nil {
			filterText = *p.FilterText
		}
		filtering := fState.open
		filterActive := hasFilterFeature && filterText != ""

		displayItems := p.Items
		var filtered *vlistFilterCache[T]
		if filterActive {
			fc := &fCacheRef.Current
			srcPtr := unsafe.SliceData(p.Items)
			keyID := funcIdentity(p.FilterKey)
			if !fc.valid || fc.srcPtr != srcPtr || fc.srcLen != len(p.Items) || fc.query != filterText || fc.keyFnID != keyID {
				matched := make([]T, 0, min(len(p.Items), 64))
				indices := make([]int, 0, min(len(p.Items), 64))
				pos := make([]int, len(p.Items))
				hits := make([][]int, 0, min(len(p.Items), 64))
				for i, it := range p.Items {
					if _, positions, ok := FuzzyMatch(filterText, filterKeyOf(p.FilterKey, it)); ok {
						pos[i] = len(matched)
						matched = append(matched, it)
						indices = append(indices, i)
						hits = append(hits, positions)
					} else {
						pos[i] = -1
					}
				}
				fc.valid = true
				fc.srcPtr = srcPtr
				fc.srcLen = len(p.Items)
				fc.query = filterText
				fc.keyFnID = keyID
				fc.items = matched
				fc.index = indices
				fc.pos = pos
				fc.hits = hits
			}
			filtered = fc
			displayItems = fc.items
		}

		selPtr := p.Selected
		defaultSel := p.DefaultSelected
		onSelect := p.OnSelect
		onActivate := p.OnActivate
		if filtered != nil {
			idxMap := filtered.index
			if p.Selected != nil {
				mapped := 0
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
			if p.OnSelect != nil {
				onSelect = func(d int, item T) { p.OnSelect(idxMap[d], item) }
			}
			if p.OnActivate != nil {
				onActivate = func(d int, item T) { p.OnActivate(idxMap[d], item) }
			}
		}

		itemH := max(1, p.ItemHeight)
		page := max(1, vpRect.H/itemH)
		if vpRect.H <= 0 {
			page = 12
		}
		view := useRowWindow(c, displayItems, page, itemH, selPtr, false, defaultSel, p.FollowEnd, 0, focus.Focus, onSelect, onActivate)

		if hasFilterFeature && filterText != fCacheRef.Current.prevQuery {
			fCacheRef.Current.prevQuery = filterText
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
		}, count, p.RenderItem != nil, itemH, th.FG, th.Primary, th.FGHighlightBG)
		rows := make([]Node, count)
		stRow := NewStyle().WPct(100).H(itemH).Fixed().Clip()
		for i := range rows {
			idx := view.start + i
			it := displayItems[idx]
			origIdx := idx
			if filtered != nil {
				origIdx = filtered.index[idx]
			}
			selected := idx == view.selected
			key := rowKey(p.ItemKey, it, origIdx)
			if p.RenderItem != nil {
				rows[i] = Box(Props{Key: key, Style: stRow}, p.RenderItem(it, origIdx, selected, focus.Focused))
				continue
			}
			label := toLabel(it)
			if filtered != nil {
				var positions []int
				if p.FilterKey == nil {
					positions = filtered.hits[idx]
				} else if _, pos, ok := FuzzyMatch(filterText, label); ok {
					positions = pos
				}
				rowSt := stRow.Truncate().FGColor(th.FG)
				baseSt := NewStyle().FGColor(th.FG)
				matchSt := NewStyle().FGColor(th.Primary).Bold().Underline()
				if selected {
					rowSt = rowSt.FGColor(th.Primary).BGColor(th.FGHighlightBG).Bold()
					baseSt = NewStyle().FGColor(th.Primary).Bold()
					matchSt = NewStyle().FGColor(th.FGHighlight).Bold().Underline()
				}
				if len(positions) > 0 {
					rows[i] = RichText(Props{Key: key, Style: rowSt}, StyleIndices(label, positions, matchSt, baseSt)...)
				} else {
					rows[i] = Text(label, rowSt).Key(key)
				}
				continue
			}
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

		if !hasFilterFeature {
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
				useScrollbar(c, vpRect.H, page, len(displayItems), view.start, view.scroll),
			)
		}

		updateFilter := func(nextQ string, nextOpen bool) {
			nextState := fState
			if p.FilterText == nil {
				nextState.query = nextQ
			}
			nextState.open = nextOpen
			if nextState != fState {
				setFState(nextState)
			}
			if nextQ != filterText && p.OnFilterChange != nil {
				p.OnFilterChange(nextQ)
			}
		}

		keyDown := func(ev *KeyEvent) {
			if p.Filterable && filtering {
				if handled, nextQ, still := editFilterKey(ev, filterText); handled {
					ev.StopPropagation()
					ev.PreventDefault()
					updateFilter(nextQ, still)
					return
				}
				if isNavKey(ev.Key) {
					view.keyDown(ev)
				}
				return
			}
			if p.Filterable && ev.Matches("/") {
				ev.StopPropagation()
				ev.PreventDefault()
				updateFilter(filterText, true)
				return
			}
			if p.Filterable && filterText != "" && ev.Key == KeyEscape {
				ev.StopPropagation()
				ev.PreventDefault()
				updateFilter("", false)
				return
			}
			view.keyDown(ev)
		}
		onPaste := func(ev *PasteEvent) {
			if !p.Filterable || !filtering || ev.Text == "" {
				return
			}
			ev.StopPropagation()
			ev.PreventDefault()
			updateFilter(filterText+sanitizeInlinePaste(ev.Text), filtering)
		}

		var filterBar Node
		if filtering || filterText != "" {
			filterBar = renderFilterBar(th, "/", filterText, "Filter…", filtering, fmt.Sprintf("%d/%d", len(displayItems), len(p.Items)))
		}

		st := fillStyle(p.Style)
		st.FlexDirection = FlexColumn
		return Col(Props{
			ID:        focus.ID,
			Focusable: true,
			AutoFocus: p.AutoFocus,
			Style:     st,
			OnKeyDown: keyDown,
			OnPaste:   onPaste,
		},
			filterBar,
			Row(Props{Ref: measureRef, Style: NewStyle().WPct(100).Grow(1).Clip(), OnWheel: view.wheel},
				rowBody(rows, view.click),
				useScrollbar(c, vpRect.H, page, len(displayItems), view.start, view.scroll),
			),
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
	Columns           []TableColumn[T]
	Rows              []T
	Selected          *int // Index into Rows of the selected row, owned by the parent.
	DefaultSelected   int
	RowKey            func(T) string // Stable unique row key. Defaults to the display index.
	Filterable        bool           // Enables inline '/' fuzzy filtering bar.
	FilterText        *string        // Controlled filter query owned by the parent.
	DefaultFilterText string         // Initial uncontrolled filter query.
	FilterKey         func(T) string // Extracts searchable text per row (defaults to fmt.Sprint).
	OnFilterChange    func(string)   // Called whenever the filter query changes.
	Bordered          bool           // Renders box-drawing outer borders and header/column dividers.
	ID                string
	AutoFocus         bool
	Style             Style
	OnSelect          func(index int, row T) // index is the row's position in Rows, whatever the filter or sort.
	OnActivate        func(index int, row T) // index is the row's position in Rows, whatever the filter or sort.
}

// tableOrder holds a table's rows in display order. When filtering or sorting is
// active, index maps each display position to its Rows index and pos maps back (-1 if filtered out).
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

func borderedColWidths[T any](cols []TableColumn[T], width int) (widths []int, cellPad int) {
	n := len(cols)
	if n == 0 {
		return nil, 0
	}
	inner := max(0, width-(n+1))
	if inner >= 3*n {
		cellPad = 1
	}
	widths = make([]int, n)
	fixedSum, flexCount := 0, 0
	flexWeight := 0.0
	for _, col := range cols {
		if col.Width > 0 {
			fixedSum += col.Width + 2*cellPad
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
	if flexCount > 0 && inner > fixedBudget {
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
			want := col.Width + 2*cellPad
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
	return widths, cellPad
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

// Table renders a Neo morphonic data table with sortable columns, optional fuzzy filtering,
// box-drawing borders, keyboard navigation, and windowed rows.
func Table[T any](props TableProps[T]) *Element {
	return genericComponent("Table", props, func(c *Ctx, p TableProps[T]) Node {
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, bodyRect := UseMeasure(c)

		sortCol, setSortCol := UseState(c, -1)
		sortDesc, setSortDesc := UseState(c, false)
		selRow, setSelRow := useControlValue(c, p.Selected, p.DefaultSelected, nil)
		filterText, setFilterText := useControlValue(c, p.FilterText, p.DefaultFilterText, p.OnFilterChange)
		filtering, setFiltering := UseState(c, false)

		hasFilterFeature := p.Filterable || p.FilterText != nil || p.DefaultFilterText != ""
		activeQuery := ""
		if hasFilterFeature {
			activeQuery = filterText
		}

		var compare func(T, T) int
		if sortCol >= 0 && sortCol < len(p.Columns) {
			compare = p.Columns[sortCol].Compare
		}
		sorted := UseMemo(c, func() tableOrder[T] {
			if compare == nil && activeQuery == "" {
				return tableOrder[T]{rows: p.Rows}
			}
			var idx []int
			if activeQuery != "" {
				idx = make([]int, 0, len(p.Rows))
				for i, row := range p.Rows {
					if _, _, ok := FuzzyMatch(activeQuery, filterKeyOf(p.FilterKey, row)); ok {
						idx = append(idx, i)
					}
				}
			} else {
				idx = make([]int, len(p.Rows))
				for i := range idx {
					idx[i] = i
				}
			}
			if compare != nil {
				slices.SortStableFunc(idx, func(a, b int) int {
					if sortDesc {
						return compare(p.Rows[b], p.Rows[a])
					}
					return compare(p.Rows[a], p.Rows[b])
				})
			}
			o := tableOrder[T]{
				rows:  make([]T, len(idx)),
				index: idx,
				pos:   make([]int, len(p.Rows)),
			}
			for i := range o.pos {
				o.pos[i] = -1
			}
			for d, i := range idx {
				o.rows[d], o.pos[i] = p.Rows[i], d
			}
			return o
		}, p.Rows, compare, sortDesc, activeQuery, p.FilterKey)
		ordered := sorted.rows

		// Selection is a Rows index; the row window works in display order.
		shown := selRow
		if sorted.pos != nil {
			if selRow >= 0 && selRow < len(sorted.pos) && sorted.pos[selRow] >= 0 {
				shown = sorted.pos[selRow]
			} else {
				shown = 0
			}
		}
		rowsIndex := func(d int) int {
			if sorted.index != nil && d >= 0 && d < len(sorted.index) {
				return sorted.index[d]
			}
			return d
		}
		onSelect := func(d int, row T) {
			i := rowsIndex(d)
			setSelRow(i)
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
		view := useRowWindow(c, ordered, page, 1, &shown, p.Selected == nil, shown, false, 0, focus.Focus, onSelect, onActivate)

		keyDown := view.keyDown
		var onPaste func(*PasteEvent)
		if hasFilterFeature {
			keyDown = func(ev *KeyEvent) {
				if p.Filterable && filtering {
					if handled, nextQ, still := editFilterKey(ev, filterText); handled {
						ev.StopPropagation()
						ev.PreventDefault()
						if nextQ != filterText {
							setFilterText(nextQ)
						}
						if still != filtering {
							setFiltering(still)
						}
						return
					}
					if isNavKey(ev.Key) {
						view.keyDown(ev)
					}
					return
				}
				if p.Filterable && ev.Matches("/") {
					ev.StopPropagation()
					ev.PreventDefault()
					setFiltering(true)
					return
				}
				if p.Filterable && filterText != "" && ev.Key == KeyEscape {
					ev.StopPropagation()
					ev.PreventDefault()
					setFilterText("")
					return
				}
				view.keyDown(ev)
			}
			onPaste = func(ev *PasteEvent) {
				if !p.Filterable || !filtering || ev.Text == "" {
					return
				}
				ev.StopPropagation()
				ev.PreventDefault()
				setFilterText(filterText + sanitizeInlinePaste(ev.Text))
			}
		}

		bar := useScrollbar(c, bodyRect.H, page, len(ordered), view.start, view.scroll)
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
		titles := make([]Node, len(p.Columns))
		for i, col := range p.Columns {
			title := col.Title
			props := Props{Style: NewStyle().WPct(100).AlignText(col.Align).FGColor(th.FGSecondary).Bold().Truncate()}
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

		var filterBar Node
		showFilterBar := hasFilterFeature && (filtering || filterText != "")
		if showFilterBar {
			filterBar = renderFilterBar(th, "/", filterText, "Filter…", filtering, fmt.Sprintf("%d/%d", len(ordered), len(p.Rows)))
		}

		if p.Bordered {
			colW, cellPad := borderedColWidths(p.Columns, width)
			borderSt := NewStyle().FGColor(th.Border).NoWrapText().Fixed()
			vSep := func() Node { return Text("│", borderSt.W(1).H(1)) }
			ruleNode := func(left, join, right rune) Node {
				if len(colW) == 0 {
					return nil
				}
				return Text(tableRule(left, join, right, colW), borderSt.W(width).H(1))
			}

			headerCells := make([]Node, 0, 2*len(p.Columns)+1)
			for j := range p.Columns {
				headerCells = append(headerCells, vSep())
				headerCells = append(headerCells, Box(Props{Style: NewStyle().W(colW[j]).H(1).Fixed().PadXY(cellPad, 0).Clip()}, titles[j]))
			}
			if len(p.Columns) > 0 {
				headerCells = append(headerCells, vSep())
			}
			header := Row(Props{Style: NewStyle().W(width).H(1).Fixed().Clip()}, headerCells...)

			bodyNodes := make([]Node, 0, view.end-view.start)
			for i := view.start; i < view.end; i++ {
				item := ordered[i]
				selected := i == view.selected
				rowSt := NewStyle().W(width).H(1).Fixed().Clip()
				if selected {
					rowSt.BG = th.BGTinted
					if focus.Focused {
						rowSt.BG = th.FGHighlightBG
					}
				} else if i == hover {
					rowSt.BG = th.BGSecondaryHover
				}
				rowParts := make([]Node, 0, 2*len(p.Columns)+1)
				for j, col := range p.Columns {
					rowParts = append(rowParts, vSep())
					cellSt := NewStyle().W(colW[j]).H(1).Fixed().PadXY(cellPad, 0).Clip()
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
					rowParts = append(rowParts, Row(Props{Style: cellSt}, content))
				}
				if len(p.Columns) > 0 {
					rowParts = append(rowParts, vSep())
				}
				bodyNodes = append(bodyNodes, Row(Props{
					Key:          rowKey(p.RowKey, item, rowsIndex(i)),
					Style:        rowSt,
					OnMouseEnter: func(*MouseEvent) { setHover(i) },
					OnMouseLeave: func(*MouseEvent) { setHover(-1) },
				}, rowParts...))
			}

			overhead := 4
			if showFilterBar {
				overhead++
			}
			st := p.Style
			if st.Width.IsAuto() {
				st.Width = Pct(100)
			}
			if st.Height.IsAuto() {
				st.Height = Cells(min(16, len(ordered)+overhead))
			}
			st.FlexDirection = FlexColumn

			return Box(Props{
				ID:        focus.ID,
				Focusable: true,
				AutoFocus: p.AutoFocus,
				Style:     st,
				OnKeyDown: keyDown,
				OnPaste:   onPaste,
			},
				filterBar,
				ruleNode('┌', '┬', '┐'),
				header,
				ruleNode('├', '┼', '┤'),
				Row(Props{Ref: measureRef, Style: NewStyle().WPct(100).Grow(1).Clip(), OnWheel: view.wheel},
					Col(Props{
						Style:   NewStyle().Grow(1).HPct(100).Clip().CursorShape(MouseShapePointer),
						OnClick: view.click,
					}, bodyNodes...),
					bar,
				),
				ruleNode('└', '┴', '┘'),
			)
		}

		line := UseMemo(c, func() Style { return tableStyle(p.Columns, width) }, p.Columns, width)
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
				Key: rowKey(p.RowKey, item, rowsIndex(i)), Style: style,
				OnMouseEnter: func(*MouseEvent) { setHover(i) },
				OnMouseLeave: func(*MouseEvent) { setHover(-1) },
			}, cells...))
		}
		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Pct(100)
		}
		if st.Height.IsAuto() {
			overhead := 5
			if showFilterBar {
				overhead++
			}
			st.Height = Cells(min(14, len(ordered)+overhead))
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
			OnKeyDown: keyDown,
			OnPaste:   onPaste,
		},
			filterBar,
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

// TreeConnectors constants select branch connector line styles in [TreeProps.TreeConnectors].
const (
	TreeConnectorsNone uint8 = iota
	TreeConnectorsDefault
	TreeConnectorsRounded
)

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
	TreeConnectors    uint8 // TreeConnectorsNone, TreeConnectorsDefault, or TreeConnectorsRounded.
	OpenIcon          string
	ClosedIcon        string
	ScrollOff         int // Vertical context margin (in rows) kept around the selected node.
	RenderNode        func(node TreeNode, selected, focused bool) Node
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
	index := UseMemo(c, func() treeIndex {
		t := treeIndex{byID: make(map[string]int)}
		lastBranch := "└── "
		if p.TreeConnectors == TreeConnectorsRounded {
			lastBranch = "╰── "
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
				if p.TreeConnectors != TreeConnectorsNone && depth > 0 {
					if isLast {
						conn = prefix + lastBranch
						childPrefix = prefix + "    "
					} else {
						conn = prefix + "├── "
						childPrefix = prefix + "│   "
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
	}, p.Roots, overrides, p.TreeConnectors)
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
	view := useRowWindow(c, flat, page, 1, new(treeRowOf(p.Roots, index.byID, sel)), false, 0, false, p.ScrollOff, focus.Focus, selectRow, activate)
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
		} else if p.TreeConnectors == TreeConnectorsNone || r.depth == 0 {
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
			if p.TreeConnectors != TreeConnectorsNone && r.depth > 0 {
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
		if p.TreeConnectors != TreeConnectorsNone && r.depth > 0 {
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

// HelpBarProps configures optional styling and expandable full-help behavior for [HelpBar].
type HelpBarProps struct {
	Separator        string
	Expandable       bool
	Expanded         *bool
	DefaultExpanded  bool
	OnExpandedChange func(bool)
	Style            Style
}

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

// HelpBar renders enabled command shortcuts. Clicking a hint invokes its
// Action or Handler (with KeyUnknown when using Handler, since there was no
// physical keystroke).
func HelpBar(commands []CommandItem, props ...HelpBarProps) *Element {
	var p HelpBarProps
	if len(props) > 0 {
		p = props[0]
	}
	return helpBarComp(helpBarBag{commands: commands, props: p})
}

// PageBounds computes the half-open slice interval [start, end) for 0-based page,
// perPage items per page, and total items, clamped safely within [0, total].
func PageBounds(page, perPage, total int) (start, end int) {
	if total <= 0 || perPage <= 0 {
		return 0, 0
	}
	if page < 0 {
		page = 0
	}
	if page > total/perPage || page*perPage >= total {
		return total, total
	}
	start = page * perPage
	end = min(total, start+perPage)
	return start, end
}

// PaginatorProps configures an interactive page indicator and switcher [Paginator].
type PaginatorProps struct {
	Page        *int
	DefaultPage int
	TotalPages  int
	Dots        bool
	ID          string
	AutoFocus   bool
	Role        ColorRole
	Style       Style
	OnChange    func(int)
}

var paginatorComp = Component(func(c *Ctx, p PaginatorProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
	rawPage, setRawPage := useControlValue(c, p.Page, p.DefaultPage, p.OnChange)

	total := max(0, p.TotalPages)
	cur := 0
	if total > 0 {
		cur = max(0, min(total-1, rawPage))
	}
	goTo := func(next int) {
		if total <= 0 {
			return
		}
		next = max(0, min(total-1, next))
		if next != cur {
			setRawPage(next)
		}
	}

	onKeyDown := func(ev *KeyEvent) {
		if total <= 0 {
			return
		}
		switch {
		case ev.Key == KeyLeft || ev.Matches("h") || ev.Key == KeyPageUp:
			goTo(cur - 1)
		case ev.Key == KeyRight || ev.Matches("l") || ev.Key == KeyPageDown:
			goTo(cur + 1)
		case ev.Key == KeyHome:
			goTo(0)
		case ev.Key == KeyEnd:
			goTo(total - 1)
		default:
			return
		}
		ev.StopPropagation()
		ev.PreventDefault()
	}

	accent := th.accentOr(p.Role, th.Primary)
	st := p.Style
	st.FlexDirection = FlexRow
	st.AlignItems = AlignCenter
	if st.Gap == 0 {
		st.Gap = 1
	}
	if st.Height.IsAuto() {
		st.Height = Cells(1)
	}
	st.NoShrink = true
	if focus.Visible {
		st = st.BGColor(th.BGTinted)
	}

	if p.Dots {
		dots := make([]Node, 0, total)
		for i := range total {
			idx := i
			glyph := "○"
			dotSt := NewStyle().H(1).Fixed().NoWrapText().FGColor(th.FGSecondary).CursorShape(MouseShapePointer)
			if idx == cur {
				glyph = "●"
				dotSt = dotSt.FGColor(accent).Bold()
			}
			dots = append(dots, RichText(Props{
				Key:   strconv.Itoa(idx),
				Style: dotSt,
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					focus.Focus()
					goTo(idx)
				},
			}, S(glyph)))
		}
		return Row(Props{
			ID:        focus.ID,
			Focusable: true,
			AutoFocus: p.AutoFocus,
			Style:     st,
			OnKeyDown: onKeyDown,
		}, dots...)
	}

	prevFG, nextFG := th.FGSecondary, th.FGSecondary
	if cur > 0 {
		prevFG = accent
	}
	if total > 0 && cur < total-1 {
		nextFG = accent
	}
	prevSt := NewStyle().H(1).Fixed().NoWrapText().FGColor(prevFG)
	if cur > 0 {
		prevSt = prevSt.Bold().CursorShape(MouseShapePointer)
	}
	nextSt := NewStyle().H(1).Fixed().NoWrapText().FGColor(nextFG)
	if total > 0 && cur < total-1 {
		nextSt = nextSt.Bold().CursorShape(MouseShapePointer)
	}

	label := "0/0"
	if total > 0 {
		label = fmt.Sprintf("%d/%d", cur+1, total)
	}
	labelSt := NewStyle().H(1).Fixed().NoWrapText().FGColor(th.FG)
	if focus.Focused {
		labelSt = labelSt.FGColor(accent).Bold()
	}

	return Row(Props{
		ID:        focus.ID,
		Focusable: true,
		AutoFocus: p.AutoFocus,
		Style:     st,
		OnKeyDown: onKeyDown,
	},
		RichText(Props{
			Style: prevSt,
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				focus.Focus()
				goTo(cur - 1)
			},
		}, S("‹")),
		Text(label, labelSt),
		RichText(Props{
			Style: nextSt,
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				focus.Focus()
				goTo(cur + 1)
			},
		}, S("›")),
	)
})

// Paginator renders a keyboard- and mouse-accessible pagination control in arabic (1/N) or dot mode.
func Paginator(props PaginatorProps) *Element {
	return paginatorComp(props)
}

// BulletItem defines one entry (with optional nested sub-items) in a [BulletList].
type BulletItem struct {
	Text     string
	Children []BulletItem
}

// ListEnumerator formats the marker prefix for 0-based item index in a [BulletList].
type ListEnumerator func(index int) string

// EnumBullet renders a round bullet marker ("•").
func EnumBullet(int) string { return "•" }

// EnumDash renders a hyphen-dash marker ("-").
func EnumDash(int) string { return "-" }

// EnumAsterisk renders an asterisk marker ("*").
func EnumAsterisk(int) string { return "*" }

// EnumArabic renders 1-based decimal markers ("1.", "2.", ...).
func EnumArabic(index int) string { return strconv.Itoa(max(0, index)+1) + "." }

// EnumAlpha renders 1-based uppercase alphabetic markers ("A.", "B.", ..., "Z.", "AA.", ...).
func EnumAlpha(index int) string {
	n := max(0, index)
	var buf [8]byte
	i := len(buf)
	for {
		i--
		buf[i] = byte('A' + n%26)
		n = n/26 - 1
		if n < 0 {
			break
		}
	}
	return string(buf[i:]) + "."
}

var romanNumerals = [...]struct {
	val int
	sym string
}{
	{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"},
	{100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"},
	{10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"},
}

// EnumRoman renders 1-based uppercase Roman numeral markers ("I.", "II.", "III.", "IV.", ...).
func EnumRoman(index int) string {
	n := max(0, index) + 1
	var sb strings.Builder
	for _, r := range romanNumerals {
		for n >= r.val {
			sb.WriteString(r.sym)
			n -= r.val
		}
	}
	sb.WriteByte('.')
	return sb.String()
}

// BulletListProps configures a flat or nested styled [BulletList].
type BulletListProps struct {
	Items       []BulletItem
	Enumerator  ListEnumerator // Marker formatter per item (defaults to EnumBullet).
	Indent      int            // Spaces indented per nesting level (default 2).
	Role        ColorRole
	MarkerStyle Style
	ItemStyle   Style
	Style       Style
	ID          string
}

var bulletListComp = Component(func(c *Ctx, p BulletListProps) Node {
	th := UseTheme(c)
	enum := p.Enumerator
	if enum == nil {
		enum = EnumBullet
	}
	indent := p.Indent
	if indent <= 0 {
		indent = 2
	}
	markerBase := NewStyle().FGColor(th.accentOr(p.Role, th.Primary)).NoWrapText().Fixed().Merge(p.MarkerStyle)
	itemBase := NewStyle().FGColor(th.FG).Grow(1).Merge(p.ItemStyle)

	var rows []Node
	var walk func(items []BulletItem, depth int)
	walk = func(items []BulletItem, depth int) {
		if len(items) == 0 {
			return
		}
		markers := make([]string, len(items))
		maxW := 0
		for i := range items {
			m := enum(i)
			markers[i] = m
			if w := StringWidth(m); w > maxW {
				maxW = w
			}
		}
		padLeft := depth * indent
		for i, it := range items {
			m := markers[i]
			if pad := maxW - StringWidth(m); pad > 0 {
				m += strings.Repeat(" ", pad)
			}
			rowSt := NewStyle().WPct(100).GapAll(1)
			if padLeft > 0 {
				rowSt.Padding.Left = padLeft
			}
			rows = append(rows, Row(Props{Style: rowSt},
				Text(m, markerBase),
				Text(it.Text, itemBase),
			))
			if len(it.Children) > 0 {
				walk(it.Children, depth+1)
			}
		}
	}
	walk(p.Items, 0)

	st := p.Style
	st.FlexDirection = FlexColumn
	return Col(Props{ID: p.ID, Style: st}, rows...)
})

// BulletList renders flat or nested styled lists using configurable enumerators,
// working seamlessly in live applications and static [RenderString] output.
func BulletList(props BulletListProps) *Element {
	return bulletListComp(props)
}

// CompareOrdered compares table rows by an ordered field.
func CompareOrdered[Row any, T cmp.Ordered](fn func(Row) T) func(a, b Row) int {
	return func(a, b Row) int {
		return cmp.Compare(fn(a), fn(b))
	}
}
