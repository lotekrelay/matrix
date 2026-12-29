package fiber

// Host is the rendering target that a [Root] commits to. It manages opaque
// node instances on behalf of the tree. All methods run on the goroutine
// driving the root during a commit. Only Layout and AfterViews may invoke user
// callbacks that update state, and they must do so through [Root.Guard].
//
// During a commit, methods are called in this order:
//
//	BeforeViews      if the commit is animated
//	Create, Update   top-down through the tree, with CreatePortal, UpdatePortal, and SetHidden
//	SetChildren      once all instances exist
//	Release
//	Layout           after which refs attach and layout effects run
//	AfterViews       if the commit is animated
type Host interface {
	// Create returns a new host instance for a [KindHost] element el.
	// The host may retain f for the instance's mounted lifetime to traverse
	// the tree or pass to [Root.Peek] and [Root.Discrete].
	Create(f *Fiber, el *Elem) any

	// Update applies changes from prev to next on instance and reports
	// whether the change affects visual output or layout.
	Update(instance any, prev, next *Elem) (changed bool)

	// CreatePortal creates a container instance for a portal's children using its props.
	CreatePortal(f *Fiber, props any) any

	// UpdatePortal updates a portal container with new props.
	UpdatePortal(portal, props any)

	// SetChildren replaces parent's direct children with children in order.
	// A nil parent represents the root of the tree; parent may also be a host
	// instance or portal. Portals are excluded from their declaring parent's
	// children. The children slice must not be retained after SetChildren returns.
	SetChildren(parent any, children []any)

	// SetHidden hides or shows instance (which may be a portal) without
	// removing it from its parent's children.
	SetHidden(instance any, hidden bool)

	// Release disposes of an instance or portal after it is removed from the tree.
	Release(instance any)

	// Layout computes layout for the updated tree before refs attach and layout
	// effects run.
	Layout()

	// BeforeViews runs before an animated commit containing view transitions so
	// the host can capture pre-commit state. v.Exit lists views being removed
	// or hidden, and v.Stay lists views remaining mounted, both reflecting the
	// pre-commit tree.
	BeforeViews(v *Views)

	// AfterViews runs with the same Views after Layout. Views in v.Stay reflect
	// the updated tree, and v.Enter lists newly appearing views.
	AfterViews(v *Views)
}

// Views holds the view transitions participating in an animated commit.
type Views struct {
	Types []string // Transition type names recorded via [AddTransitionType].
	Exit  []*View  // Views leaving the tree or becoming hidden.
	Stay  []*View  // Views present both before and after the commit.
	Enter []*View  // Views newly appearing in the tree.
}

// View describes a single view transition across an animated commit. The same
// View pointer is passed to [Host.BeforeViews] and [Host.AfterViews].
type View struct {
	Fiber     *Fiber // ViewTransition fiber in the tree.
	Props     any    // ViewTransition props (last committed props for exiting views).
	Instances []any  // Outermost host instances within the view, in tree order.

	// Outermost reports, for an exiting or entering view, that no enclosing host
	// instance, portal, or view transition is also exiting or entering. It is
	// populated before [Host.AfterViews].
	Outermost bool

	// Mutated reports, for a staying view, that content inside it changed outside
	// any nested view transition. It is populated before [Host.AfterViews].
	Mutated bool

	Data any // Opaque per-view state owned by the host.
}
