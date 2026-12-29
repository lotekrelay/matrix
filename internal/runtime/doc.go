// Package runtime executes an element tree as a terminal application. It
// connects the lower-level packages: fiber renders the component tree, dom
// computes layout, dispatch routes input events, paint draws the frame, screen
// encodes terminal diffs, and session manages the terminal device.
//
// # Execution modes
//
// A [Root] does not touch the terminal until started in one of three modes:
//
//   - [Root.Run] runs the event and frame loop until the program quits or its
//     context is canceled.
//   - [Root.Drive] runs in synchronous test mode without a background loop.
//     Operations execute immediately on the caller's goroutine, and simulated
//     time advances only through [Root.Step].
//   - [Root.RenderString] and [Root.Fprint] render a tree once into static
//     output without starting a live session.
//
// # Concurrency
//
// The DOM tree, fibers, and rendering state are owned by a single goroutine at
// a time: the loop goroutine when running under [Root.Run], or whichever
// goroutine currently holds the turn lock otherwise. [Root.Look], [Root.Do],
// and [Root.Post] schedule work on the owning goroutine, and exported methods
// on [Root] do so automatically unless documented otherwise.
//
// # Frame lifecycle
//
// Every frame runs the same pipeline: active [UseFrame] callbacks, view
// transitions, and style transitions advance; dirty components render; layout
// runs and notifies layout watchers; changed output is painted and written to
// the terminal; and passive effects flush. Urgent updates triggered by an input
// event render and lay out before the next event is processed, while painting
// waits for the next scheduled frame. The runtime sends at most one frame in
// flight to the terminal at a time so slow terminals drop frames instead of
// blocking input.
package runtime
