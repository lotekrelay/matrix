// Package event is what happens: keys, the mouse, focus, the clipboard, and things that are dragged.
//
// Events go through the tree as they do in React: down to the element they are for, through the handlers for capture,
// and back up through the others. [Listeners] are the handlers for both ways. Every element has them among its props,
// and app.UseEvents has them listen at the root.
//
// There are no events for touch, composition and media: a terminal reports a touch as the mouse, composes input by
// itself, and plays no media.
package event
