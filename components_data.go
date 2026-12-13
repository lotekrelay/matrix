package matrix

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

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

type scrollViewBag struct {
	props    ScrollViewProps
	children []Node
}

var scrollViewComp = Component(func(c *Ctx, bag scrollViewBag) Node {
	p := bag.props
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

	var focusID string
	focusable := p.Focusable
	if focusable || p.ID != "" {
		fh := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		focusID = fh.ID
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		st.Height = Pct(100)
	}
	st.FlexDirection = FlexRow

	var bar Node
	if !p.HideScrollbar && contentH > viewH && viewH > 0 {
		thumbH := max(1, int(math.Round(float64(viewH)*float64(viewH)/float64(contentH))))
		maxScroll := max(1, contentH-viewH)
		thumbTop := min(viewH-thumbH, int(math.Round(float64(curY)/float64(maxScroll)*float64(viewH-thumbH))))
		cells := make([]Node, viewH)
		trackFG := Mix(th.BG, th.Border.BlendOver(th.BG), 0.55)
		thumbFG := Mix(th.BG, th.Primary, 0.70)
		for i := range viewH {
			ch := "│"
			fg := trackFG
			if i >= thumbTop && i < thumbTop+thumbH {
				ch = "┃"
				fg = thumbFG
			}
			cells[i] = Text(ch, NewStyle().FGColor(fg).NoWrapText()).Key(fmt.Sprintf("sb-%d", i))
		}
		bar = Col(Props{Style: NewStyle().W(1).HPct(100).Fixed()}, cells...)
	}

	return Row(Props{Style: st},
		Col(Props{
			ID:               focusID,
			Focusable:        focusable,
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
		}, bag.children...),
		bar,
	)
})

