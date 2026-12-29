// Package list implements the multi-item UI widgets for package component:
// [List], [Table], [Tree], [Tabs], [Accordion], and [Inspector].
//
// # Collections
//
// [List], [Table], and [Tree] convert items into rows and delegate rendering to
// a [pane]. A [pane] provides shared selection, keyboard navigation, filtering,
// sticky headers, and row virtualization. Visible rows are laid out vertically
// with top and bottom padding matching the off-screen rows above and below them,
// so visible rows stay aligned regardless of their measured heights while only
// the scrollbar relies on estimated heights.
//
// Full-slice operations are cached until the items slice changes: [finder]
// caches filtered, sorted, and grouped row orders, and [heights] tracks row
// heights in blocks.
//
// # Other components
//
// Composite widgets that embed a list, such as a select box, configure [List]
// with Passive set to true. A passive list never claims focus and processes
// forwarded key events through [Key]. Use [Rank] to order search matches by
// relevance.
package list
