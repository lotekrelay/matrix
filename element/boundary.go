package element

import (
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// PortalProps are the props of a [Portal].
type PortalProps struct {
	Into      *state.RefObject[*Host] // Element to show the children in, as soon as it is mounted. Nil is a layer above everything.
	ZIndex    int                     // Place among such layers.
	FocusTrap bool                    // Keeps the focus inside while the portal is mounted.
}

// Portal shows children somewhere else on the screen. In the tree they stay where they are: contexts reach them, and
// their events go on to what is around the portal.
func Portal(props PortalProps, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindPortal, Name: "Portal", Props: props}, children, Node.node)
	return e
}

// Suspense shows fallback in place of children as long as one of them waits for a [state.Resource] or a lazy component.
// If children are on the screen already and a transition makes one of them wait, they stay.
func Suspense(fallback Node, children ...Node) *Element {
	shown := fiber.ElemOf(fallback, Node.node)
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindSuspense, Name: "Suspense", Props: shown}, children, Node.node)
	return e
}

// RevealOrder is the order in which a [SuspenseList] lets its children show.
type RevealOrder uint8

// Reveal orders.
const (
	RevealTogether  RevealOrder = iota // All at once, when the last one is ready.
	RevealForwards                     // From the first to the last.
	RevealBackwards                    // From the last to the first.
)

// SuspenseList decides in which order the [Suspense] boundaries directly below it show their children.
func SuspenseList(order RevealOrder, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{
		Kind: fiber.KindSuspenseList, Name: "SuspenseList", Props: fiber.RevealOrder(order),
	}, children, Node.node)
	return e
}

// Activity shows children, or hides them if visible is false.
//
// Hidden children keep their state, and render when nothing else is to be done. To everything outside they are
// unmounted: their effects are cleaned up, and events, commands, timers, portals and windows in them do nothing until
// they show again.
func Activity(visible bool, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindActivity, Name: "Activity", Props: visible}, children, Node.node)
	return e
}

// ErrorInfo tells where in the tree an error comes from.
type ErrorInfo struct {
	ComponentStack string // Components around the one that failed, from the innermost out, with the lines that define them.
	OwnerStack     string // Components that created it, as [state.CaptureOwnerStack] has them.
	Stack          string // Stack of the goroutine that has panicked. An error that was returned has none.
}

// ErrorBoundaryProps are the props of an [ErrorBoundary].
type ErrorBoundaryProps struct {
	// Fallback returns what to show in place of children. Calling reset mounts them again, and reloads the
	// [state.Resource] if it was one that failed.
	Fallback func(err error, info ErrorInfo, reset func()) Node

	// OnError is called once for every error.
	OnError func(err error, info ErrorInfo)
}

// ErrorBoundary catches what goes wrong in children: panics while rendering and in effects, refs and timers, and both
// panics and errors of a [state.Action], a [state.Resource] and a lazy component. A form keeps the errors of its action
// to itself. What goes wrong in Fallback goes to the next boundary up.
//
// It does not catch a panic in an event handler, which ends the program.
func ErrorBoundary(props ErrorBoundaryProps, children ...Node) *Element {
	caught := fiber.NewBoundary(props.Fallback, props.OnError, Node.node)
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{
		Kind: fiber.KindErrorBoundary, Name: "ErrorBoundary", Props: caught,
	}, children, Node.node)
	return e
}

// Animations are how a view moves in a transition, by what happens to it.
type Animations struct {
	Enter   style.Animation // It appears, and nothing around it does.
	Exit    style.Animation // It goes, and nothing around it does.
	Update  style.Animation // Something in it changes that is in no other view, or its place or size does.
	Share   style.Animation // It goes while another of the same name appears, and turns into that. This comes before Enter and Exit.
	Default style.Animation // Any of these that is not set.
}

// ViewTransitionProps are the props of a [ViewTransition].
type ViewTransitionProps struct {
	Name string // Name that a view elsewhere has as well, for one to turn into the other.
	Animations
	ByType map[string]Animations // Animations in transitions with a type, as [state.AddTransitionType] names it. EffectNone wins over others.

	// Draw draws the animation by hand, from pictures of the view before and after it: at progress 0 it shows old,
	// and at 1 new. It takes the place of every Effect except EffectNone.
	Draw func(out, old, new *graphics.Buffer, progress float64)

	// One of these is called when an animation starts, with the types of the transition. Its Cleanup is called when
	// the animation has ended.

	OnEnter  func(types []string) state.Cleanup
	OnExit   func(types []string) state.Cleanup
	OnUpdate func(types []string) state.Cleanup
	OnShare  func(types []string) state.Cleanup
}

// ViewTransition animates what a transition does to children, and so do the reveal of a [Suspense] and a deferred
// value. Changes that are urgent do not animate. To have an element glide with every change there is
// [style.Style.Transition].
func ViewTransition(props ViewTransitionProps, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{
		Kind: fiber.KindViewTransition, Name: "ViewTransition", Props: props,
	}, children, Node.node)
	return e
}

// StrictMode renders children twice and sets their effects up twice, which brings out those that are not pure or do
// not clean up after themselves. It is for development.
func StrictMode(children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindStrictMode, Name: "StrictMode"}, children, Node.node)
	return e
}

// RenderPhase is what has made the tree in a [Profiler] render.
type RenderPhase uint8

// Render phases.
const (
	PhaseMount        RenderPhase = iota // It has mounted.
	PhaseUpdate                          // Its props or its state have changed.
	PhaseNestedUpdate                    // A layout effect has changed its state.
)

// Profile is what a [Profiler] has measured of one render.
type Profile struct {
	ID         string        // ID of the profiler.
	Phase      RenderPhase   // What has made it render.
	Actual     time.Duration // Time that this render took.
	Base       time.Duration // Time that it would take with nothing memoized.
	StartTime  time.Time     // When the render started.
	CommitTime time.Time     // When it was committed.
}

// ProfilerProps are the props of a [Profiler].
type ProfilerProps struct {
	ID       string        // Name of what is measured.
	OnRender func(Profile) // Called whenever something in children has rendered.
}

// Profiler measures how long children take to render.
func Profiler(props ProfilerProps, children ...Node) *Element {
	measured := fiber.NewProfiler(props.ID, props.OnRender)
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindProfiler, Name: "Profiler", Props: measured}, children, Node.node)
	return e
}
