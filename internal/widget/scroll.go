package widget

import (
	"cmp"
	"math"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

const (
	// columnStep is the default horizontal scroll step in cells for arrow keys and wheel events.
	columnStep = 4

	// atEnd is a sentinel scroll offset clamped by layout to the bottom of the
	// content, keeping FollowEnd pinned as new content is appended.
	atEnd = 1 << 30
)

// ScrollOptions configures [UseScroller].
type ScrollOptions struct {
	Tag       string // Host element tag name.
	FollowEnd bool   // Keep scrolled to the bottom as content grows until the user scrolls up.
	HideBar   bool   // Omit the vertical scrollbar.
	Step      int    // Horizontal scroll step in cells; 0 defaults to 4.
	KeepKeys  bool   // Let the component handle key events directly (via [Scroller.Key]).
	UnderBar  bool   // Skip right padding when the component reserves space under the scrollbar itself.
	NoFocus   bool   // Prevent the scroll container from taking keyboard focus.
}

// Scroller holds the per-render state for a scrollable host element.
//
// It renders a single host element with [style.OverflowScroll] so the runtime
// handles wheel scrolling and scroll-into-view, while Scroller adds keyboard
// scrolling, an interactive scrollbar, and FollowEnd tracking.
type Scroller struct {
	Ref *state.RefObject[*element.Host] // Points to the mounted scroll container.

	props   Props
	options ScrollOptions
	set     func(a *dom.Attrs)
	bar     element.Node
}

// follow tracks whether FollowEnd is active and the target offset when detaching.
type follow struct {
	on    bool
	leave *style.Point
}

// sight tracks the caller-owned scroll offset to detect external scroll changes.
type sight struct {
	seen style.Point // Offset observed during the previous render.
	told style.Point // Last offset written back by the scroller.
}

// UseScroller initializes a [Scroller] for props p, honoring p.Scroll if set.
// When o.FollowEnd is true, external writes to p.Scroll detach from the bottom;
// scrolling back to the bottom re-engages FollowEnd.
func UseScroller(c *state.Ctx, p Props, o ScrollOptions) Scroller {
	ref := state.UseRef[*element.Host](c, nil)
	owned := p.Scroll != nil
	offset := state.UseBinding(c, p.Scroll)
	following, setFollowing := state.UseState(c, follow{on: o.FollowEnd})
	known := state.UseRef(c, sight{})
	urgently := Urgently(c)

	at := offset.Get()
	moved := owned && at != known.Current.seen && at != known.Current.told
	on := o.FollowEnd && following.on && !moved
	state.UseLayoutEffect(c, func() state.Cleanup {
		if known.Current.seen = at; moved {
			known.Current.told = at
			setFollowing(follow{})
		}
		return nil
	}, state.On(at))
	state.UseLayoutEffect(c, func() state.Cleanup {
		if following.leave != nil && !owned {
			ref.Current.ScrollTo(*following.leave)
		}
		return nil
	}, state.On(following))
	put := func(to style.Point) {
		known.Current.told = to
		offset.Set(to)
	}

	s := Scroller{Ref: ref, options: o}
	s.set = func(a *dom.Attrs) {
		switch {
		case on:
			a.Scroll = &style.Point{X: at.X, Y: atEnd}
		case owned:
			a.Scroll = &at
		}
		a.OnScroll = func(to style.Point) {
			end := to.Y >= ref.Current.Layout().ScrollMax.Y
			if !owned && !on && !(o.FollowEnd && end) {
				return // Uncontrolled scroll with no FollowEnd transition needs no re-render.
			}
			urgently(func() {
				put(to)
				if o.FollowEnd && end != on {
					next := follow{on: end}
					if !end {
						next.leave = &to
					}
					setFollowing(next)
				}
			})
		}
	}

	s.props = p
	s.props.Ref = state.JoinRefs[*element.Host](p.Ref, ref)
	s.props.Scroll = nil
	s.props.Overflow = style.OverflowScroll
	s.props.Focusable = !o.NoFocus
	if o.FollowEnd {
		s.props.OnLayout = func(l element.Layout) {
			switch {
			case on && owned && l.Scroll != at:
				put(l.Scroll) // Sync the resolved bottom offset back to the bound Scroll prop.
			case !on && l.AtEnd() && !l.Bounds.Empty():
				setFollowing(follow{on: true}) // Re-engage FollowEnd when layout shrinkage reaches the bottom.
			}
			if p.OnLayout != nil {
				p.OnLayout(l)
			}
		}
	}
	if !o.HideBar {
		switch right := s.props.Padding.Right; {
		case o.UnderBar:
		case right == style.Zero:
			s.props.Padding.Right = 1
		default:
			s.props.Padding.Right = right + 1
		}
		s.bar = Render("Scrollbar", "", renderScrollbar, scrollbar{of: ref, tone: p.Tone})
	}
	if !o.KeepKeys {
		s.props.OnKeyDown = Then(p.OnKeyDown, func(ev *event.KeyEvent) { s.Key(ev) })
	}
	if o.Step > 0 && o.Step != columnStep {
		s.props.OnWheel = Then(p.OnWheel, s.wheel)
	}
	return s
}

// Element returns the scrollable host element containing children.
func (s *Scroller) Element(children ...element.Node) *element.Element {
	if s.bar == nil {
		return HostWith(s.options.Tag, s.props, s.set, children...)
	}
	// Place the scrollbar at index 0 so its fiber identity stays stable as children change.
	all := make([]element.Node, 0, len(children)+1)
	return HostWith(s.options.Tag, s.props, s.set, append(append(all, s.bar), children...)...)
}

// Key handles scroll navigation keys and reports whether the scroll offset changed.
// Unhandled keys or keys at the scroll boundary propagate to ancestors.
func (s *Scroller) Key(ev *event.KeyEvent) bool {
	return ScrollKey(s.Ref.Current, ev, s.options.Step)
}

// ScrollKey scrolls host on arrow, PageUp, PageDown, Home, and End keys using
// horizontal step size step (defaulting to 4 when <= 0). If the scroll position
// changes, it consumes ev via [Take] and returns true.
func ScrollKey(host *element.Host, ev *event.KeyEvent, step int) bool {
	l := host.Layout()
	by := style.Point{}
	step = cmp.Or(max(step, 0), columnStep)
	switch {
	case ev.Mod != 0:
	case ev.Key == event.KeyLeft:
		by.X = -step
	case ev.Key == event.KeyRight:
		by.X = step
	default:
		by.Y = NavKey(ev, l.ScrollMax.Y, l.Content.H, true)
	}
	return scrollBy(host, by, ev)
}

// wheel applies the custom horizontal step size to horizontal wheel events.
func (s *Scroller) wheel(ev *event.WheelEvent) {
	by := style.Point{X: s.options.Step, Y: ev.Delta.Y}
	switch {
	case ev.Delta.X == 0:
		return
	case ev.Delta.X < 0:
		by.X = -by.X
	}
	scrollBy(s.Ref.Current, by, ev)
}

// scrollBy clamps and applies delta by to host, consuming ev and returning true if the offset changed.
func scrollBy(host *element.Host, by style.Point, ev event.Event) bool {
	l := host.Layout()
	to := style.Point{
		X: min(max(l.Scroll.X+by.X, 0), l.ScrollMax.X),
		Y: min(max(l.Scroll.Y+by.Y, 0), l.ScrollMax.Y),
	}
	if to == l.Scroll {
		return false
	}
	host.ScrollTo(to)
	Take(ev)
	return true
}

// NavKey returns the signed row delta for navigation keys (arrows, PageUp,
// PageDown, Home, End) within a viewport of page out of total rows, or 0 if ev
// is not a navigation key. When letters is true, j and k move down and up.
// Modified keys (including Shift for selection) return 0.
func NavKey(ev *event.KeyEvent, total, page int, letters bool) int {
	switch {
	case ev.Mod != 0:
	case ev.Key == event.KeyUp || letters && ev.Matches("k"):
		return -1
	case ev.Key == event.KeyDown || letters && ev.Matches("j"):
		return 1
	case ev.Key == event.KeyPageUp:
		return -pageStep(page)
	case ev.Key == event.KeyPageDown:
		return pageStep(page)
	case ev.Key == event.KeyHome:
		return -max(1, total)
	case ev.Key == event.KeyEnd:
		return max(1, total)
	}
	return 0
}

// pageStep returns the page-scroll distance, keeping one overlap row for context.
func pageStep(page int) int { return max(1, page-1) }

// Reveal scrolls host vertically to show content rows [start, end), accounting
// for covered sticky header rows and padding by margin rows when space permits,
// and returns the new vertical offset. By default it scrolls the minimum distance
// needed; align forces alignment to Start, Center, or End. If the range exceeds
// the viewport height, its start is shown.
func Reveal(host *element.Host, start, end, covered, margin int, align style.Align) (offset int) {
	l := host.Layout()
	top, page := l.Scroll.Y, l.Content.H-covered
	if page <= 0 {
		return top
	}
	start, end = start-covered, end-covered // Shift into coordinates below the sticky header.
	margin = min(margin, max(page-(end-start), 0)/2)
	switch first, last := start-margin, end+margin-page; align {
	case style.Start:
		top = start
	case style.Center:
		top = start - (page-(end-start))/2
	case style.End:
		top = end - page
	default:
		top = max(min(top, first), min(last, first))
	}
	top = min(max(top, 0), l.ScrollMax.Y)
	host.ScrollTo(style.Point{X: l.Scroll.X, Y: top})
	return top
}

// Step returns the next enabled index when moving from at by delta within count
// items, scanning past disabled items (or reversing direction if none remain
// ahead). When wrap is true, stepping one item past either end wraps to the
// other end. Pass at == -1 for no current selection; disabled may be nil.
func Step(count, at, delta int, wrap bool, disabled func(i int) bool) int {
	if count == 0 || delta == 0 {
		return at
	}
	dir, end := 1, 0
	if delta < 0 {
		dir, end = -1, count-1
		if at < 0 {
			at = count
		}
	}
	to := min(max(at+delta, 0), count-1)
	if wrap && delta == dir && next(count, at+delta, dir, disabled) < 0 {
		to = end
	}
	if i := next(count, to, dir, disabled); i >= 0 {
		return i
	}
	if i := next(count, to, -dir, disabled); i >= 0 {
		return i
	}
	return min(at, count-1)
}

// next returns the first enabled index at or past start in direction dir, or -1.
func next(count, start, dir int, disabled func(i int) bool) int {
	for i := start; i >= 0 && i < count; i += dir {
		if disabled == nil || !disabled(i) {
			return i
		}
	}
	return -1
}

type scrollbar struct {
	of   *state.RefObject[*element.Host]
	tone style.Tone
}

// thumb represents the scrollbar indicator's starting cell and height.
type thumb struct{ start, size int }

// thumbOf computes the thumb position and size for a track of length cells, returning zero when non-scrollable.
func thumbOf(l *element.Layout, length int) thumb {
	page, most := l.Content.H, l.ScrollMax.Y
	if most <= 0 || page <= 0 || length < 2 {
		return thumb{}
	}
	size := min(max(int(math.Round(float64(length)*float64(page)/float64(page+most))), 1), length-1)
	return thumb{int(math.Round(float64(l.Scroll.Y) * float64(length-size) / float64(most))), size}
}

// scrollView holds the layout and hover/focus state subscribed to by a scrollbar.
type scrollView struct {
	scroll, most, page int
	used               bool // True when the scroll container is hovered or keyboard-focused.
}

func renderScrollbar(c *state.Ctx, p scrollbar) element.Node {
	th := UseTheme(c)
	bar := state.UseRef[*element.Host](c, nil)
	grab := state.UseRef(c, 0) // Pointer offset within the thumb during drag.
	hovered, setHovered := state.UseState(c, false)
	view := state.Use(c, state.Select(element.WatchLayout(p.of), func(l element.Layout) scrollView {
		return scrollView{scroll: l.Scroll.Y, most: l.ScrollMax.Y, page: l.Content.H}
	}))
	view.used = state.Use(c, state.Select(element.WatchState(p.of), func(s style.State) bool {
		return s&(style.Hovered|style.FocusVisible) != 0
	}))
	revision := UseRevision(c, state.On(view, hovered))

	seek := func(y int) {
		l := p.of.Current.Layout()
		length := bar.Current.Layout().Bounds.H
		t := thumbOf(&l, length)
		if t.size == 0 {
			return
		}
		travel := length - t.size
		start := min(max(y-grab.Current, 0), travel)
		p.of.Current.ScrollTo(style.Point{
			X: l.Scroll.X, Y: int(math.Round(float64(start) * float64(l.ScrollMax.Y) / float64(travel))),
		})
	}
	props := Props{
		Ref: bar,
		Style: style.Style{
			Position: style.PositionAbsolute, Top: style.Zero, Right: style.Zero, Bottom: style.Zero, Width: 1,
			ZIndex: 3, MouseShape: style.MouseShapeGrab, Ornament: style.On,
			When: style.When{style.Pressed: {MouseShape: style.MouseShapeGrabbing}},
		},
	}
	if view.most <= 0 {
		props.PointerEvents = style.PointerNone
	}
	props.OnMouseEnter = func(*event.MouseEvent) { setHovered(true) }
	props.OnMouseLeave = func(*event.MouseEvent) { setHovered(false) }
	props.OnClick = func(ev *event.MouseEvent) { ev.StopPropagation() }
	props.OnMouseDown = func(ev *event.MouseEvent) {
		if ev.Button != event.MouseLeft {
			return
		}
		Take(ev)
		l := p.of.Current.Layout()
		t := thumbOf(&l, bar.Current.Layout().Bounds.H)
		if grab.Current = ev.Local.Y - t.start; grab.Current < 0 || grab.Current >= t.size {
			grab.Current = t.size / 2
			seek(ev.Local.Y)
		}
	}
	props.OnMouseMove = func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			ev.StopPropagation()
			seek(ev.Local.Y)
		}
	}
	return Drawing("Scrollbar", props, dom.Picture{Revision: revision, Cells: func(b *graphics.Buffer) {
		l := element.Layout{Scroll: style.Point{Y: view.scroll}, ScrollMax: style.Point{Y: view.most}}
		l.Content.H = view.page
		t := thumbOf(&l, b.H)
		if t.size == 0 {
			return
		}
		// Show the thumb only while the container or bar is active so idle
		// scrollbars are not mistaken for vertical dividers.
		if !view.used && !hovered {
			return
		}
		color := th.Scrollbar
		if hovered {
			color = th.FGSecondary
		}
		for y := t.start; y < min(t.start+t.size, b.H); y++ {
			b.Set(style.Point{Y: y}, graphics.Cell{Text: "▐", Width: 1, Ink: style.Ink{FG: color}})
		}
	}})
}

// ScrollViewProps holds the props for component.ScrollView.
type ScrollViewProps struct {
	Props
	FollowEnd      bool
	HideScrollbar  bool
	HorizontalStep int
}

// ScrollView implements component.ScrollView.
func ScrollView(p ScrollViewProps, children ...element.Node) *element.Element {
	return Render("ScrollView", p.Key, renderScrollView, p, children...)
}

func renderScrollView(c *state.Ctx, p ScrollViewProps) element.Node {
	if Fills(&p.Style) {
		p.FlexGrow = 1
	}
	s := UseScroller(c, p.Props, ScrollOptions{
		Tag: "ScrollView", FollowEnd: p.FollowEnd, HideBar: p.HideScrollbar, Step: p.HorizontalStep,
	})
	return s.Element(element.Children(c)...)
}

// SuffixID returns base + "-" + part, or "" if base is empty.
func SuffixID(base, part string) string {
	if base == "" {
		return ""
	}
	return base + "-" + part
}
