package element

import (
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Host is a handle to a mounted element on screen, held by refs and referenced
// by events.
//
// Host exposes read-only queries and imperative actions (focus, scroll, click)
// outside the declarative prop model; visual changes still happen through
// re-rendering. All methods are safe to call on a nil Host and act as no-ops.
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

// ID returns the element's ID prop.
func (h *Host) ID() string {
	return handle.ID(h)
}

// Tag returns the element's component tag name, such as "Box" or "Text".
func (h *Host) Tag() string {
	return handle.Tag(h)
}

// Role returns the element's ARIA role, such as "button", or "" if unset.
func (h *Host) Role() string {
	return handle.Role(h)
}

// Label returns the element's accessible label.
func (h *Host) Label() string {
	return handle.Label(h)
}

// Text returns the text content inside the element.
func (h *Host) Text() string {
	return handle.Text(h)
}

// State returns the element's current interactive states. Inside render
// functions, use [WatchState] instead.
func (h *Host) State() style.State {
	return handle.State(h)
}

// Layout returns the element's current geometry and scroll metrics. Inside
// render functions, use [WatchLayout] instead.
func (h *Host) Layout() Layout {
	return Layout(handle.Layout(h))
}

// Parent returns the enclosing host element, or nil at the root or a [Portal]
// boundary.
func (h *Host) Parent() *Host {
	return handle.Parent(h)
}

// Contains reports whether o is h or a descendant of h.
func (h *Host) Contains(o *Host) bool {
	return handle.Contains(h, o)
}

// Focus moves keyboard focus to the element if it is focusable and allowed by
// active focus traps.
func (h *Host) Focus() {
	handle.Focus(h)
}

// Blur removes keyboard focus from the element if it is currently focused.
func (h *Host) Blur() {
	handle.Blur(h)
}

// Click triggers a synthetic click on the element.
func (h *Host) Click() {
	handle.Click(h)
}

// ScrollTo scrolls the element's content to offset, clamped to the scrollable
// range.
func (h *Host) ScrollTo(offset style.Point) {
	handle.ScrollTo(h, offset)
}

// ScrollIntoView scrolls ancestor containers so the element is visible
// according to align. With [style.AlignAuto], it scrolls the minimum distance
// needed.
func (h *Host) ScrollIntoView(align style.Align) {
	handle.ScrollIntoView(h, align)
}

// Read returns the current value of source as seen by a component at h, for use
// in event handlers. For a [state.Resource], Read returns its latest available
// value.
func (h *Host) Read[T any](source state.Usable[T]) T {
	return handle.Read(h, source)
}

// Hosts returns a slice containing h itself, implementing [Mounted].
func (h *Host) Hosts() []*Host {
	return handle.Hosts(h)
}

// Layout describes an element's position, dimensions, and scroll state in
// terminal cells.
type Layout struct {
	Bounds    style.Rect  // Outer bounding box including border and padding.
	Content   style.Rect  // Inner content box inside border and padding.
	Visible   style.Rect  // Unclipped portion of Bounds visible on screen.
	Scroll    style.Point // Current scroll offset.
	ScrollMax style.Point // Maximum scroll offset.
	Truncated bool        // True if text inside the element was truncated.
}

// AtEnd reports whether the content is scrolled to the bottom.
func (l Layout) AtEnd() bool {
	return handle.AtEnd(l.Scroll, l.ScrollMax)
}

// Mounted is implemented by handles to mounted screen elements: [*Host],
// component handles that embed one, and [FragmentHandle].
type Mounted interface {
	Hosts() []*Host
	Layout() Layout
	State() style.State
}

// WatchLayout returns a reactive source tracking the [Layout] of ref for use
// with [state.Use]. Its value is zero until ref is mounted.
//
//	box := state.UseRef[*element.Host](c, nil)
//	wide := state.Use(c, state.Select(element.WatchLayout(box), func(l element.Layout) bool { return l.Content.W > 60 }))
func WatchLayout[M Mounted](ref *state.RefObject[M]) state.Usable[Layout] {
	return handle.Watch(ref, M.Layout)
}

// WatchState returns a reactive source tracking the [style.State] of ref for
// use with [state.Use]. For style-only changes that do not need re-rendering,
// use [style.When] instead.
func WatchState[M Mounted](ref *state.RefObject[M]) state.Usable[style.State] {
	return handle.Watch(ref, M.State)
}

// FragmentHandle references the host elements mounted by a [FragmentWithRef].
// The zero value references no elements.
type FragmentHandle struct {
	f *fiber.Fiber
}

// Hosts returns the outermost mounted host elements of the fragment in tree
// order.
func (f FragmentHandle) Hosts() []*Host {
	return handle.HostsIn[*Host](f.f)
}

// Layout returns the bounding layout enclosing all host elements in the
// fragment, with Visible representing their combined visible area.
func (f FragmentHandle) Layout() Layout {
	return Layout(handle.LayoutOf(f.f))
}

// State returns the union of states across all host elements in the fragment.
func (f FragmentHandle) State() style.State {
	return handle.StateOf(f.f)
}

// Focus moves keyboard focus to the first focusable element in the fragment.
func (f FragmentHandle) Focus() {
	handle.FocusIn(f.f, false)
}

// FocusLast moves keyboard focus to the last focusable element in the fragment.
func (f FragmentHandle) FocusLast() {
	handle.FocusIn(f.f, true)
}

// Blur removes keyboard focus from whichever element inside the fragment holds
// it.
func (f FragmentHandle) Blur() {
	handle.BlurIn(f.f)
}

// ScrollIntoView scrolls ancestor containers so the fragment's elements are
// visible, like [Host.ScrollIntoView].
func (f FragmentHandle) ScrollIntoView(align style.Align) {
	handle.ScrollInto(f.f, align)
}