// ScrollView renders a scrollable viewport with keyboard/wheel scrolling and a Neo scrollbar indicator.
func ScrollView(props ScrollViewProps, children ...Node) *Element {
	return scrollViewComp(scrollViewBag{props: props, children: children})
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

	minA := max(2, p.MinFirst)
	minB := max(2, p.MinSecond)

	setClamped := func(next float64) {
		total := boxRect.W
		if p.Vertical {
			total = boxRect.H
		}
		if total > minA+minB+1 {
			lo := float64(minA) / float64(total-1)
			hi := 1.0 - float64(minB)/float64(total-1)
			next = min(hi, max(lo, next))
		} else {
			next = min(0.9, max(0.1, next))
		}
		if p.Ratio <= 0 {
			setRatio(next)
		}
		if p.OnRatioChange != nil {
			p.OnRatioChange(next)
		}
	}

	total := boxRect.W
	if p.Vertical {
		total = boxRect.H
	}
	firstCells := 0
	if total > 3 {
		firstCells = max(minA, min(total-1-minB, int(math.Round(ratio*float64(total-1)))))
	}

	handleFG := th.Border.BlendOver(th.BG)
	if focus.Focused {
		handleFG = th.Primary
	}

	var firstBox, dividerBox, secondBox Node
	if p.Vertical {
		firstStyle := NewStyle().WPct(100).Clip()
		if firstCells > 0 {
			firstStyle = firstStyle.H(firstCells).Fixed()
		} else {
			firstStyle = firstStyle.Grow(ratio)
		}
		firstBox = Box(Props{Style: firstStyle}, p.First)
		glyph := strings.Repeat("─", max(3, boxRect.W))
		dividerBox = Box(Props{
			ID:        focus.ID,
			Focusable: true,
			Style:     NewStyle().WPct(100).H(1).Fixed().CursorShape(MouseShapeResizeNS),
			OnKeyDown: func(ev *KeyEvent) {
				switch ev.Key {
				case KeyUp:
					ev.StopPropagation()
					ev.PreventDefault()
					setClamped(ratio - 0.05)
				case KeyDown:
					ev.StopPropagation()
					ev.PreventDefault()
					setClamped(ratio + 0.05)
				}
			},
		}, Text(glyph, NewStyle().FGColor(handleFG).NoWrapText()))
		secondBox = Box(Props{Style: NewStyle().WPct(100).Grow(1).Clip()}, p.Second)
	} else {
		firstStyle := NewStyle().HPct(100).Clip()
		if firstCells > 0 {
			firstStyle = firstStyle.W(firstCells).Fixed()
		} else {
			firstStyle = firstStyle.Grow(ratio)
		}
		firstBox = Box(Props{Style: firstStyle}, p.First)
		rows := max(1, boxRect.H)
		colGlyphs := make([]Node, rows)
		for i := range rows {
			ch := "│"
			if i == rows/2 {
				ch = "┃"
			}
			colGlyphs[i] = Text(ch, NewStyle().FGColor(handleFG).NoWrapText()).Key(fmt.Sprintf("sp-%d", i))
		}
		dividerBox = Col(Props{
			ID:        focus.ID,
			Focusable: true,
			Style:     NewStyle().W(1).HPct(100).Fixed().CursorShape(MouseShapeResizeEW),
			OnKeyDown: func(ev *KeyEvent) {
				switch ev.Key {
				case KeyLeft:
					ev.StopPropagation()
					ev.PreventDefault()
					setClamped(ratio - 0.05)
				case KeyRight:
					ev.StopPropagation()
					ev.PreventDefault()
					setClamped(ratio + 0.05)
				}
			},
		}, colGlyphs...)
		secondBox = Box(Props{Style: NewStyle().HPct(100).Grow(1).Clip()}, p.Second)
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	if st.Height.IsAuto() {
		st.Height = Pct(100)
	}
	if p.Vertical {
		st.FlexDirection = FlexColumn
	} else {
		st.FlexDirection = FlexRow
	}

	return Box(Props{
		Ref:   measureRef,
		Style: st,
		OnMouseMove: func(ev *MouseEvent) {
			if ev.Action != MouseDrag {
				return
			}
			if p.Vertical && boxRect.H > 2 {
				setClamped(float64(ev.Y-boxRect.Y) / float64(boxRect.H-1))
			} else if !p.Vertical && boxRect.W > 2 {
				setClamped(float64(ev.X-boxRect.X) / float64(boxRect.W-1))
			}
		},
	}, firstBox, dividerBox, secondBox)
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
	Items       []TabItem
	ActiveID    string
	DefaultID   string
	KeepMounted bool // Preserve inactive tab subtrees using React 19 <Activity>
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
	activeState, setActiveState := UseState(c, initID)
	prevProp := UseRef(c, p.ActiveID)
	if p.ActiveID != prevProp.Current {
		prevProp.Current = p.ActiveID
		if p.ActiveID != "" {
			activeState = p.ActiveID
			setActiveState(p.ActiveID)
		}
	} else if p.ActiveID != "" && p.OnChange != nil {
		activeState = p.ActiveID
	}

	selectTab := func(id string) {
		setActiveState(id)
		if p.OnChange != nil {
			p.OnChange(id)
		}
	}

	triggers := make([]Node, 0, len(p.Items))
	var activeContent Node
	var activityPanels []Node

	for i, it := range p.Items {
		item := it
		isActive := item.ID == activeState
		lbl := item.Label
		if item.Badge != "" {
			lbl = lbl + " (" + item.Badge + ")"
		}
		btnProps := ButtonProps{
			ID:       suffixID(p.ID, "tab-"+item.ID),
			Label:    lbl,
			Icon:     item.Icon,
			Toggle:   true,
			Checked:  isActive,
			Disabled: item.Disabled,
			Rounded:  p.Rounded,
			Role:     p.Role,
			Compact:  false,
			OnClick: func() {
				if !item.Disabled {
					selectTab(item.ID)
				}
			},
		}
		if isActive {
			btnProps.Elevation = -2
		} else {
			btnProps.Text = true
			btnProps.Style = NewStyle().H(3).PadXY(2, 0)
		}
		triggers = append(triggers, Button(btnProps).Key("trig-"+item.ID))

		if p.KeepMounted {
			activityPanels = append(activityPanels, Activity(isActive,
				Box(Props{Style: NewStyle().WPct(100).Grow(1)}, item.Content),
			).Key(fmt.Sprintf("panel-%d-%s", i, item.ID)))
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

// Tabs renders a Neo morphonic tab strip with active carved tab well and optional React 19 <Activity> persistence.
func Tabs(props TabsProps) *Element {
	return tabsComp(props)
}

// VirtualListProps configures a high-performance windowed [VirtualList].
type VirtualListProps[T any] struct {
	Items      []T
	ItemHeight int // Fixed item height in rows (default 1)
	Selected   int
	RenderItem func(item T, index int, selected, focused bool) Node
	ID         string
	AutoFocus  bool
	Style      Style
	OnSelect   func(index int, item T)
	OnActivate func(index int, item T)
}

// VirtualList renders only visible items inside a viewport, scaling to 100,000+ entries in O(visible) time.
func VirtualList[T any](props VirtualListProps[T]) *Element {
	return genericComponent("VirtualList", props, func(c *Ctx, p VirtualListProps[T]) Node {
		th := UseTheme(c)
		focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})
		measureRef, vpRect := UseMeasure(c)

		itemH := max(1, p.ItemHeight)
		sel, setSel := UseState(c, max(0, p.Selected))
		prevSel := UseRef(c, p.Selected)
		if p.Selected != prevSel.Current {
			prevSel.Current = p.Selected
			sel = p.Selected
			setSel(p.Selected)
		} else if p.OnSelect != nil && p.Selected >= 0 {
			sel = p.Selected
		}
		if len(p.Items) > 0 {
			sel = max(0, min(len(p.Items)-1, sel))
		} else {
			sel = 0
		}

		visCount := max(1, vpRect.H/itemH)
		if vpRect.H <= 0 {
			visCount = 12
		}
		topIdx, setTopIdx := UseState(c, 0)
		if sel < topIdx {
			topIdx = sel
			setTopIdx(topIdx)
		} else if sel >= topIdx+visCount {
			topIdx = sel - visCount + 1
			setTopIdx(topIdx)
		}
		maxTop := max(0, len(p.Items)-visCount)
		topIdx = max(0, min(maxTop, topIdx))

		moveTo := func(idx int) {
			if len(p.Items) == 0 {
				return
			}
			idx = max(0, min(len(p.Items)-1, idx))
			setSel(idx)
			if p.OnSelect != nil {
				p.OnSelect(idx, p.Items[idx])
			}
		}

		endIdx := min(len(p.Items), topIdx+visCount)
		rows := make([]Node, 0, endIdx-topIdx)
		for i := topIdx; i < endIdx; i++ {
			idx := i
			it := p.Items[idx]
			isSel := idx == sel
			var child Node
			if p.RenderItem != nil {
				child = p.RenderItem(it, idx, isSel, focus.Focused)
			} else {
				fg := th.FG
				bg := NoColor
				var attrs TextAttr
				if isSel {
					fg = th.Primary
					bg = th.BGInset
					attrs |= AttrBold
				}
				child = Text(fmt.Sprintf("%v", it), Style{FG: fg, BG: bg, Attrs: attrs, TextWrap: WrapTruncate})
			}
			rows = append(rows, Box(Props{
				Style: NewStyle().WPct(100).H(itemH).Fixed().Clip(),
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					focus.Focus()
					moveTo(idx)
					if p.OnActivate != nil {
						p.OnActivate(idx, it)
					}
				},
			}, child).Key(fmt.Sprintf("vl-%d", idx)))
		}

		var bar Node
		if len(p.Items) > visCount && vpRect.H > 0 {
			bh := vpRect.H
			thumbH := max(1, int(math.Round(float64(bh)*float64(visCount)/float64(len(p.Items)))))
			thumbTop := 0
			if maxTop > 0 {
				thumbTop = min(bh-thumbH, int(math.Round(float64(topIdx)/float64(maxTop)*float64(bh-thumbH))))
			}
			trackFG := Mix(th.BG, th.Border.BlendOver(th.BG), 0.55)
			thumbFG := Mix(th.BG, th.Primary, 0.70)
			cells := make([]Node, bh)
			for i := range bh {
				ch, fg := "│", trackFG
				if i >= thumbTop && i < thumbTop+thumbH {
					ch, fg = "┃", thumbFG
				}
				cells[i] = Text(ch, NewStyle().FGColor(fg).NoWrapText()).Key(fmt.Sprintf("vlsb-%d", i))
			}
			bar = Col(Props{Style: NewStyle().W(1).HPct(100).Fixed()}, cells...)
		}

		st := p.Style
		if st.Width.IsAuto() {
			st.Width = Pct(100)
		}
		if st.Height.IsAuto() {
			st.Height = Pct(100)
		}
		st.FlexDirection = FlexRow

		return Row(Props{
			ID:        focus.ID,
			Ref:       measureRef,
			Focusable: true,
			AutoFocus: p.AutoFocus,
			Style:     st,
			OnWheel: func(ev *MouseEvent) {
				ev.StopPropagation()
				ev.PreventDefault()
				delta := 3
				if ev.Action == MouseWheelUp {
					delta = -3
				}
				setTopIdx(max(0, min(maxTop, topIdx+delta)))
			},
			OnKeyDown: func(ev *KeyEvent) {
				switch {
				case ev.Key == KeyUp || ev.Matches("k"):
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel - 1)
				case ev.Key == KeyDown || ev.Matches("j"):
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel + 1)
				case ev.Key == KeyPageUp:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel - visCount)
				case ev.Key == KeyPageDown:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel + visCount)
				case ev.Key == KeyHome:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(0)
				case ev.Key == KeyEnd:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(len(p.Items) - 1)
				case ev.Key == KeyEnter:
					if len(p.Items) > 0 && p.OnActivate != nil {
						ev.StopPropagation()
						ev.PreventDefault()
						p.OnActivate(sel, p.Items[sel])
					}
				}
			},
		},
			Col(Props{Style: NewStyle().Grow(1).HPct(100).Clip()}, rows...),
			bar,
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
	Selected   int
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

		sel, setSel := UseState(c, max(0, p.Selected))
		prevSel := UseRef(c, p.Selected)
		if p.Selected != prevSel.Current {
			prevSel.Current = p.Selected
			sel = p.Selected
			setSel(p.Selected)
		} else if p.OnSelect != nil && p.Selected >= 0 {
			sel = p.Selected
		}

		ordered := UseMemo(c, func() []T {
			if sortCol < 0 || sortCol >= len(p.Columns) || p.Columns[sortCol].Compare == nil {
				return p.Rows
			}
			cp := slices.Clone(p.Rows)
			cmpFn := p.Columns[sortCol].Compare
			slices.SortStableFunc(cp, func(a, b T) int {
				r := cmpFn(a, b)
				if sortDesc {
					return -r
				}
				return r
			})
			return cp
		}, p.Rows, sortCol, sortDesc)

		if len(ordered) > 0 {
			sel = max(0, min(len(ordered)-1, sel))
		} else {
			sel = 0
		}

		visRows := max(1, bodyRect.H)
		if bodyRect.H <= 0 {
			visRows = 10
		}
		topRow, setTopRow := UseState(c, 0)
		if sel < topRow {
			topRow = sel
			setTopRow(topRow)
		} else if sel >= topRow+visRows {
			topRow = sel - visRows + 1
			setTopRow(topRow)
		}
		maxTop := max(0, len(ordered)-visRows)
		topRow = max(0, min(maxTop, topRow))

		moveTo := func(idx int) {
			if len(ordered) == 0 {
				return
			}
			idx = max(0, min(len(ordered)-1, idx))
			setSel(idx)
			if p.OnSelect != nil {
				p.OnSelect(idx, ordered[idx])
			}
		}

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
		for ci, col := range p.Columns {
			cIdx := ci
			column := col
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
			}, Text(title, NewStyle().FGColor(th.FGSecondary).Bold().AlignText(column.Align).Truncate())).Key(fmt.Sprintf("th-%d", cIdx)))
		}

		header := Row(Props{
			Style: NewStyle().WPct(100).H(1).PadXY(1, 0).GapAll(2).Fixed(),
		}, headerCells...)

		endRow := min(len(ordered), topRow+visRows)
		bodyNodes := make([]Node, 0, endRow-topRow)
		for ri := topRow; ri < endRow; ri++ {
			rIdx := ri
			rowVal := ordered[rIdx]
			isSel := rIdx == sel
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
				cells = append(cells, Box(Props{Style: colStyle(col).BGColor(rowBG)}, content).Key(fmt.Sprintf("td-%d", ci)))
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
				OnClick: func(ev *MouseEvent) {
					ev.StopPropagation()
					focus.Focus()
					moveTo(rIdx)
					if p.OnActivate != nil {
						p.OnActivate(rIdx, rowVal)
					}
				},
			}, cells...).Key(fmt.Sprintf("tr-%d", rIdx)))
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
			OnKeyDown: func(ev *KeyEvent) {
				switch {
				case ev.Key == KeyUp || ev.Matches("k"):
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel - 1)
				case ev.Key == KeyDown || ev.Matches("j"):
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel + 1)
				case ev.Key == KeyPageUp:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel - visRows)
				case ev.Key == KeyPageDown:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(sel + visRows)
				case ev.Key == KeyHome:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(0)
				case ev.Key == KeyEnd:
					ev.StopPropagation()
					ev.PreventDefault()
					moveTo(len(ordered) - 1)
				case ev.Key == KeyEnter:
					if len(ordered) > 0 && p.OnActivate != nil {
						ev.StopPropagation()
						ev.PreventDefault()
						p.OnActivate(sel, ordered[sel])
					}
				}
			},
		},
			header,
			Divider(DividerProps{Elevation: -2}),
			Col(Props{
				Ref:   measureRef,
				Style: NewStyle().WPct(100).Grow(1).Clip(),
				OnWheel: func(ev *MouseEvent) {
					ev.StopPropagation()
					ev.PreventDefault()
					delta := 3
					if ev.Action == MouseWheelUp {
						delta = -3
					}
					setTopRow(max(0, min(maxTop, topRow+delta)))
				},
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
	Roots      []TreeNode
	SelectedID string
	ID         string
	AutoFocus  bool
	Style      Style
	OnSelect   func(TreeNode)
	OnActivate func(TreeNode)
}

type flatTreeRow struct {
	node        TreeNode
	depth       int
	hasChildren bool
	expanded    bool
}

var treeComp = Component(func(c *Ctx, p TreeProps) Node {
	th := UseTheme(c)
	focus := UseFocus(c, FocusOpts{ID: p.ID, AutoFocus: p.AutoFocus})

	expMap, setExpMap := UseUpdater(c, func() map[string]bool {
		m := make(map[string]bool)
		var seed func(nodes []TreeNode)
		seed = func(nodes []TreeNode) {
			for _, n := range nodes {
				if n.Expanded {
					m[n.ID] = true
				}
				seed(n.Children)
			}
		}
		seed(p.Roots)
		return m
	}())

	var flat []flatTreeRow
	var walk func(nodes []TreeNode, depth int)
	walk = func(nodes []TreeNode, depth int) {
		for _, n := range nodes {
			hasCh := len(n.Children) > 0
			isExp := expMap[n.ID]
			flat = append(flat, flatTreeRow{node: n, depth: depth, hasChildren: hasCh, expanded: isExp})
			if hasCh && isExp {
				walk(n.Children, depth+1)
			}
		}
	}
	walk(p.Roots, 0)

	initSel := p.SelectedID
	if initSel == "" && len(flat) > 0 {
		initSel = flat[0].node.ID
	}
	selID, setSelID := UseState(c, initSel)
	if p.SelectedID != "" && p.OnSelect != nil {
		selID = p.SelectedID
	}

	curIdx := 0
	for i, r := range flat {
		if r.node.ID == selID {
			curIdx = i
			break
		}
	}

	selectRow := func(idx int) {
		if idx < 0 || idx >= len(flat) {
			return
		}
		n := flat[idx].node
		setSelID(n.ID)
		if p.OnSelect != nil {
			p.OnSelect(n)
		}
	}

	toggleExpand := func(id string, force *bool) {
		setExpMap(func(prev map[string]bool) map[string]bool {
			cp := make(map[string]bool, len(prev)+1)
			for k, v := range prev {
				cp[k] = v
			}
			if force != nil {
				cp[id] = *force
			} else {
				cp[id] = !cp[id]
			}
			return cp
		})
	}

	rows := make([]Node, 0, len(flat))
	for i, r := range flat {
		idx := i
		row := r
		isSel := row.node.ID == selID
		indent := strings.Repeat("  ", row.depth)
		caret := "  "
		if row.hasChildren {
			if row.expanded {
				caret = "▾ "
			} else {
				caret = "▸ "
			}
		}
		icon := ""
		if row.node.Icon != "" {
			icon = row.node.Icon + " "
		}
		fg := th.FG
		bg := NoColor
		var attrs TextAttr
		if isSel {
			bg = th.BGInset
			if focus.Focused {
				fg = th.Primary
				attrs |= AttrBold
			}
		}
		rows = append(rows, Box(Props{
			Style: Style{Width: Pct(100), Height: Cells(1), Padding: PadXY(1, 0), BG: bg, NoShrink: true},
			OnClick: func(ev *MouseEvent) {
				ev.StopPropagation()
				focus.Focus()
				selectRow(idx)
				if row.hasChildren {
					toggleExpand(row.node.ID, nil)
				} else if p.OnActivate != nil {
					p.OnActivate(row.node)
				}
			},
		}, Text(indent+caret+icon+row.node.Label, Style{FG: fg, BG: bg, Attrs: attrs, TextWrap: WrapTruncate})).Key("tree-"+row.node.ID))
	}

	st := p.Style
	if st.Width.IsAuto() {
		st.Width = Pct(100)
	}
	st.FlexDirection = FlexColumn

	return Col(Props{
		ID:        focus.ID,
		Focusable: true,
		AutoFocus: p.AutoFocus,
		Style:     st,
		OnKeyDown: func(ev *KeyEvent) {
			if len(flat) == 0 {
				return
			}
			switch {
			case ev.Key == KeyUp || ev.Matches("k"):
				ev.StopPropagation()
				ev.PreventDefault()
				selectRow(max(0, curIdx-1))
			case ev.Key == KeyDown || ev.Matches("j"):
				ev.StopPropagation()
				ev.PreventDefault()
				selectRow(min(len(flat)-1, curIdx+1))
			case ev.Key == KeyRight:
				ev.StopPropagation()
				ev.PreventDefault()
				cur := flat[curIdx]
				if cur.hasChildren && !cur.expanded {
					t := true
					toggleExpand(cur.node.ID, &t)
				} else if cur.hasChildren && curIdx+1 < len(flat) {
					selectRow(curIdx + 1)
				}
			case ev.Key == KeyLeft:
				ev.StopPropagation()
				ev.PreventDefault()
				cur := flat[curIdx]
				if cur.hasChildren && cur.expanded {
					f := false
					toggleExpand(cur.node.ID, &f)
				} else if cur.depth > 0 {
					for j := curIdx - 1; j >= 0; j-- {
						if flat[j].depth < cur.depth {
							selectRow(j)
							break
						}
					}
				}
			case ev.Key == KeyEnter || ev.Key == KeySpace:
				ev.StopPropagation()
				ev.PreventDefault()
				cur := flat[curIdx]
				if cur.hasChildren {
					toggleExpand(cur.node.ID, nil)
				}
				if p.OnActivate != nil {
					p.OnActivate(cur.node)
				}
			}
		},
	}, rows...)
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
	openMap, setOpenMap := UseUpdater(c, func() map[string]bool {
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
	}())

	sections := make([]Node, 0, len(p.Items))
	for _, it := range p.Items {
		item := it
		isOpen := openMap[item.ID]
		caret := "▸"
		if isOpen {
			caret = "▾"
		}
		hdr := Button(ButtonProps{
			ID:      suffixID(p.ID, "acc-"+item.ID),
			Icon:    caret,
			Label:   item.Title,
			Text:    true,
			Compact: true,
			Style:   NewStyle().WPct(100).Justify(JustifyStart),
			OnClick: func() {
				setOpenMap(func(prev map[string]bool) map[string]bool {
					next := make(map[string]bool)
					if p.Multiple {
						for k, v := range prev {
							next[k] = v
						}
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
