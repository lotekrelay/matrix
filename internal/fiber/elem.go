package fiber

import "time"

// Kind identifies the role of an [Elem] in the fiber tree.
type Kind uint8

// Element kinds. Inline comments document the expected [Elem.Props] value.
const (
	KindComponent      Kind = iota // Component props.
	KindHost                       // Host-defined element props.
	KindFragment                   // Unused; optional Ref receives the *Fiber.
	KindProvider                   // Context value; Elem.Type identifies the context.
	KindPortal                     // Host-defined portal target props.
	KindSuspense                   // Fallback *Elem (may be nil).
	KindSuspenseList               // [RevealOrder].
	KindActivity                   // Visibility bool (true when visible).
	KindErrorBoundary              // *BoundaryProps.
	KindViewTransition             // Host-defined view transition props.
	KindStrictMode                 // Unused.
	KindProfiler                   // *ProfilerProps.

	kindRoot    // Internal root fiber.
	kindContent // Internal Suspense content wrapper; Props is a visibility bool.
)

// RevealOrder controls the order in which a [KindSuspenseList] reveals its child boundaries.
type RevealOrder uint8

// Supported [RevealOrder] values.
const (
	RevealTogether RevealOrder = iota
	RevealForwards
	RevealBackwards
)

// BoundaryProps configures a [KindErrorBoundary] element. Both callbacks may be nil.
type BoundaryProps struct {
	Fallback func(err error, info ErrorInfo, reset func()) *Elem
	OnError  func(err error, info ErrorInfo)
}

// ProfilerProps configures a [KindProfiler] element.
type ProfilerProps struct {
	OnRender func(Profile) // Invoked when a descendant component renders; may be nil.
}

// RenderPhase classifies why a profiled subtree rendered.
type RenderPhase uint8

// Supported [RenderPhase] values.
const (
	PhaseMount RenderPhase = iota
	PhaseUpdate
	PhaseNestedUpdate
)

// Profile records timing measurements for a single profiled render.
type Profile struct {
	Phase      RenderPhase
	Actual     time.Duration
	Base       time.Duration
	StartTime  time.Time
	CommitTime time.Time
}

// Component renders a [KindComponent] element. [Func] adapts a function to this interface.
type Component interface {
	// Render returns the child element tree for el, or nil.
	Render(r *Render, el *Elem) *Elem
}

// Elem is an immutable description of a node in the UI tree. Consecutive
// elements reuse the same [Fiber] and preserve state when their Kind, Key,
// Type, and PC all match.
type Elem struct {
	Kind Kind
	Key  string  // Explicit sibling identity, or "" to match by positional slot.
	Type any     // Comparable identity for a component, context, or host element kind.
	PC   uintptr // Component function entry PC from [FuncPC], or 0.
	Name string  // Display name for stack traces; defaults to PC's function name when empty.

	Props    any     // Component props, or kind-specific payload (see [Kind]).
	Children []*Elem // Non-nil child elements.
	Slots    []int   // Original positional index of each child, or nil if none were omitted.

	Component Component // Renderer for [KindComponent] elements.
	Memo      bool      // Skip re-rendering a component when Props and Children are unchanged.

	// Ref identifies a ref on [KindHost] and [KindFragment] elements. When Ref
	// changes according to [Equal], the previous ref is detached and Attach runs
	// with the host instance (or *Fiber for fragments), returning a cleanup func.
	Ref    any
	Attach func(instance any) (detach func())

	Owner *Owner // Component that created this element, from [CurrentOwner].
	Shell any    // Enclosing *element.Element wrapper.

	unwrap any // Function converting an element.Node to its *Elem, used by [Func].
}

// slot returns the positional slot index of child i.
func slot(slots []int, i int) int {
	if slots == nil {
		return i
	}
	return slots[i]
}

// sameThing reports whether el can update a's fiber, ignoring sibling keys.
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

// displayName returns e's name for stack traces.
func (e *Elem) displayName() string {
	if e.Name == "" && e.PC != 0 {
		return funcInfo(e.PC).name
	}
	return e.Name
}
