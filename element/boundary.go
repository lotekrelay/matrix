package element

import (
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// PortalProps configures a [Portal].
type PortalProps struct {
	Into      *state.RefObject[*Host] // Target host element to render into once mounted; nil renders in a top-level overlay layer.
	ZIndex    int                     // Stacking order among overlay layers.
	FocusTrap bool                    // Constrains keyboard focus inside the portal while mounted.
}

// Portal renders children into a different visual container while preserving
// their logical position in the component tree, so contexts and event bubbling
// still flow through the portal's parent.
func Portal(props PortalProps, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindPortal, Name: "Portal", Props: props}, children, Node.node)
	return e
}

// Suspense displays fallback while any descendant suspends on a
// [state.Resource] or lazy component. If children are already mounted and a
// transition causes a suspension, the existing content stays visible.
func Suspense(fallback Node, children ...Node) *Element {
	shown := fiber.ElemOf(fallback, Node.node)
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindSuspense, Name: "Suspense", Props: shown}, children, Node.node)
	return e
}

// RevealOrder controls the order in which a [SuspenseList] reveals its child
// [Suspense] boundaries.
type RevealOrder uint8

// Reveal orders for [SuspenseList].
const (
	RevealTogether  RevealOrder = iota // Reveal all boundaries together once every boundary is ready.
	RevealForwards                     // Reveal boundaries in order from first to last.
	RevealBackwards                    // Reveal boundaries in reverse order from last to first.
)

// SuspenseList coordinates the reveal order of direct child [Suspense]
// boundaries.
func SuspenseList(order RevealOrder, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{
		Kind: fiber.KindSuspenseList, Name: "SuspenseList", Props: fiber.RevealOrder(order),
	}, children, Node.node)
	return e
}

// Activity renders children when visible is true, or hides them when false.
//
// Hidden children retain their component state and pre-render at low priority
// when the runtime is idle. Externally they behave as unmounted: effects are
// cleaned up, and their events, commands, timers, portals, and windows stay
// inactive until visible becomes true again.
func Activity(visible bool, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindActivity, Name: "Activity", Props: visible}, children, Node.node)
	return e
}

// ErrorInfo provides diagnostic stack traces for an error caught in the tree.
type ErrorInfo struct {
	ComponentStack string // Enclosing components from innermost to outermost, with source locations.
	OwnerStack     string // Component creation chain, as captured by [state.CaptureOwnerStack].
	Stack          string // Goroutine stack trace for panics; empty for returned errors.
}

// ErrorBoundaryProps configures an [ErrorBoundary].
type ErrorBoundaryProps struct {
	// Fallback returns the replacement UI to render after an error. Calling
	// reset remounts children and reloads any failed [state.Resource].
	Fallback func(err error, info ErrorInfo, reset func()) Node

	// OnError is called once for each caught error.
	OnError func(err error, info ErrorInfo)
}

// ErrorBoundary catches failures in its descendants: panics during render,
// effects, refs, and timers, as well as panics and errors from [state.Action],
// [state.Resource], and lazy components. Form actions keep their errors within
// the form. Errors raised inside Fallback propagate to the next enclosing
// ErrorBoundary.
//
// Panics inside event handlers are not caught and terminate the application.
func ErrorBoundary(props ErrorBoundaryProps, children ...Node) *Element {
	caught := fiber.NewBoundary(props.Fallback, props.OnError, Node.node)
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{
		Kind: fiber.KindErrorBoundary, Name: "ErrorBoundary", Props: caught,
	}, children, Node.node)
	return e
}

// Animations configures per-lifecycle animations for a [ViewTransition].
type Animations struct {
	Enter   style.Animation // Played when the view mounts alone.
	Exit    style.Animation // Played when the view unmounts alone.
	Update  style.Animation // Played when the view's own content, position, or size changes.
	Share   style.Animation // Played when this view morphs into another view with the same Name; takes precedence over Enter and Exit.
	Default style.Animation // Fallback animation for any unset field above.
}

// ViewTransitionProps configures a [ViewTransition].
type ViewTransitionProps struct {
	Name string // Shared element identifier matching another ViewTransition for morphing.
	Animations
	ByType map[string]Animations // Overrides Animations for transitions tagged with [state.AddTransitionType]; EffectNone overrides other effects.

	// Draw renders a custom transition frame from snapshots captured before
	// (old) and after (new) the change, where progress ranges from 0 to 1.
	// Draw overrides any built-in effect except EffectNone.
	Draw func(out, old, new *graphics.Buffer, progress float64)

	// Lifecycle callbacks invoked when an animation begins with the active
	// transition types. The returned [state.Cleanup] runs when the animation ends.

	OnEnter  func(types []string) state.Cleanup // Called when an enter animation starts; returned cleanup runs on end.
	OnExit   func(types []string) state.Cleanup // Called when an exit animation starts; returned cleanup runs on end.
	OnUpdate func(types []string) state.Cleanup // Called when an update animation starts; returned cleanup runs on end.
	OnShare  func(types []string) state.Cleanup // Called when a shared-element animation starts; returned cleanup runs on end.
}

// ViewTransition animates changes to children triggered by transitions,
// [Suspense] reveals, or deferred values. Urgent updates do not animate. For
// continuous property animations on every update, use [style.Style.Transition].
func ViewTransition(props ViewTransitionProps, children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{
		Kind: fiber.KindViewTransition, Name: "ViewTransition", Props: props,
	}, children, Node.node)
	return e
}

// StrictMode double-renders children and double-invokes their effects to help
// catch impure renders and missing effect cleanups during development.
func StrictMode(children ...Node) *Element {
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindStrictMode, Name: "StrictMode"}, children, Node.node)
	return e
}

// RenderPhase identifies why a subtree rendered inside a [Profiler].
type RenderPhase uint8

// Profiler render phases.
const (
	PhaseMount        RenderPhase = iota // Initial mount.
	PhaseUpdate                          // Props or state changed.
	PhaseNestedUpdate                    // Re-render triggered by a layout effect.
)

// Profile records timing metrics for a single render measured by a [Profiler].
type Profile struct {
	ID         string        // Profiler identifier.
	Phase      RenderPhase   // Reason for the render.
	Actual     time.Duration // Actual duration of this render.
	Base       time.Duration // Estimated unmemoized render duration.
	StartTime  time.Time     // When rendering began.
	CommitTime time.Time     // When the render committed.
}

// ProfilerProps configures a [Profiler].
type ProfilerProps struct {
	ID       string        // Identifier passed to [Profile.ID].
	OnRender func(Profile) // Called after any descendant commits a render.
}

// Profiler measures render timings for its children and reports them via
// [ProfilerProps.OnRender].
func Profiler(props ProfilerProps, children ...Node) *Element {
	measured := fiber.NewProfiler(props.ID, props.OnRender)
	e := new(Element)
	fiber.Make(&e.e, e, fiber.Elem{Kind: fiber.KindProfiler, Name: "Profiler", Props: measured}, children, Node.node)
	return e
}
