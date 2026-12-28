package element

import (
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Host is an element on the screen. Refs hold it, and events point at it.
//
// It answers questions about the element and does what props are not made for: to move the focus, to scroll, to click.
// What the element shows changes only by rendering it again. All methods can be called on a nil Host, and do nothing.
type Host struct{ n *dom.Node }

func init() {
	dom.NewShell = func(n *dom.Node) any { return &Host{n} }
	handle.NodeOf = func(host any) *dom.Node {
		if h, _ := host.(*Host); h != nil {
			return h.n
		}
		return nil
	}
	handle.FiberOf = func(target any) *fiber.Fiber {
		f, _ := target.(FragmentHandle)
		return f.f
	}
}

// ID returns the ID from the props of the element.
func (h *Host) ID() string {
	return handle.ID(h)
}

// Tag returns the name of the component that put the element on the screen, such as "Box" or "Text".
func (h *Host) Tag() string {
	return handle.Tag(h)
}

// Role returns what the element is, as an ARIA role such as "button", or "" if it is nothing in particular.
func (h *Host) Role() string {
	return handle.Role(h)
}

// Label returns what the element is called.
func (h *Host) Label() string {
	return handle.Label(h)
}

// Text returns the text inside the element.
func (h *Host) Text() string {
	return handle.Text(h)
}

// State returns the states that the element is in. While rendering, use [WatchState].
func (h *Host) State() style.State {
	return handle.State(h)
}

// Layout returns the place and size of the element. While rendering, use [WatchLayout].
func (h *Host) Layout() Layout {
	return Layout(handle.Layout(h))
}

// Parent returns the element around this one, or nil at the top of the tree and of a [Portal].
func (h *Host) Parent() *Host {
	return handle.Parent(h)
}

// Contains reports whether o is this element or inside of it.
func (h *Host) Contains(o *Host) bool {
	return handle.Contains(h, o)
}

// Focus moves the focus to the element, if it can have it and no focus trap keeps it elsewhere.
func (h *Host) Focus() {
	handle.Focus(h)
}

// Blur takes the focus away from the element, if it has it.
func (h *Host) Blur() {
	handle.Blur(h)
}

// Click does what a click on the element does.
func (h *Host) Click() {
	handle.Click(h)
}

// ScrollTo scrolls the content of the element to offset, or as close to it as it goes.
func (h *Host) ScrollTo(offset style.Point) {
	handle.ScrollTo(h, offset)
}

// ScrollIntoView scrolls everything around the element so that it shows. It is moved to the place that align names, or
// with [style.AlignAuto] no further than it takes.
func (h *Host) ScrollIntoView(align style.Align) {
	handle.ScrollIntoView(h, align)
}

// Read returns the value that source has for a component at this element, for event handlers. That of a
// [state.Resource] is the latest there is.
func (h *Host) Read[T any](source state.Usable[T]) T {
	return handle.Read(h, source)
}

// Hosts returns the element itself, as [Mounted] has it.
func (h *Host) Hosts() []*Host {
	return handle.Hosts(h)
}

// Layout is the place and size of an element, in cells of the terminal.
type Layout struct {
	Bounds    style.Rect  // The element with border and padding.
	Content   style.Rect  // The space inside border and padding.
	Visible   style.Rect  // The part of Bounds that shows, as nothing around the element cuts it off.
	Scroll    style.Point // How far the content is scrolled.
	ScrollMax style.Point // How far it can be scrolled.
	Truncated bool        // Text in it is cut short.
}

// AtEnd reports whether the content is scrolled all the way down.
func (l Layout) AtEnd() bool {
	return handle.AtEnd(l.Scroll, l.ScrollMax)
}

// Mounted is what a ref can hold of the screen: a [*Host], the handle of a component, which includes one, or a
// [FragmentHandle] for several.
type Mounted interface {
	Hosts() []*Host
	Layout() Layout
	State() style.State
}

// WatchLayout returns the layout of what ref holds as something to [state.Use]. It is zero until there is one.
//
//	box := state.UseRef[*element.Host](c, nil)
//	wide := state.Use(c, state.Select(element.WatchLayout(box), func(l element.Layout) bool { return l.Content.W > 60 }))
func WatchLayout[M Mounted](ref *state.RefObject[M]) state.Usable[Layout] {
	return handle.Watch(ref, M.Layout)
}

// WatchState returns the states of what ref holds as something to [state.Use]. If only the look of the element depends
// on them, [style.When] does it without rendering.
func WatchState[M Mounted](ref *state.RefObject[M]) state.Usable[style.State] {
	return handle.Watch(ref, M.State)
}

// FragmentHandle is a handle on the elements that the children of a [FragmentWithRef] have on the screen. The zero
// handle has none.
type FragmentHandle struct {
	f *fiber.Fiber
}

// Hosts returns the outermost of the elements, in the order of the tree.
func (f FragmentHandle) Hosts() []*Host {
	return handle.HostsIn[*Host](f.f)
}

// Layout returns the box around all of the elements, of which Visible is what shows of any.
func (f FragmentHandle) Layout() Layout {
	return Layout(handle.LayoutOf(f.f))
}

// State returns the states that any of the elements is in.
func (f FragmentHandle) State() style.State {
	return handle.StateOf(f.f)
}

// Focus moves the focus to the first element inside that can have it.
func (f FragmentHandle) Focus() {
	handle.FocusIn(f.f, false)
}

// FocusLast moves the focus to the last element inside that can have it.
func (f FragmentHandle) FocusLast() {
	handle.FocusIn(f.f, true)
}

// Blur takes the focus away from whatever has it inside.
func (f FragmentHandle) Blur() {
	handle.BlurIn(f.f)
}

// ScrollIntoView scrolls everything around the elements so that they show, as [Host.ScrollIntoView] does.
func (f FragmentHandle) ScrollIntoView(align style.Align) {
	handle.ScrollInto(f.f, align)
}
