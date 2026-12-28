package fiber

// Host is the screen that a [Root] commits to. What is on it are instances, which the host makes and which mean nothing
// to this package. All methods are called on the goroutine that drives the root, during a commit. Callbacks of the
// user, which may update state, are only for Layout and AfterViews to call, by way of [Root.Guard]. In a commit the
// methods are called in this order:
//
//	BeforeViews      if the commit is animated
//	Create, Update   through the tree, parents first, together with CreatePortal, UpdatePortal and SetHidden
//	SetChildren      when all instances are there
//	Release
//	Layout           after which refs are attached and layout effects run
//	AfterViews       if the commit is animated
type Host interface {
	// Create returns a new instance for el, which has [KindHost]. The host may keep f, which stays the same for as long
	// as the instance is mounted, to find its way through the tree or to call [Root.Peek] and [Root.Discrete] with it.
	Create(f *Fiber, el *Elem) any

	// Update brings instance from prev to next. It reports whether that can be seen on the screen, or be laid out
	// differently.
	Update(instance any, prev, next *Elem) (changed bool)

	// CreatePortal returns a new instance to put the children of a portal in, given its Props.
	CreatePortal(f *Fiber, props any) any

	// UpdatePortal gives portal new Props.
	UpdatePortal(portal, props any)

	// SetChildren makes children, in this order, all that is directly inside of parent. That is an instance, a portal,
	// or nil for the top of the tree. Portals are not among the children of what they are declared in. The slice is
	// only lent.
	SetChildren(parent any, children []any)

	// SetHidden hides instance, which may be a portal, or shows it again. It stays among the children of its parent.
	SetHidden(instance any, hidden bool)

	// Release is called for every instance, also of a portal, once it is gone from the tree.
	Release(instance any)

	// Layout is called when the tree is as it should be. The host lays it out, so that refs and layout effects know the
	// place and size of everything.
	Layout()

	// BeforeViews is called ahead of an animated commit that involves view transitions, for the host to take pictures.
	// It gets the views that go in Exit and those that stay in Stay, all as they still are.
	BeforeViews(v *Views)

	// AfterViews is called with the same Views after Layout. Those in Stay are up to date, and Enter has the new ones.
	AfterViews(v *Views)
}

// Views are the view transitions of the tree in an animated commit.
type Views struct {
	Types []string // Types of the transitions that are committed, as of [AddTransitionType].
	Exit  []*View  // Views that go, or are hidden.
	Stay  []*View  // Views that were there before and still are.
	Enter []*View  // Views that appear.
}

// View is one view transition. It is the same View before and after the commit.
type View struct {
	Fiber     *Fiber // The view transition in the tree.
	Props     any    // Its Props, for a view in Exit the last ones.
	Instances []any  // Outermost instances in it, in the order of the tree.

	// Outermost reports, for a view that goes or appears, that no instance and no view around it does so as well. It is
	// not known before the commit.
	Outermost bool

	// Mutated reports, for a view that stays, that something in it has changed that is not in a view further inside. It
	// is not known before the commit.
	Mutated bool

	Data any // For the host.
}
