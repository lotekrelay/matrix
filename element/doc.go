// Package element defines the Matrix component tree primitives: nodes returned
// by components, structural boundaries ([Portal], [Suspense], [ErrorBoundary],
// [ViewTransition], [Activity]), and mounted [Host] handles.
//
// React API equivalents:
//
//	createElement                                      New
//	<Fragment>, <Fragment ref={...}>                   Fragment, FragmentWithRef
//	{items.map(...)}                                   Each
//	<SomeContext value={v}>                            Provide
//	createPortal                                       Portal
//	<Suspense>, <Activity>                             Suspense, Activity
//	<ViewTransition>                                   ViewTransition
//	<StrictMode>, <Profiler>                           StrictMode, Profiler
//	getDerivedStateFromError, componentDidCatch        ErrorBoundary (Fallback, OnError)
//
// For built-in UI components and custom component constructors, see package
// component.
package element
