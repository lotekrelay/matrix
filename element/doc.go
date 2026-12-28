// Package element is the tree: the nodes that components return, the boundaries that change how a part of the tree
// behaves, and the elements that end up on the screen.
//
// It has what React has for building a tree:
//
//	createElement                                      New
//	<Fragment>, and with a ref                         Fragment, FragmentWithRef
//	{items.map(...)}                                   Each
//	<SomeContext value={v}>                            Provide
//	createPortal                                       Portal
//	<Suspense>, <Activity>                             Suspense, Activity
//	<ViewTransition>                                   ViewTransition
//	<StrictMode>, <Profiler>                           StrictMode, Profiler
//	getDerivedStateFromError, componentDidCatch        ErrorBoundary, with its Fallback and OnError
//
// Package component makes components, and has those that show something.
package element
