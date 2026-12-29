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

// toastsVisible is the default maximum number of visible toasts.
const toastsVisible = 3

// ToastProviderProps holds the properties for component.ToastProvider.
type ToastProviderProps struct {
	style.Style
	Side       style.Side
	MaxVisible int
	MaxHistory int
	Duration   time.Duration
	Render     func(toast Toast, dismiss func()) element.Node

	// Provide wraps children in a context provider exposing a component.ToastHandle backed by t.
	Provide func(t *Toaster, children ...element.Node) *element.Element
}

// toasterContext shares the active Toaster with internal overlay components.
var toasterContext = state.NewContext[*Toaster](nil)

// ToastProvider implements component.ToastProvider.
//
// Auto-dismiss timers pause while the pointer hovers over the toast stack or
// while the notification center is open. Overflowing toasts are collapsed into
// a summary banner.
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

type stack struct {
	ToastProviderProps
	toaster *Toaster
}

// renderToasts schedules toast expiration timers and renders the active toast stack.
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

type shownStack struct {
	stack
	entries []entry // Ordered newest first.
}

func renderToastStack(c *state.Ctx, p shownStack) element.Node {
	th := widget.UseTheme(c)
	t := p.toaster
	ref := state.UseRef[*element.Host](c, nil)
	screen := state.Use(c, app.Viewport)
	heights, setHeights := state.UseReducer(c, measured.with, nil)

	// Watch hover state rather than mouse events so layout shifts under a stationary cursor still update hover.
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
	// Keep the newest toast closest to the anchored screen edge.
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
	// Prevent toast clicks from stealing focus from the active element.
	list.OnMouseDown = func(ev *event.MouseEvent) { ev.PreventDefault() }
	return layer{style: room, level: toastLevel, lets: true, onClose: func() {}}.element(
		widget.Host("Toasts", list, items...))
}

// card renders a single toast using either the custom Render callback or ToastCard.
func (p *shownStack) card(e entry, own style.Style) element.Node {
	dismiss := func() { p.toaster.Dismiss(e.ID) }
	if p.Render != nil {
		return widget.Host("Toast", widget.Props{Style: own}, p.Render(e.Toast, dismiss))
	}
	own.FlexShrink = style.On // Allow the card to shrink when the viewport is smaller than its preferred height.
	own.MinHeight = cmp.Or(own.MinHeight, style.Zero)
	return ToastCard(ToastCardProps{
		Props: widget.Props{Style: own}, Toast: e.Toast, OnClose: dismiss,
		OnOpen: func() { p.toaster.show(true, e.ID) },
	})
}

// rest renders the overflow banner showing the hidden toast count; clicking it
// opens the notification center.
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

// measured maps a toast's push sequence number to its measured height in rows.
type measured map[uint64]int

type height struct {
	push uint64
	rows int
}

// with records a toast's measured height and prunes stale entries.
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

// fitting returns how many entries (at least 1) fit within free rows, reserving
// a row for the overflow banner when entries are omitted. Unmeasured entries
// count as 1 row so they render and get measured.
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
