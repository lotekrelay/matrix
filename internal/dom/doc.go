// Package dom is the tree of nodes on the screen: what the elements of a program have become, where each of them is,
// and what of it has to be drawn again.
//
// A [Tree] has a root and, above it, the layers of portals. The element layer makes a [Node] for each element from its
// [Attrs], and gives it new ones with every render. The runtime puts nodes into states, asks for a layout, scrolls and
// looks for the node under the mouse. The painter reads where the nodes are and keeps its own notes in [Node.Paint].
//
// A node finds out by itself what a change costs. New attributes, a new state or a new theme restyle it, and lead to a
// new layout only if they change the geometry. [Tree.Layout] then lays out what has changed and moves the rest.
//
// All of a Tree belongs to one goroutine at a time.
package dom
