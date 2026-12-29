// Package content implements the large-text widgets exposed by package component:
// [CodeBlock], [Markdown], [DiffView], [Stream], and [Selectable].
//
// Parsing and syntax highlighting live in packages markdown, diff, and text;
// this package handles terminal layout and interaction.
//
// # Selection
//
// [Selectable] operates on rendered DOM text nodes regardless of which
// component produced them. Other widgets only need to mark non-content
// elements (such as line numbers or diff signs) with Ornament style and keep
// contiguous text in a single element when possible.
//
// # Long content
//
// Streaming documents change at the end while earlier blocks keep their
// pointers; block elements memoize on those pointers to avoid re-rendering
// unchanged blocks. [Stream] creates elements only for visible lines and tracks
// wrapped line heights in [wraps].
package content
