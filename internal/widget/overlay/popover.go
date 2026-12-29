package overlay

import (
	"cmp"
	"slices"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// PopoverProps are the props of a component.Popover.
type PopoverProps struct {
	widget.Props
	Open     state.Prop[bool]
	Content  element.Node
	Side     style.Side
	Anchor   style.Rect
	NonModal bool
}

// Popover is component.Popover. Its content scrolls if there is no room for all of it. The Side can be a corner: that
// is above or below, with the panel flush with the other end of the trigger.
func Popover(p PopoverProps, trigger element.Node) *element.Element {
	return widget.Render("Popover", p.Key, renderPopover, p, trigger)
}

func renderPopover(c *state.Ctx, p PopoverProps) element.Node {
	binding := state.UseBinding(c, p.Open)
	trigger := state.UseRef(c, element.FragmentHandle{})
	open := binding.Get() && !state.Use(c, around).leaving

	toggle := state.UseEffectEvent(c, func(ev *event.MouseEvent) {
		if !ev.DefaultPrevented() {
			binding.Set(!open)
		}
	})
	state.UseLayoutEffect(c, func() state.Cleanup {
		return event.Listen(trigger.Current, event.Listeners{Handlers: event.Handlers{OnClick: toggle}})
	}, state.OnMount)

	var panel element.Node
	if open {
		panel = widget.Render("PopoverPanel", "", renderPopoverPanel, popup{
			PopoverProps: p, trigger: trigger, close: func() { binding.Set(false) },
		})
	}
	// The panel is not in the fragment, whose clicks are those of the trigger.
	return element.Fragment(element.FragmentWithRef(trigger, element.Children(c)...), panel)
}

// popup is the props of a popover that is on the screen.
type popup struct {
	PopoverProps
	trigger *state.RefObject[element.FragmentHandle]
	close   func()
}

// extent is what a popover has been laid out to.
type extent struct {
	area  style.Size // The screen.
	panel style.Size // The panel, as large as it would be if it had all the room it can get.
}

func renderPopoverPanel(c *state.Ctx, p popup) element.Node {
	th := widget.UseTheme(c)
	veil, panel := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	screen := state.Use(c, app.Viewport)
	laid, setLaid := state.UseState(c, extent{})
	anchor := p.Anchor
	if anchor == (style.Rect{}) {
		anchor = state.Use(c, state.Select(element.WatchLayout(p.trigger), func(l element.Layout) style.Rect {
			return l.Bounds
		}))
	}
	useEntry(c, panel, !p.NonModal && anchor != (style.Rect{}))
	p.useDismissal(c, panel)

	content, box := widget.SplitContent(p.Style)
	look := widget.CardStyle(th, &box, 3)
	look.Shadow = style.On
	_, _, edge := th.Paint(look.Surface, 0)
	look.When = style.Merge(style.Style{When: look.When}, style.Style{When: style.When{
		style.FocusVisible: {Border: style.Border{Color: edge}},
	}}).When
	look.Padding, look.Gap = style.XY(1, 0), style.Auto

	var body body
	measure := func(element.Layout) {
		size := panel.Current.Layout().Bounds.Size
		size.H += body.Ref.Current.Layout().ScrollMax.Y
		if size.W > 0 {
			setLaid(extent{veil.Current.Layout().Bounds.Size, size})
		}
	}
	props := p.Props
	body, props = useBody(c, props, content, box.Padding, false, measure)
	if anchor == (style.Rect{}) {
		return nil // The trigger has no place yet.
	}

	area := laid.area
	if area.Empty() {
		area = screen
	}
	// More than its own style lets it have is not what it needs.
	size := laid.panel
	size.W = min(size.W, cellsOf(box.MaxWidth, area.W, size.W))
	size.H = min(size.H, cellsOf(box.MaxHeight, area.H, size.H), cellsOf(box.Height, area.H, size.H))
	to := beside(anchor, area, size, p.Side)
	fit(&box, style.Cells(to.most.W), style.Cells(to.most.H))
	level := box.ZIndex
	box.ZIndex, box.Position = 0, style.PositionAbsolute
	box.Left, box.Top, box.Right, box.Bottom = style.Cells(to.at.X), style.Cells(to.at.Y), style.Auto, style.Auto

	look.PointerEvents = style.PointerHit
	props.Style = widget.Dress(look, box)
	props.Ref = state.JoinRefs(p.Ref, panel)
	props.OnLayout = func(l element.Layout) {
		measure(l)
		if p.OnLayout != nil {
			p.OnLayout(l)
		}
	}
	if p.NonModal {
		props.OnMouseDown = widget.Then(p.OnMouseDown, func(ev *event.MouseEvent) { keepFocus(ev, panel) })
	} else {
		props.Focusable, props.TabIndex = true, cmp.Or(p.TabIndex, -1)
	}
	return layer{
		level: level, lets: p.NonModal, holds: true, ref: veil,
		resized: measure, onClose: func() { p.leave(panel.Current) },
	}.element(
		widget.Host("Popover", props.As("dialog"), widget.OnSurface(th, &props.Style, body.element(p.Content))))
}

// keepFocus leaves the focus where it is on a press in the panel, unless that is on something that is
// there to have it.
func keepFocus(ev *event.MouseEvent, panel *state.RefObject[*element.Host]) {
	outer := handle.NodeOf(panel.Current)
	for n := handle.NodeOf(ev.Target); n != nil && n != outer; n = n.LogicalParent() {
		if n.Attrs().Focusable {
			return
		}
	}
	ev.PreventDefault()
}

// useDismissal closes a popover that does not keep the focus. Its keys and the clicks beside it go to something else,
// so it listens for them ahead of everything.
func (p *popup) useDismissal(c *state.Ctx, panel *state.RefObject[*element.Host]) {
	var l event.Listeners
	if p.NonModal {
		l.Capture.OnKeyDown = func(ev *event.KeyEvent) {
			at := handle.NodeOf(panel.Current)
			// In the panel the key comes by on its way up, after what is inside has had its turn.
			if at != nil && widget.IsKey(ev, event.KeyEscape) && !isCovered(at) &&
				!widget.IsWithin(handle.NodeOf(ev.Target), at) {
				closeBy(ev, p.close)
			}
		}
		l.Capture.OnMouseDown = func(ev *event.MouseEvent) {
			if !p.owns(ev.Target, panel.Current) {
				p.close()
			}
		}
	}
	app.UseEvents(c, l)
}

// owns reports whether target is in the panel or in the trigger, which closes the popover by itself.
func (p *popup) owns(target, panel *element.Host) bool {
	n := handle.NodeOf(target)
	if n == nil {
		return false
	}
	return widget.IsWithin(n, handle.NodeOf(panel)) || slices.ContainsFunc(p.trigger.Current.Hosts(),
		func(h *element.Host) bool { return widget.IsWithin(n, handle.NodeOf(h)) })
}

// leave closes a popover from inside. Where the focus is not returned by itself, it goes back to the trigger.
func (p *popup) leave(panel *element.Host) {
	if p.NonModal && panel.State().Has(style.FocusWithin) {
		p.trigger.Current.Focus()
	}
	p.close()
}
