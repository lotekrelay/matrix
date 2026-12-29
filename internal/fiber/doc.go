// Package fiber implements Matrix's fiber reconciler. It reconciles element
// trees returned by components into persistent [Fiber] nodes and applies
// updates to a [Host].
//
// Each mounted element corresponds to a [Fiber] with up to two versions: the
// committed version currently displayed and an in-progress version being
// rendered. Rendering walks the tree one fiber at a time without external side
// effects, so an in-progress pass can be interrupted or discarded cleanly. The
// commit phase then runs to completion without interruption: it updates the
// host, runs layout, attaches refs, and executes effects.
//
// Updates carry priority lanes derived from the calling goroutine's scope (an
// event handler, a transition, or default priority). Each render pass picks the
// highest-priority pending lanes and defers the rest.
//
// Public API packages provide typed wrappers around this reconciler. The fiber
// tree itself is untyped and passes props, state, contexts, and host instances
// through as any.
//
// # Goroutines
//
// A [Root] must be driven by one goroutine at a time. Callers must serialize
// [Root.Work], [Root.FlushEffects], [Root.Discrete], [Root.Continuous],
// [Root.Guard], [Root.Unmount], and all [Fiber] methods. Components, reducers,
// effects, and refs execute on that driving goroutine.
//
// User-facing scheduling and notification APIs are safe to call from any
// goroutine: [Queue], [Subscription] notification callbacks, [Root.Render],
// [StartTransition], [Go], and [FlushSync].
package fiber
