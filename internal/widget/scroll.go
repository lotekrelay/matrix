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
	// columnStep is how many cells a key and a turn of the wheel scroll sideways.
	columnStep = 4

	// atEnd is an offset past the end of everything. An element that is to be there is at its end after every layout,
	// whatever has been added to it.
	atEnd = 1 << 30
)

// ScrollOptions is what there is to say about something that scrolls.
type ScrollOptions struct {
	Tag       string // Name of the component.
	FollowEnd bool   // Stays at the end while content is added, unless the user has scrolled up.
	HideBar   bool   // Leaves out the scrollbar.
	Step      int    // Cells to scroll sideways at a time; zero is 4.
	KeepKeys  bool   // Leaves the keys to the component, which can call Scroller.Key.
	UnderBar  bool   // Goes on below the scrollbar, and keeps its last cell clear for that by itself.
	NoFocus   bool   // Never takes the focus, as something around it or beside it has it.
}

// Scroller is an element that scrolls, in one render.
//
// It is a single element with an Overflow of [style.OverflowScroll], so that the runtime scrolls it with the wheel, and
// what is inside into view. Its own part is the keys, the scrollbar, and to follow the end.
type Scroller struct {
	Ref *state.RefObject[*element.Host] // Has the element while it is mounted.

	props   Props
	options ScrollOptions
	set     func(a *dom.Attrs)
	bar     element.Node
}

// follow is whether the end is followed, and where to go when that has ended.
type follow struct {
	on    bool
	leave *style.Point
}

// sight is what is known of the offset that a caller has.
type sight struct {
	seen style.Point // It was that in the last render.
	told style.Point // It was set to that last.
}

// UseScroller returns a scroller for an element with the props p. Their Scroll is used if there is one. While it
// follows the end, an offset that the caller sets takes it there. It follows again whenever it is at the end.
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
				return // The element has moved by itself, and nothing here depends on it.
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
				put(l.Scroll) // Whoever has the offset is told where the end is by now.
			case !on && l.AtEnd() && !l.Bounds.Empty():
				setFollowing(follow{on: true}) // It has come to the end without having been scrolled there.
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

// Element returns the element with children in it.
func (s *Scroller) Element(children ...element.Node) *element.Element {
	if s.bar == nil {
		return HostWith(s.options.Tag, s.props, s.set, children...)
	}
	// The scrollbar comes first, so that it keeps its place whatever children there are.
	all := make([]element.Node, 0, len(children)+1)
	return HostWith(s.options.Tag, s.props, s.set, append(append(all, s.bar), children...)...)
}

// Key scrolls by the keys that go through a view, and reports whether that moves anything. If not, the key is for what
// is around.
func (s *Scroller) Key(ev *event.KeyEvent) bool {
	return ScrollKey(s.Ref.Current, ev, s.options.Step)
}

// ScrollKey scrolls host by the keys that go through a view: the arrows, the page keys, Home and End. Sideways it goes
// by step cells at a time, or by 4 if that is zero. It reports whether that moves anything, and takes the key then.
// It is for an element that scrolls without being a [Scroller].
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

// wheel scrolls sideways by the step of the caller.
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

// scrollBy scrolls host by the given cells, as far as it goes. If that moves it, the event that asked for it is taken.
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

// NavKey returns by how many rows a key goes through a view of page out of total rows, or 0 for any other key. With
// letters that includes j and k, for a view in which nothing is typed. Keys with Shift are for what selects.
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

// pageStep returns how many rows a page key goes in a view of page rows. One stays in view for context.
func pageStep(page int) int { return max(1, page-1) }

// Reveal scrolls host so that the rows of its content from start up to end show, with margin more on both sides if
// there is room, and returns the offset that it goes to. Something that stays at the top covers that many rows there.
// It goes no further than it takes, unless align says where the rows are to be. If they do not fit, their start shows.
func Reveal(host *element.Host, start, end, covered, margin int, align style.Align) (offset int) {
	l := host.Layout()
	top, page := l.Scroll.Y, l.Content.H-covered
	if page <= 0 {
		return top
	}
	start, end = start-covered, end-covered // As offsets that have them right below what is covered.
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

// Step returns the item that moving a selection from at by delta leads to: the enabled one there or past it, or else
// the nearest before. With wrap, one step past the last enabled one goes on from the other end. An at of -1 is none,
// and disabled may be nil.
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

// next returns the first enabled item from start on in the direction dir, or -1.
func next(count, start, dir int, disabled func(i int) bool) int {
	for i := start; i >= 0 && i < count; i += dir {
		if disabled == nil || !disabled(i) {
			return i
		}
	}
	return -1
}

// scrollbar is the props of the bar at the right side of an element that scrolls.
type scrollbar struct {
	of   *state.RefObject[*element.Host]
	tone style.Tone
}

// thumb is the part of a scrollbar that stands for what is in view.
type thumb struct{ start, size int }

// thumbOf returns the thumb in a bar of length cells, which is empty if there is nothing to scroll.
func thumbOf(l *element.Layout, length int) thumb {
	page, most := l.Content.H, l.ScrollMax.Y
	if most <= 0 || page <= 0 || length < 2 {
		return thumb{}
	}
	size := min(max(int(math.Round(float64(length)*float64(page)/float64(page+most))), 1), length-1)
	return thumb{int(math.Round(float64(l.Scroll.Y) * float64(length-size) / float64(most))), size}
}

// scrollView is what a scrollbar has to know about what it belongs to.
type scrollView struct {
	scroll, most, page int
	used               bool // The mouse is over it, or it has the focus from the keyboard.
}

func renderScrollbar(c *state.Ctx, p scrollbar) element.Node {
	th := UseTheme(c)
	bar := state.UseRef[*element.Host](c, nil)
	grab := state.UseRef(c, 0) // The cell of the thumb that the mouse holds.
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
		// The thumb shows while the reader is at what scrolls, as that of a page does, and not all the time: a bar that
		// stays would be taken for something that parts two regions. It stands out under the mouse, which can take
		// hold of it.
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

// ScrollViewProps are the props of a component.ScrollView.
type ScrollViewProps struct {
	Props
	FollowEnd      bool
	HideScrollbar  bool
	HorizontalStep int
}

// ScrollView is component.ScrollView.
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

// SuffixID returns the ID of a part of a component with the ID base, which is none if that has none.
func SuffixID(base, part string) string {
	if base == "" {
		return ""
	}
	return base + "-" + part
}
