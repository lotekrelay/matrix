// Package runtime makes a tree of elements a running program in a terminal. It joins the layers below: package fiber
// renders the tree, dom lays it out, dispatch takes events through it, paint draws it, screen encodes what has changed,
// and session has the terminal.
//
// # Three ways to run
//
// A [Root] does nothing until it is told how to run, and up to then has not touched the terminal:
//
//   - [Root.Run] runs a loop until the program has quit. This is what a program does.
//   - [Root.Drive] is for tests. The root then does everything that it is told right away, on the goroutine that
//     tells it. Time passes only with [Root.Step].
//   - [Root.RenderString] and [Root.Fprint] draw a tree once, with no program behind it.
//
// # Goroutines
//
// The tree, the fibers and everything that is drawn belong to one goroutine at a time: that of the loop, or
// whichever has called into a root without one. [Root.Look], [Root.Do] and [Root.Post] get a function there from
// anywhere, and all exported methods of a Root do so by themselves unless they say otherwise.
//
// # A frame
//
// All that changes the screen goes through the same steps: functions of UseFrame and transitions move on, components
// render, the tree is laid out, those who watch the layout are told, and if anything looks different it is painted and
// sent. Then effects run. What an event changes is rendered and laid out before the next event comes, but drawn only
// when a frame is due. The terminal gets a frame only after it has taken the one before, so one that is slow gets fewer
// of them and input is not held up.
package runtime
