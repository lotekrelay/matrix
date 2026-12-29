// Package event defines Matrix input and UI event types (keyboard, mouse,
// wheel, focus, clipboard, drag-and-drop, transition, and resize) along with
// event listener types.
//
// Events follow a two-phase dispatch model: they descend from the root to the
// target through capture handlers, then bubble back up through standard
// handlers. [Listeners] groups both phases, attached via element props or
// globally with app.UseEvents.
//
// Touch, IME composition, and media events are omitted because terminals
// translate touch input to mouse events, handle IME composition locally, and do
// not play media.
package event
