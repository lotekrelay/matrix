// Package session manages a terminal as a device: capability detection and
// probing, terminal modes, window properties, terminal queries, input reading,
// and lending the terminal to child processes. Rendering and event
// interpretation belong to the caller.
//
// A [Session] manages one program on one [Terminal]. If the underlying terminal
// implements optional interfaces for capability negotiation, mode management,
// input release, or clipboard access, the session delegates to them; otherwise
// it handles those features using escape sequences. [TTY] wraps an OS terminal
// or a pair of streams such as an SSH session.
//
// Callers use a session in order: [New], [Session.Start], [Session.Probe], and
// [Session.Close]. While running, frames are written with [Session.WriteFrame]
// and terminal input arrives through the callback passed to [Session.Start].
//
// # Public types
//
// Package app defines the public capability, mode, and status types and depends
// on this package, so session cannot import app. This package mirrors those
// struct layouts and provides generic converters such as [CapsOf] and [ModesAs]
// constrained by structural type shapes checked at compile time.
//
// # Goroutines
//
// All [Session] methods are safe for concurrent use. Callbacks passed to
// methods run synchronously before those methods return. The deliver callback
// passed to [Session.Start] runs on a dedicated goroutine and must not call
// [Session.Release], [Session.Restore], [Session.Exec], [Session.Suspend],
// [Session.SuspendAsked], [Session.Close], or any method that waits for a
// terminal query response, because that goroutine dispatches incoming replies.
//
// Outgoing writes serialize behind any in-flight frame write. While the session
// is running, writes wait indefinitely because a terminal may pause reading
// (for example, via Ctrl+S). Once [Session.Quit] is called or input ends,
// subsequent writes and teardown operations are bounded by short timeouts.
package session
