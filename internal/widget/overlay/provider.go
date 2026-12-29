package overlay

import (
	"cmp"
	"slices"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// toastsVisible is how many toasts show at a time if nothing is said about it.
const toastsVisible = 3

// ToastProviderProps are the props of a component.ToastProvider.
type ToastProviderProps struct {
	style.Style
	Side       style.Side
	MaxVisible int
	MaxHistory int
	Duration   time.Duration
	Render     func(toast Toast, dismiss func()) element.Node

	// Provide returns children with a component.ToastHandle for t around them.
	Provide func(t *Toaster, children ...element.Node) *element.Element
}

// toasterContext has what component.Toasts has, for components of this package.
var toasterContext = state.NewContext[*Toaster](nil)

// ToastProvider is component.ToastProvider.
//
// The time of all toasts stands still while the mouse is on one of them, and while the list of all is open. Those that
// there is no room for are counted beside the others.
func ToastProvider(p ToastProviderProps, children ...element.Node) *element.Element {
	return widget.Render("ToastProvider", "", renderToastProvider, p, children...)
}

func renderToastProvider(c *state.Ctx, p ToastProviderProps) element.Node {
	root := runtime.Of(c)
	l := limits{duration: p.Duration, history: cmp.Or(p.MaxHistory, historyKept)}
	t := state.UseMemo(c, func() *Toaster { return newToaster(root.Clock(), l) }, state.OnMount)
	state.UseInsertionEffect(c, func() state.Cleanup {
		t.limits.Store(&l)
		return nil
	}, state.On(l.duration, l.history))
	inside := append(slices.Clone(element.Children(c)),
		widget.Render("Toasts", "", renderToasts, stack{ToastProviderProps: p, toaster: t}).Key("matrix-toasts"),
		widget.Render("ToastCenter", "", renderToastCenter, center{toaster: t}).Key("matrix-toast-center"))
	return element.Provide(toasterContext, t, p.Provide(t, inside...))
}

// stack is the props of the toasts on the screen.
type stack struct {
	ToastProviderProps
	toaster *Toaster
}

// renderToasts shows the toasts while there are any, and has them go when their time is up.
func renderToasts(c *state.Ctx, p stack) element.Node {
	t := p.toaster
	s := state.Use(c, t.toasts)
	next, timed := s.next()
	state.UseEffect(c, func() state.Cleanup {
		if !timed || s.watch.held {
			return nil
		}
		return t.clock.AfterFunc(max(next-s.watch.read(t.clock.Now()), 0), func() { t.expire(next) })
	}, state.On(timed, next, s.watch.held))

	shown := slices.DeleteFunc(slices.Clone(s.entries), func(e entry) bool { return !e.Active })
	if len(shown) == 0 || s.open {
		return nil
	}
	slices.Reverse(shown)
	return widget.Render("ToastStack", "", renderToastStack, shownStack{stack: p, entries: shown})
}

// shownStack is the props of a stack with toasts in it.
type shownStack struct {
	stack
	entries []entry // The newest first.
}

func renderToastStack(c *state.Ctx, p shownStack) element.Node {
	th := widget.UseTheme(c)
	t := p.toaster
	ref := state.UseRef[*element.Host](c, nil)
	screen := state.Use(c, app.Viewport)
	heights, setHeights := state.UseReducer(c, measured.with, nil)

	// Toasts that come and go move the others under a mouse that rests, which its events would not tell.
	pointed := state.Use(c, state.Select(element.WatchState(ref), func(s style.State) bool {
		return s.Has(style.Hovered)
	}))
	state.UseLayoutEffect(c, func() state.Cleanup {
		t.point(pointed)
		return nil
	}, state.On(pointed))
	state.UseLayoutEffect(c, func() state.Cleanup { return func() { t.point(false) } }, state.OnMount)

	side := cmp.Or(p.Side, style.Bottom|style.Right)
	own := p.Style
	kept := style.Style{Padding: own.Margin}
	own.Margin = style.Edges{}
	room := style.Style{Padding: style.XY(2, 1)}
	if screen.W < 24 {
		room.Padding.Left, room.Padding.Right = style.Zero, style.Zero
	}
	if screen.H < 8 {
		room.Padding.Top, room.Padding.Bottom = style.Zero, style.Zero
	}
	room = style.Merge(room, kept)
	free := max(style.Rect{Size: screen}.Inset(room.Padding).H, 0)
	gap := 1
	if free < 10 {
		gap = 0
	}
	visible := min(len(p.entries), cmp.Or(max(p.MaxVisible, 0), toastsVisible))
	count := heights.fitting(p.entries[:visible], len(p.entries), free, gap)
	most := free
	if count < len(p.entries) {
		most = max(free-gap-1, 1)
	}

	items := make([]element.Node, 0, count+1)
	for _, e := range p.entries[:count] {
		items = append(items, widget.Host("Toast", widget.Props{
			Key:   e.key,
			Style: style.Style{FlexShrink: style.Off, MaxHeight: style.Cells(most), MaxWidth: style.Full},
			OnLayout: func(l element.Layout) {
				if l.Bounds.H > 0 {
					setHeights(height{e.push, l.Bounds.H})
				}
			},
		}, p.card(e, own)))
	}
	if more := len(p.entries) - count; more > 0 {
		items = append(items, p.rest(c, th, more))
	}
	// The newest is next to the side of the screen.
	if !side.Has(style.Top) {
		slices.Reverse(items)
	}

	place := func(before, after style.Side) style.Align {
		switch {
		case side.Has(before):
			return style.Start
		case side.Has(after):
			return style.End
		}
		return style.Center
	}
	room.JustifyContent, room.AlignItems = place(style.Top, style.Bottom), place(style.Left, style.Right)
	list := widget.Props{Ref: ref, Style: style.Style{
		Gap: style.Cells(gap), AlignItems: room.AlignItems, MaxWidth: style.Full, PointerEvents: style.PointerHit,
		FlexShrink: style.Off,
	}}
	// A click on a toast leaves the focus where it is, which the user has not come from for good.
	list.OnMouseDown = func(ev *event.MouseEvent) { ev.PreventDefault() }
	return layer{style: room, level: toastLevel, lets: true, onClose: func() {}}.element(
		widget.Host("Toasts", list, items...))
}

// card returns a toast as the caller wants to have it drawn.
func (p *shownStack) card(e entry, own style.Style) element.Node {
	dismiss := func() { p.toaster.Dismiss(e.ID) }
	if p.Render != nil {
		return widget.Host("Toast", widget.Props{Style: own}, p.Render(e.Toast, dismiss))
	}
	own.FlexShrink = style.On // The box around it may have less room than it asks for.
	own.MinHeight = cmp.Or(own.MinHeight, style.Zero)
	return ToastCard(ToastCardProps{
		Props: widget.Props{Style: own}, Toast: e.Toast, OnClose: dismiss,
		OnOpen: func() { p.toaster.show(true, e.ID) },
	})
}

// rest returns the line that says how many more toasts there are, which opens the list of all.
func (p *shownStack) rest(c *state.Ctx, th *style.Theme, count int) element.Node {
	words := widget.UseWords(c)
	props := widget.Props{Key: "matrix-more", Role: "button", Style: style.Style{
		Surface: style.Surface{Material: style.Panel, Elevation: 3}, Ink: widget.Quiet(th), Padding: style.XY(2, 0),
		MouseShape: style.MouseShapePointer, MaxWidth: style.Full, FlexShrink: style.Off,
	}}
	props.OnClick = func(*event.MouseEvent) { p.toaster.show(true, "") }
	label := words.MoreNotifications(count) + separator + words.ClickToView
	props.Label = label
	return widget.Host("More", props, widget.Line(label, style.Ink{}))
}

// measured is how high the toasts are, by the number of their push.
type measured map[uint64]int

// height is what one toast has been laid out to.
type height struct {
	push uint64
	rows int
}

// with returns m with the height of one more toast, without those that are long gone.
func (m measured) with(h height) measured {
	if m[h.push] == h.rows {
		return m
	}
	next := measured{h.push: h.rows}
	for push, rows := range m {
		if push != h.push && push+4*maxTimed > h.push {
			next[push] = rows
		}
	}
	return next
}

// fitting returns how many of entries fit into free rows, one at least. If those are not all there are, there has to be
// a line for the number of the others. One that has not been laid out yet counts as if it did fit, to be laid out.
func (m measured) fitting(entries []entry, all, free, gap int) int {
	used := -gap
	for i := range entries {
		used += gap + max(m[entries[i].push], 1)
		rest := 0
		if i+1 < all {
			rest = gap + 1
		}
		if i > 0 && used+rest > free {
			return i
		}
	}
	return len(entries)
}
