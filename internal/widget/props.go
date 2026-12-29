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

// Props is component.Props, which converts to it.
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

// Dress returns p with its style laid over look, as [Dress] does it.
func (p Props) Dress(look style.Style) Props {
	p.Style = Dress(look, p.Style)
	return p
}

// As returns p with role, unless it has one.
func (p Props) As(role string) Props {
	if p.Role == "" {
		p.Role = role
	}
	return p
}

// hostType is the identity of an element on the screen. Those of the same kind update in place whatever their name is.
type hostType dom.Kind

// host has all that an element on the screen consists of, in one piece of memory.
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

// IsWithin reports whether n is outer or in it, as elements are in each other: what a component has opened in a layer
// of its own is in what it is declared in. Both may be nil, which is in nothing.
func IsWithin(n, outer *dom.Node) bool {
	for ; n != nil; n = n.LogicalParent() {
		if n == outer {
			return true
		}
	}
	return false
}

// Host returns an element that lays out children. The tag is the name of its component.
func Host(tag string, p Props, children ...element.Node) *element.Element {
	if p.Scroll != nil {
		return Render(tag, p.Key, renderScrolled, scrolled{Props: p, tag: tag}, children...)
	}
	return element.New(nil, newHost(dom.Box, tag, &p), children...)
}

// HostWith is [Host] for what only the attributes of a node can say. The function set completes them. It has to deal
// with the Scroll of p by itself, as that takes a hook.
func HostWith(tag string, p Props, set func(a *dom.Attrs), children ...element.Node) *element.Element {
	h := newHost(dom.Box, tag, &p)
	set(&h.attrs)
	return element.New(nil, h, children...)
}

// scrolled is the props of an element with an offset that someone else has.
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

// Urgently returns a function that runs an update which has to be on the screen before the next event is handled. The
// wheel can turn several times in a frame, and each turn goes on from where the one before has led.
func Urgently(c *state.Ctx) func(update func()) {
	r := usable.Render(c)
	root, owner := r.Root(), r.Fiber()
	return func(update func()) { root.Discrete(owner, update) }
}

// Render returns an element of a component of the kit. The name is what it is called in stacks, and key is that of its
// props.
func Render[P any](
	name, key string, render func(c *state.Ctx, props P) element.Node, props P, children ...element.Node,
) *element.Element {
	return element.New(nil, component[P]{name: name, key: key, render: render, props: props}, children...)
}

// Then returns a handler that calls first, which belongs to the user, and after it then, which is what the component
// does by itself. As with everything that Matrix does, PreventDefault keeps it from that.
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

// IsKey reports whether ev is key alone, without any that modifies it.
func IsKey(ev *event.KeyEvent, key event.Key) bool { return ev.Key == key && ev.Mod == 0 }

// IsRowKey reports whether ev is one of the keys that go up and down through rows from a text field, where all others
// are for the text.
func IsRowKey(ev *event.KeyEvent) bool {
	switch ev.Key {
	case event.KeyUp, event.KeyDown, event.KeyPageUp, event.KeyPageDown:
		return ev.Mod == 0
	}
	return false
}

// Take marks ev as dealt with: nothing else is to happen because of it.
func Take(ev event.Event) {
	ev.StopPropagation()
	ev.PreventDefault()
}
