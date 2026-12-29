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

// PopoverProps holds the properties for component.Popover.
type PopoverProps struct {
	widget.Props
	Open     state.Prop[bool]
	Content  element.Node
	Side     style.Side
	Anchor   style.Rect
	NonModal bool
}

// Popover implements component.Popover. Content scrolls when it exceeds the
// available space. Side may specify a corner to place the panel above or below
// the trigger, aligned to its matching horizontal edge.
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
	// Keep the panel outside the trigger fragment so panel clicks do not toggle the trigger.
	return element.Fragment(element.FragmentWithRef(trigger, element.Children(c)...), panel)
}

type popup struct {
	PopoverProps
	trigger *state.RefObject[element.FragmentHandle]
	close   func()
}

// extent records the measured viewport and unconstrained panel dimensions.
type extent struct {
	area  style.Size // Viewport size from the backdrop host.
	panel style.Size // Natural panel size including vertical scroll overflow.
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
		return nil // Wait for the trigger's initial layout measurement.
	}

	area := laid.area
	if area.Empty() {
		area = screen
	}
	// Respect explicit style size bounds when computing placement.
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

// keepFocus prevents a mouse press inside a non-modal popover from stealing
// focus unless the target (or an ancestor inside panel) is focusable.
func keepFocus(ev *event.MouseEvent, panel *state.RefObject[*element.Host]) {
	outer := handle.NodeOf(panel.Current)
	for n := handle.NodeOf(ev.Target); n != nil && n != outer; n = n.LogicalParent() {
		if n.Attrs().Focusable {
			return
		}
	}
	ev.PreventDefault()
}

// useDismissal installs root capture listeners to close a non-modal popover on
// Escape or outside mouse presses, since it does not trap focus or pointer events.
func (p *popup) useDismissal(c *state.Ctx, panel *state.RefObject[*element.Host]) {
	var l event.Listeners
	if p.NonModal {
		l.Capture.OnKeyDown = func(ev *event.KeyEvent) {
			at := handle.NodeOf(panel.Current)
			// Ignore Escape originating inside the panel so inner handlers and layer bubbling handle it first.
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

// owns reports whether target is inside the popover panel or its trigger (which handles toggling itself).
func (p *popup) owns(target, panel *element.Host) bool {
	n := handle.NodeOf(target)
	if n == nil {
		return false
	}
	return widget.IsWithin(n, handle.NodeOf(panel)) || slices.ContainsFunc(p.trigger.Current.Hosts(),
		func(h *element.Host) bool { return widget.IsWithin(n, handle.NodeOf(h)) })
}

// leave closes the popover and restores focus to the trigger when a non-modal
// popover currently holds focus.
func (p *popup) leave(panel *element.Host) {
	if p.NonModal && panel.State().Has(style.FocusWithin) {
		p.trigger.Current.Focus()
	}
	p.close()
}
