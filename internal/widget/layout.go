package widget

import (
	"maps"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Box is component.Box.
func Box(p Props, children ...element.Node) *element.Element { return Host("Box", p, children...) }

// Row is component.Row.
func Row(p Props, children ...element.Node) *element.Element {
	if p.FlexDirection == style.DirectionAuto {
		p.FlexDirection = style.Row
	}
	return Host("Row", p, children...)
}

// Col is component.Col.
func Col(p Props, children ...element.Node) *element.Element {
	if p.FlexDirection == style.DirectionAuto {
		p.FlexDirection = style.Column
	}
	return Host("Col", p, children...)
}

// Grid is component.Grid.
func Grid(p Props, children ...element.Node) *element.Element {
	if p.Display == style.DisplayAuto {
		p.Display = style.DisplayGrid
	}
	return Host("Grid", p, children...)
}

// Spacer is component.Spacer.
func Spacer() *element.Element { return Host("Spacer", Props{Style: style.Style{FlexGrow: 1}}) }

// isVertical reports whether something with an orientation goes from the top down.
func isVertical(d style.Direction) bool { return d == style.Column || d == style.ColumnReverse }

// Divider is component.Divider.
func Divider(p Props) *element.Element {
	switch {
	case p.Label != "":
		return Render("Divider", p.Key, renderDivider, p)
	case isVertical(p.FlexDirection):
		return Host("Divider", p.Dress(rule(style.Left)).As("separator"))
	}
	return Host("Divider", p.Dress(rule(style.Top)).As("separator"))
}

// rule returns the style of a line. It is one side of a border, so it can have the frame and the colors of one.
func rule(side style.Side) style.Style {
	st := style.Style{
		Height: 1, AlignSelf: style.Stretch, FlexShrink: style.Off, Ornament: style.On,
		Border: style.Border{Frame: style.FrameSingle, Sides: side},
	}
	if side == style.Left {
		st.Width, st.Height = 1, style.Auto
	}
	return st
}

// renderDivider draws a line with its label in the middle: two lines with a text between them, in either direction.
func renderDivider(c *state.Ctx, p Props) element.Node {
	part, look := rule(style.Top), style.Style{FlexDirection: style.Row, Gap: 1}
	if isVertical(p.FlexDirection) {
		part, look = rule(style.Left), style.Style{FlexDirection: style.Column, AlignItems: style.Center}
		part.AlignSelf = style.Center // The label can be wider than the line.
	}
	part.FlexGrow, part.FlexBasis, part.FlexShrink = 1, style.Zero, style.On
	part.Border = Dress(part, style.Style{Border: p.Border}).Border
	p.Border = style.Border{}
	look.AlignSelf, look.FlexShrink = style.Stretch, style.Off
	line := func() element.Node { return Host("Line", Props{Style: part}) }
	return Host("Divider", p.Dress(look).As("separator"), line(), Line(p.Label, Quiet(UseTheme(c))), line())
}

// ResponsiveProps are the props of a component.Responsive.
type ResponsiveProps struct {
	Props
	Render func(size style.Size) element.Node
}

// Responsive is component.Responsive.
func Responsive(p ResponsiveProps) *element.Element {
	return Render("Responsive", p.Key, renderResponsive, p)
}

// measured is the size of an element, once it has one.
type measured struct {
	size  style.Size
	known bool
}

func renderResponsive(c *state.Ctx, p ResponsiveProps) element.Node {
	content, measure := state.UseState(c, measured{})
	if runtime.Of(c).Static() {
		// There is no second render to find out more.
		content = measured{style.Rect{Size: state.Use(c, app.Viewport)}.Inset(p.Padding).Size, true}
	}
	if Fills(&p.Style) {
		p.FlexGrow = 1
	}
	told := p.OnLayout
	p.OnLayout = func(l element.Layout) {
		if l.Bounds != (style.Rect{}) {
			measure(measured{l.Content.Size, true})
		}
		if told != nil {
			told(l)
		}
	}
	var shown element.Node
	if content.known && p.Render != nil {
		shown = p.Render(content.size)
	}
	return Host("Responsive", p.Props, shown)
}

// dock has the ratios of the split panes inside of a [Dock]. A nil one is none.
type dock struct {
	ratios state.Binding[map[string]float64]
}

var dockContext = state.NewContext[*dock](nil)

// DockProps are the props of a component.Dock.
type DockProps struct {
	Props
	Ratios state.Prop[map[string]float64]
}

// Dock is component.Dock.
func Dock(p DockProps, children ...element.Node) *element.Element {
	return Render("Dock", p.Key, renderDock, p, children...)
}

func renderDock(c *state.Ctx, p DockProps) element.Node {
	ratios := state.UseBinding(c, p.Ratios)
	if Fills(&p.Style) {
		p.FlexGrow = 1
	}
	return element.Provide(dockContext, &dock{ratios}, Host("Dock", p.Props, element.Children(c)...))
}

// get returns the ratio of the split pane with an ID, if there is one.
func (d *dock) get(id string) (ratio float64, ok bool) {
	if d == nil || id == "" {
		return 0, false
	}
	ratio, ok = d.ratios.Get()[id]
	return ratio, ok
}

func (d *dock) set(id string, ratio float64) {
	if d == nil || id == "" {
		return
	}
	d.ratios.Update(func(prev map[string]float64) map[string]float64 {
		next := make(map[string]float64, len(prev)+1)
		maps.Copy(next, prev)
		next[id] = ratio
		return next
	})
}

// SplitPaneProps are the props of a component.SplitPane.
type SplitPaneProps struct {
	Props
	Ratio     state.Prop[float64]
	MinFirst  int
	MinSecond int

	without [2]bool // The panes that are nothing.
}

const (
	leastPane  = 2  // Cells that a pane has if nothing is said about it.
	paneSteps  = 20 // Parts of the space that an arrow key moves the line by.
	paneShares = 1000
)

// SplitPane is component.SplitPane.
func SplitPane(p SplitPaneProps, first, second element.Node) *element.Element {
	p.without = [2]bool{IsNothing(first), IsNothing(second)}
	return Render("SplitPane", p.Key, renderSplitPane, p, element.Fragment(first), element.Fragment(second))
}

func renderSplitPane(c *state.Ctx, p SplitPaneProps) element.Node {
	th := UseTheme(c)
	ref := state.UseRef[*element.Host](c, nil)
	handle := state.UseRef[*element.Host](c, nil)
	docked := state.Use(c, dockContext)
	own := p.Ratio
	if own == nil {
		own = state.Default(0.5)
	}
	ratio := state.UseBinding(c, own)
	at := ratio.Get()
	if !IsBound(own) {
		if saved, ok := docked.get(p.ID); ok {
			at = saved
		}
	}
	if !(at >= 0 && at <= 1) {
		at = min(max(at, 0), 1)
		if at != at {
			at = 0.5
		}
	}

	vertical := isVertical(p.FlexDirection)
	// A split pane that is plain has no line: the panes are set apart by what they are themselves, and by the cell
	// between them. The line is there while the user is at it.
	plain := p.Material == style.Plain
	// A line between panes that are beside each other has a cell of space on both of its sides, or what is in them
	// would be up against it. The panes have it, so the least that they are given is for what is in them.
	clear := 0
	if !vertical && !plain && p.without == [2]bool{} {
		clear = 1
	}
	leastFirst, leastSecond := max(p.MinFirst, leastPane)+clear, max(p.MinSecond, leastPane)+clear
	// place returns the cell that the line is in and how many there are for both panes.
	place := func() (line, total int) {
		in, l := ref.Current.Layout().Content, handle.Current.Layout().Bounds
		if vertical {
			return l.Y - in.Y, in.H - 1
		}
		return l.X - in.X, in.W - 1
	}
	move := func(line, total int) {
		if total < leastFirst+leastSecond {
			return
		}
		next := float64(min(max(line, leastFirst), total-leastSecond)) / float64(total)
		ratio.Set(next)
		docked.set(p.ID, next)
	}

	pane := func(share float64, least int, space style.Edges, content element.Node) element.Node {
		st := style.Style{
			FlexGrow: share * paneShares, FlexBasis: style.Zero, Overflow: style.OverflowHidden,
			MinWidth: style.Cells(least), MinHeight: style.Zero, Padding: space,
			When: style.When{style.MaxWidth(leastFirst + leastSecond): {MinWidth: style.Zero}},
		}
		if vertical {
			st.MinWidth, st.MinHeight = style.Zero, style.Cells(least)
			st.When = style.When{style.MaxHeight(leastFirst + leastSecond): {MinHeight: style.Zero}}
		}
		if p.without != [2]bool{} {
			st.MinWidth, st.MinHeight, st.When = style.Zero, style.Zero, nil // It is the only one, and has all the room.
		}
		return Host("Pane", Props{Style: st}, content)
	}
	children := element.Children(c)
	look := style.Style{FlexDirection: style.Row, Overflow: style.OverflowHidden}
	if vertical {
		look.FlexDirection = style.Column
	}
	if Fills(&p.Style) {
		look.FlexGrow = 1
	}
	outer := p.Dress(look)
	outer.ID = ""
	outer.Ref = state.JoinRefs[*element.Host](p.Ref, ref)
	// The line is what has the focus, so it is what goes by the name and in the order of Tab.
	outer.Focusable, outer.AutoFocus, outer.TabIndex, outer.Label = false, false, 0, ""

	held := state.Use(c, state.Select(element.WatchState(handle), func(s style.State) bool {
		return s&(style.Hovered|style.Pressed|style.FocusVisible) != 0
	}))
	revision := UseRevision(c, state.On(vertical, plain, held))
	line := Props{
		ID: p.ID, Ref: handle, Label: p.Label, Role: "separator", Focusable: true, AutoFocus: p.AutoFocus,
		TabIndex: p.TabIndex, Style: splitLine(th, vertical, Accent(th, p.Tone, style.Primary)),
	}
	line.OnMouseDown = func(ev *event.MouseEvent) { ev.StopPropagation() }
	line.OnMouseMove = func(ev *event.MouseEvent) {
		if ev.Button != event.MouseLeft {
			return
		}
		ev.StopPropagation()
		in := ref.Current.Layout().Content
		_, total := place()
		if vertical {
			move(ev.Y-in.Y, total)
		} else {
			move(ev.X-in.X, total)
		}
	}
	line.OnKeyDown = func(ev *event.KeyEvent) {
		back, on := event.KeyLeft, event.KeyRight
		if vertical {
			back, on = event.KeyUp, event.KeyDown
		}
		by := 0
		switch {
		case ev.Mod != 0:
		case ev.Key == back:
			by = -1
		case ev.Key == on:
			by = 1
		}
		if by != 0 {
			Take(ev)
			cell, total := place()
			move(cell+by*max(1, total/paneSteps), total)
		}
	}
	// A pane that is nothing leaves the room to the other one. That one stays where it is among the children, so it
	// keeps its state while the pane beside it comes and goes.
	var first, divider, second element.Node
	if !p.without[0] {
		first = pane(at, leastFirst, style.Edges{Right: style.Cells(clear)}, children[0])
	}
	if !p.without[1] {
		second = pane(1-at, leastSecond, style.Edges{Left: style.Cells(clear)}, children[1])
	}
	if p.without == [2]bool{} {
		divider = Drawing("Divider", line, splitPicture(vertical, plain && !held, revision))
	}
	return Host("SplitPane", outer, first, divider, second)
}

// splitLine returns the style of the line between two panes, whose color is that of its state.
func splitLine(th *style.Theme, vertical bool, accent style.Color) style.Style {
	st := style.Style{
		Width: 1, AlignSelf: style.Stretch, FlexShrink: style.Off, MouseShape: style.MouseShapeResizeEW,
		Ink: style.Ink{FG: th.Border}, Ornament: style.On,
		When: style.When{
			style.Hovered: {Ink: style.Ink{FG: accent}}, style.FocusVisible: {Ink: style.Ink{FG: accent}},
			style.Pressed: {Ink: style.Ink{FG: accent}},
		},
	}
	if vertical {
		st.Width, st.Height, st.MouseShape = style.Auto, 1, style.MouseShapeResizeNS
	}
	return st
}

// splitPicture draws the line between two panes: a thin one, as between the parts of a page. With hidden there is
// none.
func splitPicture(vertical, hidden bool, revision uint64) dom.Picture {
	line := "│"
	if vertical {
		line = "─"
	}
	return dom.Picture{Revision: revision, Cells: func(b *graphics.Buffer) {
		if hidden {
			return
		}
		for i := range max(b.W, b.H) {
			at := style.Point{Y: i}
			if vertical {
				at = style.Point{X: i}
			}
			b.Set(at, graphics.Cell{Text: line, Width: 1})
		}
	}}
}
