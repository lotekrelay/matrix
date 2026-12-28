package fiber

import "time"

// Kind is what an [Elem] is.
type Kind uint8

// Kinds of elements. The comments tell what Props has, if anything.
const (
	KindComponent      Kind = iota // A component, with its props.
	KindHost                       // An element on the screen, with whatever the Host makes of it.
	KindFragment                   // Children without anything around them. It may have a Ref, which gets the *Fiber.
	KindProvider                   // A context with the value of Props. Type is its identity.
	KindPortal                     // Children for another place on the screen, with whatever the Host makes of it.
	KindSuspense                   // Its Props is the fallback, an *Elem that may be nil.
	KindSuspenseList               // A RevealOrder.
	KindActivity                   // Whether it is visible, a bool.
	KindErrorBoundary              // A *BoundaryProps.
	KindViewTransition             // Whatever the Host makes of it.
	KindStrictMode                 // Nothing.
	KindProfiler                   // A *ProfilerProps.

	kindRoot    // The top of the tree.
	kindContent // The children of a Suspense, with a bool as in KindActivity.
)

// RevealOrder is the order in which a suspense list lets its children show.
type RevealOrder uint8

// Reveal orders.
const (
	RevealTogether RevealOrder = iota
	RevealForwards
	RevealBackwards
)

// BoundaryProps are the props of an error boundary. Both functions may be nil.
type BoundaryProps struct {
	Fallback func(err error, info ErrorInfo, reset func()) *Elem
	OnError  func(err error, info ErrorInfo)
}

// ProfilerProps are the props of a profiler.
type ProfilerProps struct {
	OnRender func(Profile) // Called whenever a component below has rendered. It may be nil.
}

// RenderPhase is what has made the tree in a profiler render.
type RenderPhase uint8

// Render phases.
const (
	PhaseMount RenderPhase = iota
	PhaseUpdate
	PhaseNestedUpdate
)

// Profile is what a profiler has measured of one render.
type Profile struct {
	Phase      RenderPhase
	Actual     time.Duration
	Base       time.Duration
	StartTime  time.Time
	CommitTime time.Time
}

// Component is the function behind an element of [KindComponent]. [Func] is one.
type Component interface {
	// Render calls the function for el and returns what it shows, or nil.
	Render(r *Render, el *Elem) *Elem
}

// Elem describes something to show. It never changes once it is made. Two elements next to each other in time are of
// the same thing, which keeps its state, if their Kind, Key, Type and PC are the same.
type Elem struct {
	Kind Kind
	Key  string  // Identity among siblings, or "" for that of its place.
	Type any     // Identity of the component, the context or the kind of host element. It must be comparable.
	PC   uintptr // Code of the function of a component, as of [FuncPC], or zero.
	Name string  // Name for stacks. If it is empty and there is a PC, the name of that function is used.

	Props    any     // Props of the component, or what the Kind says.
	Children []*Elem // Children, none of them nil.
	Slots    []int   // Place of each child among all that were passed, or nil if none was left out.

	Component Component // Function to render, for KindComponent.
	Memo      bool      // Has a component render only if its Props or its children are others.

	// Ref is the identity of a ref, for KindHost and KindFragment. Another one, as Equal compares them, is attached
	// anew. Attach attaches it to the instance of the host, or to the *Fiber of a fragment, and returns how to detach
	// it.
	Ref    any
	Attach func(instance any) (detach func())

	Owner *Owner // Component that made the element, as of [CurrentOwner].
	Shell any    // The *element.Element that has this Elem inside of it.

	unwrap any // The function that leads from an element.Node to its Elem, for Func.
}

// slot returns the place of child i.
func slot(slots []int, i int) int {
	if slots == nil {
		return i
	}
	return slots[i]
}

// sameThing reports whether an element of el can take over what a had, their keys aside.
func sameThing(a, el *Elem) bool {
	return a.Kind == el.Kind && a.PC == el.PC && a.Type == el.Type
}

func sameChildren(a, b *Elem) bool {
	if len(a.Children) != len(b.Children) {
		return false
	}
	for i, child := range a.Children {
		if child != b.Children[i] || slot(a.Slots, i) != slot(b.Slots, i) {
			return false
		}
	}
	return true
}

// displayName returns the name of e in stacks.
func (e *Elem) displayName() string {
	if e.Name == "" && e.PC != 0 {
		return funcInfo(e.PC).name
	}
	return e.Name
}
