// Package state is the reactive core: what a component remembers, what it reads, and what it sets off.
//
// Three ideas carry the rest, and every other package uses them in place of types of its own:
//
//   - A [Usable] is anything a component can read. A context, a store, a resource, the size of the terminal: [Use]
//     reads them all, and renders the component again when they change.
//   - A [Binding] is anything it can read and change. A stateful prop takes one, or a [Default] for the component to
//     start from, which is all there is to controlled and uncontrolled components: one [Prop] instead of a value, a
//     default and a callback.
//   - A [Ref] is anything that wants hold of what is mounted.
//
// Hooks have the names and the rules that they have in React: call them at the top level of a component, in the same
// order every time. [Use] alone may be called in conditions and loops. Setters, dispatchers, bindings and stores are
// safe to use from any goroutine, and setters and dispatchers are the same from one render to the next.
//
// Where the Go way differs from React's:
//
//	useState(() => init())       UseStateFunc
//	setState(prev => next)       UseReducer, or Update on what UseBinding returns
//	useContext, use              Use
//	useSyncExternalStore         Use, with a source made by External
//	useEffect(f)                 UseEffect(c, f, OnCommit)
//	useEffect(f, [])             UseEffect(c, f, OnMount)
//	useEffect(f, [a, b])         UseEffect(c, f, On(a, b))
//	startTransition(async f)     start.Go(f)
//	throw, in an Action          return the error
//	<form action={dispatch}>     Action: dispatch.Run
//	cache, cacheSignal           Cache, and the context that its loader gets
//
// The package imports nothing else of Matrix.
package state
