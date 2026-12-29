package fiber

// beforeViews collects exiting and staying view transitions and notifies the
// host before an animated commit. It returns nil if the commit is not animated,
// the root is static, or no view transitions are present.
func (r *Root) beforeViews(finished *work, done lanes, types []string) *Views {
	current := r.fiber.current
	if !done.within(animatedLanes) || r.config.Static || (current.childFlags|finished.childFlags)&flagView == 0 {
		return nil
	}
	v := &Views{Types: types}
	stays := make(map[*Fiber]bool)
	walkViews(finished, func(w *work) {
		if w.node.current != nil {
			stays[w.node] = true
		}
	})
	walkViews(current, func(w *work) {
		f := w.node
		f.view = &View{Fiber: f, Props: w.elem.Props, Instances: f.Instances()}
		f.insideView = false
		if stays[f] {
			v.Stay = append(v.Stay, f.view)
		} else {
			v.Exit = append(v.Exit, f.view)
		}
	})
	r.host.BeforeViews(v)
	return v
}

// afterViews populates entering, outermost, and mutated flags after commit,
// notifies the host, and clears per-commit view state.
func (r *Root) afterViews(v *Views) {
	if v == nil {
		return
	}
	walkViews(r.fiber.current, func(w *work) {
		f := w.node
		if f.view == nil {
			f.view = &View{Fiber: f, Outermost: r.outermost(f, r.appeared)}
			v.Enter = append(v.Enter, f.view)
		} else {
			f.view.Mutated = f.insideView
		}
		f.view.Props, f.view.Instances = w.elem.Props, f.Instances()
	})
	for _, view := range v.Exit {
		view.Outermost = r.outermost(view.Fiber, func(f *Fiber) bool { return !f.Visible() })
	}
	r.host.AfterViews(v)
	for _, views := range [...][]*View{v.Exit, v.Stay, v.Enter} {
		for _, view := range views {
			view.Fiber.view = nil
		}
	}
}

// outermost reports whether the nearest enclosing host instance, portal, or
// view transition fails predicate is.
func (r *Root) outermost(f *Fiber, is func(f *Fiber) bool) bool {
	for p := f.parent; p != nil; p = p.parent {
		switch p.kind {
		case KindHost, KindPortal, KindViewTransition:
			return !is(p)
		}
	}
	return true
}

// appeared reports whether f or any of its ancestors was mounted or unhidden in the current pass.
func (r *Root) appeared(f *Fiber) bool {
	for ; f != nil; f = f.parent {
		if f.mountedIn == r.pass || f.shownIn == r.pass {
			return true
		}
	}
	return false
}

// walkViews visits every visible [KindViewTransition] work node in w in pre-order.
func walkViews(w *work, visit func(w *work)) {
	if w.hidden {
		return
	}
	if w.node.kind == KindViewTransition {
		visit(w)
	}
	if w.childFlags&flagView == 0 {
		return
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		walkViews(ch, visit)
	}
}
