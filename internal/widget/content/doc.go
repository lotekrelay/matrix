// Package content is the components of package component that show text of some size: CodeBlock, Markdown, DiffView,
// Stream and Selectable.
//
// What a text says is read elsewhere: packages markdown and diff make trees of it, and package text its colors. What is
// here lays that out for a terminal.
//
// # Selection
//
// [Selectable] works on the nodes on the screen, whatever components they are of. So the others have only to mark what
// is not a part of their text, such as line numbers, as an Ornament of its style, and to keep a text that belongs
// together in one element where that is possible.
//
// # Long content
//
// A document that is still being written changes at its end. The blocks before that keep their pointers, and an element
// is made to compare those, so that they do not render again. A [Stream] has elements only for the lines that show, and
// keeps what it knows of the others in a [wraps].
package content
