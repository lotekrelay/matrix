package widget

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Props mirrors component.Props and is directly convertible to it.
type Props struct {
	Key string
	ID  string
	Ref state.Ref[*element.Host]

	Label    string
	Role     string
	Tooltip  string
	Shortcut string

	State    style.State
	Disabled bool

	Focusable bool
	AutoFocus bool
	TabIndex  int
	FocusTrap bool

	Scroll   state.Prop[style.Point]
	CaretAt  *style.Point
	Drag     any
	OnLayout func(element.Layout)

	style.Style
	event.Listeners
}

// Dress returns a copy of p with p.Style merged over look via [Dress].
func (p Props) Dress(look style.Style) Props {
	p.Style = Dress(look, p.Style)
	return p
}

// As returns a copy of p with Role set to role if p.Role is empty.
func (p Props) As(role string) Props {
	if p.Role == "" {
		p.Role = role
	}
	return p
}

// hostType identifies host elements by [dom.Kind] so elements of the same kind reconcile in place regardless of tag.
type hostType dom.Kind

// host bundles a host element's DOM attributes, style, and event listeners in a single allocation.
type host struct {
	attrs     dom.Attrs
	style     style.Style
	listeners event.Listeners
	key       string
	ref       state.Ref[*element.Host]
}

// Build implements [fiber.Builder].
func (h *host) Build() fiber.Elem {
	return fiber.Elem{
		Kind: fiber.KindHost, Type: hostType(h.attrs.Kind), Name: h.attrs.Tag, Key: h.key, Props: &h.attrs,
		Ref: h.ref, Attach: fiber.Attacher(h.ref, hostOf),
	}
}

func hostOf(n *dom.Node) *element.Host { return n.Shell().(*element.Host) }

func newHost(kind dom.Kind, tag string, p *Props) *host {
	h := &host{style: p.Style, listeners: p.Listeners, key: p.Key, ref: p.Ref}
	h.attrs = dom.Attrs{
		Kind: kind, Tag: tag, ID: p.ID, Label: p.Label, Role: p.Role, Tooltip: p.Tooltip, Shortcut: p.Shortcut,
		State: p.State | style.Disabled.If(p.Disabled), Focusable: p.Focusable, AutoFocus: p.AutoFocus,
		FocusTrap: p.FocusTrap, TabIndex: p.TabIndex, CaretAt: p.CaretAt, Drag: p.Drag,
		Style: &h.style, Listeners: &h.listeners,
	}
	if p.OnLayout != nil {
		h.attrs.OnLayout = p.OnLayout
	}
	return h
}

// IsWithin reports whether n equals outer or descends from outer along logical
// parents (including portal layers). It returns false if either node is nil.
func IsWithin(n, outer *dom.Node) bool {
	for ; n != nil; n = n.LogicalParent() {
		if n == outer {
			return true
		}
	}
	return false
}

// Host returns a box host element with component name tag and children.
func Host(tag string, p Props, children ...element.Node) *element.Element {
	if p.Scroll != nil {
		return Render(tag, p.Key, renderScrolled, scrolled{Props: p, tag: tag}, children...)
	}
	return element.New(nil, newHost(dom.Box, tag, &p), children...)
}

// HostWith builds a box host element like [Host] and calls set to populate
// low-level [dom.Attrs]. Callers must handle p.Scroll themselves because
// scroll binding requires a hook.
func HostWith(tag string, p Props, set func(a *dom.Attrs), children ...element.Node) *element.Element {
	h := newHost(dom.Box, tag, &p)
	set(&h.attrs)
	return element.New(nil, h, children...)
}

type scrolled struct {
	Props
	tag string
}

func renderScrolled(c *state.Ctx, p scrolled) element.Node {
	offset := state.UseBinding(c, p.Scroll)
	urgently := Urgently(c)
	return HostWith(p.tag, p.Props, func(a *dom.Attrs) {
		at := offset.Get()
		a.Scroll = &at
		a.OnScroll = func(to style.Point) { urgently(func() { offset.Set(to) }) }
	}, element.Children(c)...)
}

// Urgently returns a dispatcher that commits an update as a discrete render
// before the next input event runs (for example, so consecutive wheel ticks
// read each prior scroll offset).
func Urgently(c *state.Ctx) func(update func()) {
	r := usable.Render(c)
	root, owner := r.Root(), r.Fiber()
	return func(update func()) { root.Discrete(owner, update) }
}

// Render builds a component element for an internal widget with stack name and reconciliation key.
func Render[P any](
	name, key string, render func(c *state.Ctx, props P) element.Node, props P, children ...element.Node,
) *element.Element {
	return element.New(nil, component[P]{name: name, key: key, render: render, props: props}, children...)
}

// Then chains two event handlers, calling first (the caller's handler) before
// then (the component's default behavior). If first calls PreventDefault, then
// is skipped.
func Then[E event.Event](first, then func(ev E)) func(ev E) {
	switch {
	case first == nil:
		return then
	case then == nil:
		return first
	}
	return func(ev E) {
		if first(ev); !ev.DefaultPrevented() {
			then(ev)
		}
	}
}

// IsKey reports whether ev matches key with no modifier keys held.
func IsKey(ev *event.KeyEvent, key event.Key) bool { return ev.Key == key && ev.Mod == 0 }

// IsRowKey reports whether ev is an unmodified vertical list-navigation key
// (Up, Down, PageUp, or PageDown) safe to intercept from a text input.
func IsRowKey(ev *event.KeyEvent) bool {
	switch ev.Key {
	case event.KeyUp, event.KeyDown, event.KeyPageUp, event.KeyPageDown:
		return ev.Mod == 0
	}
	return false
}

// Take stops propagation and prevents the default action of ev.
func Take(ev event.Event) {
	ev.StopPropagation()
	ev.PreventDefault()
}
