// Package state provides reactive hooks, bindings, references, async resources, and transitions for Matrix components.
//
// Three core abstractions cover reactive data flow across Matrix:
//
//   - [Usable] represents a readable reactive source (such as a [Context], [Store], [Resource], or terminal viewport).
//     [Use] reads any Usable and schedules a re-render when its value changes.
//   - [Binding] pairs a value with a mutator. Stateful component props accept a [Prop], which is either a controlled
//     [Binding] or an uncontrolled [Default] initial value, replacing separate value, default, and callback fields.
//   - [Ref] attaches to a mounted element or imperative handle.
//
// Hooks follow React's rules: call them only at the top level of a component, in the same order on every render.
// [Use] is not a hook and may be called conditionally or inside loops. State setters, dispatchers, bindings, and
// stores are safe to call from any goroutine. Setters and dispatchers preserve function identity across renders.
//
// Mapping from React APIs to Matrix:
//
//	useState(() => init())       UseStateFunc
//	setState(prev => next)       UseReducer, or Binding.Update from UseBinding
//	useContext, use              Use
//	useSyncExternalStore         Use with External
//	useEffect(f)                 UseEffect(c, f, OnCommit)
//	useEffect(f, [])             UseEffect(c, f, OnMount)
//	useEffect(f, [a, b])         UseEffect(c, f, On(a, b))
//	startTransition(async f)     start.Go(f)
//	throw in an Action           return the error
//	<form action={dispatch}>     Action: dispatch.Run
//	cache, cacheSignal           Cache and its loader's context.Context
//
// Package state does not import any other public Matrix packages.
package state
