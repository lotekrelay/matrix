package dom

// NewShell constructs the public handle wrapping a [Node] for refs and events.
// The package defining that handle registers this constructor at startup.
var NewShell func(n *Node) any

// Shell returns n's public handle, creating and caching it via [NewShell] on first call.
func (n *Node) Shell() any {
	if n.shell == nil && NewShell != nil {
		n.shell = NewShell(n)
	}
	return n.shell
}

// Tree returns the [Tree] that owns n.
func (n *Node) Tree() *Tree {
	return n.tree
}
