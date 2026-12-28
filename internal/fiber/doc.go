// Package fiber is the reconciler: it turns the elements that components return into a tree that lives on from one
// render to the next, and tells a [Host] what to change on the screen.
//
// A mounted element is a [Fiber]. It has up to two versions, the one that is on the screen and the one that is being
// rendered, so that a render can be interrupted or thrown away without a trace. A render works through the tree one
// fiber at a time and changes nothing outside of it. Its commit then runs in one go: it changes the host, lets that lay
// out, attaches refs and runs effects.
//
// Work has priorities, called lanes. An update of state is made in the lane that the goroutine is in: that of an event
// handler, of a transition or of nothing in particular. A render takes the most urgent lanes and leaves the others.
//
// The packages of the public API are thin shells around this one. The tree itself is untyped: props, state, contexts
// and instances of the host pass through it as they are. On top of it are the hooks and everything that is reactive,
// with their types. A shell has something of this package inside, and hands over to it.
//
// # Goroutines
//
// One goroutine at a time drives a [Root]: whoever calls [Root.Work], [Root.FlushEffects], [Root.Discrete],
// [Root.Continuous], [Root.Guard], [Root.Unmount] and the methods of [Fiber]. Components, reducers, effects and refs
// run on it. Everything that a user can get hold of may be called from any goroutine: [Queue], what a [Subscription]
// gets to notify with, [Root.Render], [StartTransition], [Go] and [FlushSync].
package fiber
