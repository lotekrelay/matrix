// Package session is the terminal as a device: what it can do, the modes a program has it in, what the program sets
// about its window, the queries it answers, its input, and lending it to other programs. What is drawn on it, and what
// events mean, is up to the caller.
//
// A [Session] is one program on one terminal. The terminal is anything with the methods of [Terminal], and does by
// itself what it has further methods for: hold its modes, know its capabilities, give up its input, or keep a
// clipboard. For one that has none of them the session does all of it with escape sequences. [TTY] is the terminal of
// the operating system, or a pair of streams such as those of an SSH session.
//
// The order of calls is [New], [Session.Start], [Session.Probe], and [Session.Close] at the end. In between, frames go
// out with [Session.WriteFrame], and what the terminal sends comes in through the function given to Start.
//
// # Public types
//
// The public package app declares capabilities, modes and the like, and calls this package, which therefore cannot
// import it. The types here are laid out in the same way. Functions such as [CapsOf] and [ModesAs] convert, for types
// with a shape that the compiler checks where they are called.
//
// # Goroutines
//
// All methods of a Session can be called by any goroutine, but those that take a function to call do so before they
// return. The function given to Start runs on a goroutine of its own, which must not call Release, Restore, Exec,
// Suspend, SuspendAsked or Close, nor anything that waits for an answer: it is the one that receives it.
//
// Everything that writes waits for a frame that is being written. A terminal can stop reading for as long as it wants,
// as with Ctrl+S, so that is without a limit while the program runs. Once it is about to end, by [Session.Quit] or the
// end of the input, nothing waits for longer than a moment.
package session
