// Package dom implements the retained layout tree of nodes rendered to the screen,
// tracking each node's resolved style, geometry, and paint invalidation state.
//
// A [Tree] consists of a root node and stacked portal layers above it. The element
// layer creates a [Node] from [Attrs] and supplies updated attributes on each render.
// The runtime updates interactive states, runs layout, handles scrolling, and performs
// hit testing. The painter reads resolved node bounds and stores per-node paint state
// in [Node.Paint].
//
// Nodes track the cost of each mutation incrementally. Attribute, state, or theme
// changes recompute styles and invalidate layout only when geometry is affected.
// [Tree.Layout] then re-lays out dirty subtrees and repositions unchanged ones.
//
// A [Tree] is not safe for concurrent use; all operations must happen on one goroutine.
package dom
